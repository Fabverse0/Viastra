package notifications

import (
	"context"
	"errors"
	"fmt"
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
	recordLimit       = 3 * time.Second
	testLimit         = 12 * time.Second
)

type recipient struct {
	user    auth.User
	devices []notificationsdb.PushSubscription
}

// A delivery is a notice that this run claimed, so nobody else sends it.
type delivery struct {
	id          pgtype.UUID
	to          recipient
	message     webpush.Message
	kind        string
	affirmation pgtype.UUID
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
			AfterID: after, MaxRows: recipientsPerPage,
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

func (p *Push) sendPage(ctx context.Context, page []notificationsdb.NotificationSetting) error {
	recipients, err := p.recipients(ctx, page)
	if err != nil {
		return err
	}
	now := p.now()
	done, err := p.handled(ctx, page, now)
	if err != nil {
		return err
	}

	var problems []error
	var deliveries []*delivery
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
			claimed, err := p.claim(ctx, to, due, now)
			if err != nil {
				problems = append(problems, fmt.Errorf("prepare %s: %w", due.kind, err))
			}
			if claimed != nil {
				deliveries = append(deliveries, claimed)
			}
		}
	}

	p.sendAll(ctx, deliveries)

	// What was sent has to be written down, also when the time of the job is over.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordLimit)
	defer cancel()
	for _, sent := range deliveries {
		if err := p.record(recordCtx, sent, now, ctx.Err() != nil); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

// recipients returns who of a page has a device to send to, and forgets the devices
// whose session ended.
func (p *Push) recipients(ctx context.Context, page []notificationsdb.NotificationSetting) (map[pgtype.UUID]recipient, error) {
	rows, err := p.queries.ListRecipientDevices(ctx, userIDs(page))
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
func (p *Push) claim(ctx context.Context, to recipient, due notice, now time.Time) (*delivery, error) {
	id, err := p.queries.ClaimDelivery(ctx, notificationsdb.ClaimDeliveryParams{
		UserID: to.user.ID, Day: pgtype.Date{Time: due.day, Valid: true}, Kind: due.kind, Channel: channelWebPush,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim: %w", err)
	}
	text, affirmation, err := p.compose(ctx, to.user, due, now)
	if err == nil && text == nil {
		return nil, p.finish(ctx, to.user.ID, id, outcomeNothingToSay)
	}
	var message webpush.Message
	if err == nil {
		message, err = text.message(due.kind, due.until.Sub(now), urgencyOf(due.kind))
	}
	if err != nil {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordLimit)
		defer cancel()
		return nil, errors.Join(err, p.release(releaseCtx, to.user.ID, id))
	}
	return &delivery{id: id, to: to, message: message, kind: due.kind, affirmation: affirmation}, nil
}

func (p *Push) sendAll(ctx context.Context, deliveries []*delivery) {
	ctx, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	var all sync.WaitGroup
	for _, sending := range deliveries {
		all.Go(func() { sending.results = p.send(ctx, sending.to.devices, sending.message) })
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

// record writes down what came of a delivery. One device that got it is enough. If
// all of them failed for a reason that may pass, the next run tries again, except
// when this run was cut off: then nobody knows what arrived.
func (p *Push) record(ctx context.Context, sent *delivery, now time.Time, cutOff bool) error {
	var problems []error
	arrived, mayPass := false, false
	for i, device := range sent.to.devices {
		switch status, err := p.settle(ctx, device, sent.results[i]); {
		case err != nil:
			problems = append(problems, err)
		case status == resultSent:
			arrived = true
		case status == resultFailed:
			mayPass = true
		}
	}
	userID := sent.to.user.ID
	switch {
	case arrived:
		problems = append(problems, p.finish(ctx, userID, sent.id, outcomeSent))
		if sent.affirmation.Valid {
			problems = append(problems, p.affirmations.RecordShown(ctx, userID, sent.affirmation, now))
		}
	case mayPass && cutOff:
	case mayPass:
		problems = append(problems, p.release(ctx, userID, sent.id))
	default:
		problems = append(problems, p.finish(ctx, userID, sent.id, outcomeUndeliverable))
	}
	return errors.Join(problems...)
}

// What happened on one device.
const (
	resultSent = "sent"
	// resultRemoved means that the browser gave up its subscription, so it is deleted.
	resultRemoved  = "removed"
	resultRejected = "rejected"
	resultFailed   = "failed"
)

// settle keeps the device up to date with what its push service answered. The
// error tells that a device was refused, and only the first time.
func (p *Push) settle(ctx context.Context, device notificationsdb.PushSubscription, result error) (string, error) {
	if result == nil {
		return resultSent, nil
	}
	if errors.Is(result, webpush.ErrGone) {
		_, err := p.queries.DeleteDevice(ctx, notificationsdb.DeleteDeviceParams{UserID: device.UserID, ID: device.ID})
		return resultRemoved, wrap("delete device", err)
	}
	if refused, ok := errors.AsType[*webpush.RejectedError](result); ok {
		first, err := p.queries.MarkDeviceRejected(ctx, notificationsdb.MarkDeviceRejectedParams{UserID: device.UserID, ID: device.ID})
		if err == nil && first > 0 {
			err = refused
		}
		return resultRejected, wrap("send to device", err)
	}
	p.logger.WarnContext(ctx, "notification did not reach a device", "device_id", device.ID, "error", result)
	return resultFailed, nil
}

type TestResult struct {
	DeviceID pgtype.UUID `json:"deviceId"`
	Status   string      `json:"status"`
}

// sendTest goes to all devices of a user, also to those that were refused before.
// It ignores the quiet hours, because the user is waiting for it.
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
	sendCtx, cancel := context.WithTimeout(ctx, testLimit)
	defer cancel()
	sent := p.send(sendCtx, devices, message)
	results := make([]TestResult, len(devices))
	for i, device := range devices {
		status, err := p.settle(ctx, device, sent[i])
		if _, refused := errors.AsType[*webpush.RejectedError](err); refused {
			p.logger.WarnContext(ctx, "device was refused", "device_id", device.ID, "error", err)
		} else if err != nil {
			return nil, err
		}
		if status == resultSent && device.RejectedAt.Valid {
			err := p.queries.ClearDeviceRejected(ctx, notificationsdb.ClearDeviceRejectedParams{UserID: user.ID, ID: device.ID})
			if err != nil {
				return nil, fmt.Errorf("clear refusal: %w", err)
			}
		}
		results[i] = TestResult{DeviceID: device.ID, Status: status}
	}
	return results, nil
}

func (p *Push) finish(ctx context.Context, userID, id pgtype.UUID, outcome string) error {
	return wrap("finish delivery", p.queries.FinishDelivery(ctx, notificationsdb.FinishDeliveryParams{UserID: userID, ID: id, Outcome: outcome}))
}

func (p *Push) release(ctx context.Context, userID, id pgtype.UUID) error {
	return wrap("release delivery", p.queries.ReleaseDelivery(ctx, notificationsdb.ReleaseDeliveryParams{UserID: userID, ID: id}))
}

func wrap(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}
