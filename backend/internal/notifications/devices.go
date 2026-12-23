package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/notifications/notificationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
	"github.com/Fabverse0/viastra/backend/internal/summaries"
)

// maxDevices keeps one user from making the server call hundreds of addresses.
const maxDevices = 10

const (
	statusActive = "active"
	// statusRejected means that the push service refused a message for good. It is tried
	// again after retryRejected, because the fault may have been on this server.
	statusRejected = "rejected"
	// statusGone means that the browser gave up its subscription. The row stays, so that
	// the browser can tell this from being removed by its user, and registers again.
	statusGone = "gone"
)

// retryRejected is under a day, so that what is sent at the same time every day tries again.
const retryRejected = 20 * time.Hour

var (
	errUnavailable    = errors.New("push is not configured")
	errTooManyDevices = errors.New("too many devices")
	errNotFound       = errors.New("device not found")
	errNoDevices      = errors.New("no devices")
)

type sessionReader interface {
	ActiveUsers(ctx context.Context, sessionIDs []pgtype.UUID) (map[pgtype.UUID]auth.User, error)
}

type summaryReader interface {
	Morning(ctx context.Context, user auth.User, at time.Time) (summaries.Morning, error)
	Weekly(ctx context.Context, user auth.User, at time.Time) (summaries.Weekly, error)
}

type checkInReader interface {
	CheckedIn(ctx context.Context, userID pgtype.UUID, date time.Time) (bool, error)
}

type affirmationRecorder interface {
	RecordShown(ctx context.Context, userID, affirmationID pgtype.UUID, at time.Time) error
}

// Push sends notifications to the browsers that users registered. A browser counts
// only while the session that registered it goes on, because a notification shows
// private text on a computer that others may use.
type Push struct {
	pool         *pgxpool.Pool
	queries      *notificationsdb.Queries
	client       *webpush.Client
	sessions     sessionReader
	summaries    summaryReader
	checkIns     checkInReader
	affirmations affirmationRecorder
	now          func() time.Time
	logger       *slog.Logger
	tests        testLimiter
}

// NewPush takes a nil client when no key is configured. Then nothing is sent.
func NewPush(pool *pgxpool.Pool, client *webpush.Client, sessions sessionReader, summaries summaryReader, checkIns checkInReader, affirmations affirmationRecorder, now func() time.Time, logger *slog.Logger) *Push {
	return &Push{
		pool: pool, queries: notificationsdb.New(pool), client: client, sessions: sessions, summaries: summaries,
		checkIns: checkIns, affirmations: affirmations, now: now, logger: logger,
		tests: testLimiter{until: map[pgtype.UUID]time.Time{}},
	}
}

