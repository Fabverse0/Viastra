package notifications

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/notifications/notificationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
)

const channelWebPush = "web_push"

// What came of a notification that will not be tried again. The names are stored.
const (
	outcomeSent = "sent"
	// outcomeUnconfirmed means that it may have arrived. A missing notification is
	// better than a repeated one.
	outcomeUnconfirmed = "unconfirmed"
	// outcomeNothingToSay means that the summary was empty or the check-in was written.
	outcomeNothingToSay = "nothing_to_say"
	// outcomeUndeliverable means that every device is gone or refused the message.
	outcomeUndeliverable = "undeliverable"
)

// A job has one minute. No page starts after startLimit, its requests are given up
// after sendLimit, and the rest is for writing down what came of them.
const (
	recipientsPerPage = 20
	startLimit        = 20 * time.Second
	sendLimit         = 25 * time.Second
	testLimit         = 12 * time.Second
	// recordLimit has to be shorter than the time a job gets to notice that it is over.
	recordLimit = 3 * time.Second
)

// outlasting returns a context that ends recordLimit after ctx does, for writing
// down what has already happened.
func outlasting(ctx context.Context) (context.Context, context.CancelFunc) {
	longer, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(recordLimit, cancel) })
	return longer, func() {
		stop()
		cancel()
	}
}

type recipient struct {
	user    auth.User
	devices []notificationsdb.PushSubscription
}

// A delivery is a notice that this run claimed, so nobody else sends it.
type delivery struct {
	id          pgtype.UUID
	userID      pgtype.UUID
	due         notice
	text        payload
	affirmation pgtype.UUID // Valid when the text shows it.
	devices     []notificationsdb.PushSubscription
	message     webpush.Message
	results     []error // One per device.
}

// SendDue sends what is due to everyone who wants it. It is meant to run as a job:
// it may come late, twice, or on two servers at once.
func (p *Push) SendDue(ctx context.Context) error {
	if !p.client.Available() {
		return nil
	}
	var problems []error
	after := pgtype.UUID{Valid: true}
	for start := time.Now(); ; {
		page, err := p.queries.ListPushRecipients(ctx, notificationsdb.ListPushRecipientsParams{
			AfterID: after, RejectedBefore: p.rejectedBefore(), MaxRows: recipientsPerPage,
		})
		if err != nil {
			return errors.Join(append(problems, fmt.Errorf("list recipients: %w", err))...)
		}
		if err := p.sendPage(ctx, page); err != nil {
			problems = append(problems, err)
		}
		if len(page) < recipientsPerPage || ctx.Err() != nil {
			return errors.Join(problems...)
		}
		if time.Since(start) > startLimit {
			p.logger.WarnContext(ctx, "no time left to look at every user, the next run goes on")
			return errors.Join(problems...)
		}
		after = page[len(page)-1].UserID
	}
}

func (p *Push) rejectedBefore() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: p.now().Add(-retryRejected), Valid: true}
}

func (p *Push) sendPage(ctx context.Context, page []notificationsdb.NotificationSetting) error {
	recordCtx, cancel := outlasting(ctx)
	defer cancel()
	claimed, problems := p.claimDue(ctx, recordCtx, page)
	if len(claimed) == 0 {
		return errors.Join(problems...)
	}

	// Writing the texts takes time. Meanwhile someone may have signed out.
	recipients, err := p.recipients(ctx, page)
	if err != nil {
		problems = append(problems, err)
	}
	now := p.now()
	var ready []*delivery
	for _, d := range claimed {
		d.devices = recipients[d.userID].devices
		ttl := d.due.until.Sub(now)
		if len(d.devices) > 0 && ttl >= minShelfLife {
			d.message, err = d.text.message(d.due.kind, ttl, urgencyOf(d.due.kind))
			if err == nil {
				ready = append(ready, d)
				continue
			}
			problems = append(problems, err)
		}
		problems = append(problems, p.release(recordCtx, d))
	}

	p.sendAll(ctx, ready)
	for _, d := range ready {
		problems = append(problems, p.record(recordCtx, d))
	}
	return errors.Join(problems...)
}

// claimDue claims what is due for a page of users, and writes the texts.
func (p *Push) claimDue(ctx, recordCtx context.Context, page []notificationsdb.NotificationSetting) (claimed []*delivery, problems []error) {
	recipients, err := p.recipients(ctx, page)
	if err != nil {
		return nil, []error{err}
	}
	now := p.now()
	done, err := p.handled(ctx, page, now)
	if err != nil {
		return nil, []error{err}
	}
	for _, settings := range page {
		to, ok := recipients[settings.UserID]
		if !ok {
			continue
		}
		loc, err := time.LoadLocation(to.user.TimeZone)
		if err != nil {
			// Reported here only: a job that keeps failing may be switched off by its scheduler.
			p.logger.ErrorContext(ctx, "user has an unknown time zone, nothing is sent", "user_id", settings.UserID)
			continue
		}
		for _, due := range timetableOf(settings).due(now, loc) {
			if done[key(settings.UserID, due.day, due.kind)] {
				continue
			}
			if ctx.Err() != nil {
				return claimed, append(problems, ctx.Err())
			}
			d, err := p.claim(ctx, recordCtx, to.user, due, now)
			if err != nil {
				problems = append(problems, fmt.Errorf("prepare %s: %w", due.kind, err))
			}
			if d != nil {
				claimed = append(claimed, d)
			}
		}
	}
	return claimed, problems
}