// Device never shows its endpoint, which is a secret.
type Device struct {
	ID       pgtype.UUID `json:"id"`
	Browser  string      `json:"browser"`
	Platform string      `json:"platform"`
	// Current means that this session registered it.
	Current   bool      `json:"current"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

func toDevice(row notificationsdb.PushSubscription, sessionID pgtype.UUID) Device {
	device := Device{
		ID: row.ID, Browser: row.Browser, Platform: row.Platform, Current: row.SessionID == sessionID,
		Status: statusActive, CreatedAt: row.CreatedAt.Time.UTC(),
	}
	if row.Failure.Valid {
		device.Status = row.Failure.String
	}
	return device
}

func (p *Push) devices(ctx context.Context, userID, sessionID pgtype.UUID) ([]Device, error) {
	rows, _, err := p.activeDevices(ctx, userID)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, len(rows))
	for i, row := range rows {
		devices[i] = toDevice(row, sessionID)
	}
	return devices, nil
}

func (p *Push) activeDevices(ctx context.Context, userID pgtype.UUID) (active []notificationsdb.PushSubscription, ended []pgtype.UUID, err error) {
	rows, err := p.queries.ListDevices(ctx, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("list devices: %w", err)
	}
	active, _, ended, err = p.withoutEnded(ctx, rows)
	return active, ended, err
}

// withoutEnded leaves out the devices whose session ended, and returns those
// sessions with the users of the others.
func (p *Push) withoutEnded(ctx context.Context, rows []notificationsdb.PushSubscription) (active []notificationsdb.PushSubscription, users map[pgtype.UUID]auth.User, ended []pgtype.UUID, err error) {
	sessionIDs := make([]pgtype.UUID, len(rows))
	for i, row := range rows {
		sessionIDs[i] = row.SessionID
	}
	bySession, err := p.sessions.ActiveUsers(ctx, sessionIDs)
	if err != nil {
		return nil, nil, nil, err
	}
	users = make(map[pgtype.UUID]auth.User, len(bySession))
	for _, row := range rows {
		user, ok := bySession[row.SessionID]
		if !ok || user.ID != row.UserID {
			ended = append(ended, row.SessionID)
			continue
		}
		active = append(active, row)
		users[user.ID] = user
	}
	return active, users, ended, nil
}

// register ties a browser to a session. Doing it again updates the browser, also
// when someone else signed in there, but then only with the same keys. It reports
// whether the device is new.
func (p *Push) register(ctx context.Context, userID, sessionID pgtype.UUID, subscription webpush.Subscription, userAgent string) (device Device, created bool, err error) {
	if !p.client.Available() {
		return Device{}, false, errUnavailable
	}
	_, ended, err := p.activeDevices(ctx, userID)
	if err != nil {
		return Device{}, false, err
	}
	// Not in the transaction, where it would hold locks that a running job may want.
	if err := p.queries.DeleteEndedDevices(ctx, ended); err != nil {
		return Device{}, false, fmt.Errorf("delete devices of ended sessions: %w", err)
	}
	endpoint := subscription.Endpoint.Reveal()
	browser, platform := describe(userAgent)
	var row notificationsdb.PushSubscription
	err = pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := p.queries.WithTx(tx)
		if err := q.LockDevices(ctx); err != nil {
			return err
		}
		if err := q.DeleteReplacedDevice(ctx, notificationsdb.DeleteReplacedDeviceParams{
			UserID: userID, SessionID: sessionID, Endpoint: endpoint,
		}); err != nil {
			return err
		}
		others, err := q.CountOtherDevices(ctx, notificationsdb.CountOtherDevicesParams{UserID: userID, Endpoint: endpoint})
		if err != nil {
			return err
		}
		if others >= maxDevices {
			return errTooManyDevices
		}
		row, err = q.SaveDevice(ctx, notificationsdb.SaveDeviceParams{
			UserID: userID, SessionID: sessionID, Endpoint: endpoint,
			P256dh: []byte(subscription.P256dh.Reveal()), AuthSecret: []byte(subscription.Auth.Reveal()), Browser: browser, Platform: platform,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return webpush.ErrInvalidKeys
		}
		return err
	})
	if err != nil {
		return Device{}, false, fmt.Errorf("register device: %w", err)
	}
	return toDevice(row, sessionID), row.CreatedAt.Time.Equal(row.UpdatedAt.Time), nil
}

func (p *Push) remove(ctx context.Context, userID, id pgtype.UUID) error {
	removed, err := p.queries.DeleteDevice(ctx, notificationsdb.DeleteDeviceParams{UserID: userID, ID: id})
	if err != nil {
		return fmt.Errorf("remove device: %w", err)
	}
	if removed == 0 {
		return errNotFound
	}
	return nil
}

func subscriptionOf(row notificationsdb.PushSubscription) webpush.Subscription {
	return webpush.Subscription{
		Endpoint: secret.New(row.Endpoint), P256dh: secret.New(string(row.P256dh)), Auth: secret.New(string(row.AuthSecret)),
	}
}

// The order matters: most browsers also name the ones they descend from.
var (
	browserTokens = [][2]string{
		{"Edg", "edge"}, {"OPR/", "opera"}, {"SamsungBrowser/", "samsung"}, {"Firefox/", "firefox"},
		{"FxiOS/", "firefox"}, {"Chrome/", "chrome"}, {"CriOS/", "chrome"}, {"Safari/", "safari"},
		// An app on the home screen of an iPhone leaves out the name.
		{"iPhone", "safari"}, {"iPad", "safari"},
	}
	platformTokens = [][2]string{
		{"iPhone", "ios"}, {"iPad", "ios"}, {"Android", "android"}, {"Windows", "windows"},
		{"Macintosh", "macos"}, {"CrOS", "chromeos"}, {"Linux", "linux"},
	}
)

// describe says only as much about a device as its owner needs to know it by.
func describe(userAgent string) (browser, platform string) {
	first := func(tokens [][2]string) string {
		for _, token := range tokens {
			if strings.Contains(userAgent, token[0]) {
				return token[1]
			}
		}
		return "other"
	}
	return first(browserTokens), first(platformTokens)
}