// recipients returns who of a page has a device to send to, and forgets the devices
// whose session ended.
func (p *Push) recipients(ctx context.Context, page []notificationsdb.NotificationSetting) (map[pgtype.UUID]recipient, error) {
	rows, err := p.queries.ListRecipientDevices(ctx, notificationsdb.ListRecipientDevicesParams{
		UserIds: userIDs(page), RejectedBefore: p.rejectedBefore(),
	})
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	active, users, ended, err := p.withoutEnded(ctx, rows)
	if err != nil {
		return nil, err
	}
	if len(ended) > 0 {
		if err := p.queries.DeleteEndedDevices(ctx, ended); err != nil {
			return nil, fmt.Errorf("delete devices of ended sessions: %w", err)
		}
	}
	recipients := make(map[pgtype.UUID]recipient, len(users))
	for _, row := range active {
		to := recipients[row.UserID]
		recipients[row.UserID] = recipient{user: users[row.UserID], devices: append(to.devices, row)}
	}
	return recipients, nil
}

type deliveryKey struct {
	user      pgtype.UUID
	day, kind string
}

func key(user pgtype.UUID, day time.Time, kind string) deliveryKey {
	return deliveryKey{user: user, day: day.Format(time.DateOnly), kind: kind}
}

// handled saves claiming what an earlier run took care of. The claim decides.
func (p *Push) handled(ctx context.Context, page []notificationsdb.NotificationSetting, now time.Time) (map[deliveryKey]bool, error) {
	rows, err := p.queries.ListDeliveries(ctx, notificationsdb.ListDeliveriesParams{
		UserIds: userIDs(page), Channel: channelWebPush,
		// No user's day is further from the server's than this.
		Since: pgtype.Date{Time: now.UTC().AddDate(0, 0, -2), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list deliveries: %w", err)
	}
	done := make(map[deliveryKey]bool, len(rows))
	for _, row := range rows {
		done[key(row.UserID, row.Day.Time, row.Kind)] = true
	}
	return done, nil
}

func userIDs(page []notificationsdb.NotificationSetting) []pgtype.UUID {
	ids := make([]pgtype.UUID, len(page))
	for i, settings := range page {
		ids[i] = settings.UserID
	}
	return ids
}

// claim takes a notice for this run and writes its text. It returns nil when
// another run has it, or when there is nothing to say. From here on the notice is
// never sent by anyone else, unless it is released.
func (p *Push) claim(ctx, recordCtx context.Context, user auth.User, due notice, now time.Time) (*delivery, error) {
	// Not with ctx: a claim that was cut off could stay without anyone knowing.
	id, err := p.queries.ClaimDelivery(recordCtx, notificationsdb.ClaimDeliveryParams{
		UserID: user.ID, Day: pgtype.Date{Time: due.day, Valid: true}, Kind: due.kind, Channel: channelWebPush,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim: %w", err)
	}
	d := &delivery{id: id, userID: user.ID, due: due}
	text, affirmation, err := p.compose(ctx, user, due, now)
	if err != nil {
		return nil, errors.Join(err, p.release(recordCtx, d))
	}
	if text == nil {
		return nil, p.finish(recordCtx, d, outcomeNothingToSay)
	}
	d.text, d.affirmation = *text, affirmation
	return d, nil
}

func (p *Push) sendAll(ctx context.Context, deliveries []*delivery) {
	ctx, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	var all sync.WaitGroup
	for _, d := range deliveries {
		all.Go(func() { d.results = p.send(ctx, d.devices, d.message) })
	}
	all.Wait()
}

// send calls every device at once and returns one result for each. The client
// limits how many requests really run together.
func (p *Push) send(ctx context.Context, devices []notificationsdb.PushSubscription, message webpush.Message) []error {
	results := make([]error, len(devices))
	var all sync.WaitGroup
	for i, device := range devices {
		all.Go(func() { results[i] = p.client.Send(ctx, subscriptionOf(device), message) })
	}
	all.Wait()
	return results
}

// record writes down what came of a delivery. One device that got it is enough. The
// next run tries again only when it certainly reached none.
func (p *Push) record(ctx context.Context, d *delivery) error {
	var problems []error
	results := map[string]bool{}
	for i, device := range d.devices {
		result, err := p.settle(ctx, device, d.results[i])
		results[result] = true
		problems = append(problems, err)
	}
	switch {
	case results[resultSent]:
		problems = append(problems, p.finish(ctx, d, outcomeSent))
		if d.affirmation.Valid {
			problems = append(problems, p.affirmations.RecordShown(ctx, d.userID, d.affirmation, p.now()))
		}
	case results[resultUnconfirmed]:
		problems = append(problems, p.finish(ctx, d, outcomeUnconfirmed))
	case results[resultFailed]:
		problems = append(problems, p.release(ctx, d))
	default:
		problems = append(problems, p.finish(ctx, d, outcomeUndeliverable))
	}
	return errors.Join(problems...)
}

// What happened on one device. A test shows these names, except resultUnconfirmed.
const (
	resultSent     = "sent"
	resultGone     = statusGone
	resultRejected = statusRejected
	// resultFailed means that nothing arrived, for a reason that may pass.
	resultFailed      = "failed"
	resultUnconfirmed = "unconfirmed"
)

// settle keeps the device up to date with what its push service answered. The
// error tells that a device was refused, and only the first time.
func (p *Push) settle(ctx context.Context, device notificationsdb.PushSubscription, result error) (string, error) {
	mark := func(failure string) error {
		return wrap("mark device", p.queries.MarkDeviceFailed(ctx, notificationsdb.MarkDeviceFailedParams{
			UserID: device.UserID, ID: device.ID, Failure: failure, At: pgtype.Timestamptz{Time: p.now(), Valid: true},
		}))
	}
	if result == nil {
		if !device.Failure.Valid {
			return resultSent, nil
		}
		return resultSent, wrap("clear failure of device", p.queries.ClearDeviceFailure(ctx, notificationsdb.ClearDeviceFailureParams{
			UserID: device.UserID, ID: device.ID,
		}))
	}
	if errors.Is(result, webpush.ErrGone) {
		return resultGone, mark(statusGone)
	}
	if refused, ok := errors.AsType[*webpush.RejectedError](result); ok {
		err := mark(statusRejected)
		if device.Failure.String != statusRejected {
			err = errors.Join(refused, err)
		}
		return resultRejected, err
	}
	p.logger.WarnContext(ctx, "notification did not reach a device", "device_id", device.ID, "error", result)
	if errors.Is(result, webpush.ErrUnconfirmed) {
		return resultUnconfirmed, nil
	}
	return resultFailed, nil
}

type TestResult struct {
	DeviceID pgtype.UUID `json:"deviceId"`
	Status   string      `json:"status"`
}

// sendTest goes to all devices of a user that are not gone, also to those that were
// refused before. It ignores the quiet hours, because the user is waiting for it.
func (p *Push) sendTest(ctx context.Context, user auth.User) ([]TestResult, error) {
	if !p.client.Available() {
		return nil, errUnavailable
	}
	devices, _, err := p.activeDevices(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if len(devices) == 0 {
		return nil, errNoDevices
	}
	message, err := testMessage(user.Locale)
	if err != nil {
		return nil, err
	}
	if wait := p.tests.start(user.ID, p.now()); wait > 0 {
		return nil, tooManyTestsError{wait}
	}
	defer func() { p.tests.finish(user.ID, p.now()) }()

	reachable := slices.DeleteFunc(slices.Clone(devices), func(device notificationsdb.PushSubscription) bool {
		return device.Failure.String == statusGone
	})
	sendCtx, cancelSend := context.WithTimeout(ctx, testLimit)
	defer cancelSend()
	// The user may leave the page meanwhile.
	recordCtx, cancelRecord := outlasting(ctx)
	defer cancelRecord()
	results := map[pgtype.UUID]string{}
	for i, sent := range p.send(sendCtx, reachable, message) {
		device := reachable[i]
		result, err := p.settle(recordCtx, device, sent)
		if _, refused := errors.AsType[*webpush.RejectedError](err); refused {
			p.logger.WarnContext(ctx, "device was refused", "device_id", device.ID, "error", err)
		} else if err != nil {
			return nil, err
		}
		if result == resultUnconfirmed {
			result = resultFailed
		}
		results[device.ID] = result
	}
	list := make([]TestResult, len(devices))
	for i, device := range devices {
		list[i] = TestResult{DeviceID: device.ID, Status: cmp.Or(results[device.ID], resultGone)}
	}
	return list, nil
}

func (p *Push) finish(ctx context.Context, d *delivery, outcome string) error {
	return wrap("finish delivery", p.queries.FinishDelivery(ctx, notificationsdb.FinishDeliveryParams{UserID: d.userID, ID: d.id, Outcome: outcome}))
}

func (p *Push) release(ctx context.Context, d *delivery) error {
	return wrap("release delivery", p.queries.ReleaseDelivery(ctx, notificationsdb.ReleaseDeliveryParams{UserID: d.userID, ID: d.id}))
}

func wrap(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}
