package integrations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations/integrationsdb"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

// Why a service refuses a token. The names are stored and shown to the user.
const (
	ReasonTokenRefused      = "token_refused"
	ReasonMissingPermission = "missing_permission"
	// The service has refused every request for lastingLimit.
	reasonServiceBlocked  = "service_blocked"
	reasonTokenUnreadable = "token_unreadable"
)

// A RefusedError means that only the user can help, by connecting again.
type RefusedError struct {
	Reason string
	// Partly means that everything else was fetched, so that it goes on at the usual pace.
	Partly bool
}

func (e RefusedError) Error() string { return "the service refused the token: " + e.Reason }

// A LimitedError means that the service wants no more requests until then.
type LimitedError struct{ Until time.Time }

func (LimitedError) Error() string { return "the service limits the requests" }

var errNotAllowed = errors.New("the user may not use the app")

// ErrUnfinished means that the time was over before the work was. The next run goes on.
var ErrUnfinished = errors.New("no time left")

const (
	// A job has one minute, and a request that started may take ten seconds of it.
	workTime = 40 * time.Second
	// recordTime is for writing down how a sync ended, also when the job is over.
	recordTime       = 3 * time.Second
	refusedInterval  = 24 * time.Hour
	lastingLimit     = 24 * time.Hour
	troubledInterval = 10 * time.Minute
	dueBatch         = 100
)

// A Source is a connected service that is asked for news from time to time.
type Source struct {
	Provider string
	Interval time.Duration
	// Sync fetches the news of one user. It returns the name of the account, or nothing
	// when it did not ask for it. Once its context ends it returns ErrUnfinished.
	Sync func(ctx context.Context, conn Connection, user auth.User) (account string, err error)
}

// Syncer runs sources as jobs.
type Syncer struct {
	service *Service
	users   func(context.Context, []pgtype.UUID) (map[pgtype.UUID]auth.User, error)
	now     func() time.Time
	logger  *slog.Logger
	// workTime is shorter in tests.
	workTime time.Duration
}

func NewSyncer(service *Service, users func(context.Context, []pgtype.UUID) (map[pgtype.UUID]auth.User, error), now func() time.Time, logger *slog.Logger) *Syncer {
	return &Syncer{service: service, users: users, now: now, logger: logger, workTime: workTime}
}

// Job returns the function that syncs every connection whose time has come. It may
// run late, twice, or be cut off.
func (s *Syncer) Job(source Source) func(context.Context) error {
	return func(ctx context.Context) error { return s.run(ctx, source) }
}

func (s *Syncer) run(ctx context.Context, source Source) error {
	// Without a key no token can be read, which is not the fault of any of them.
	if s.service.keys == nil {
		return nil
	}
	ids, err := s.service.queries.ListDueConnections(ctx, integrationsdb.ListDueConnectionsParams{
		Provider: source.Provider, Now: instant(s.now()), MaxRows: dueBatch,
	})
	if err != nil {
		return fmt.Errorf("list due connections: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	users, err := s.users(ctx, ids)
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, s.workTime)
	defer cancel()
	var problems []error
	for _, id := range ids {
		if work.Err() != nil {
			s.logger.WarnContext(ctx, "no time left to sync every connection, the next run goes on", "provider", source.Provider)
			break
		}
		user, ok := users[id]
		if err := s.syncOne(ctx, work, source, id, user, ok); err != nil {
			problems = append(problems, fmt.Errorf("sync %s of user %s: %w", source.Provider, id, err))
		}
	}
	return errors.Join(problems...)
}

// SyncNow runs a source for one user right away, also when the time has not come.
// It works for at most limit, and what is left goes on with the next job. While the
// service limits the requests it returns a LimitedError and asks nothing.
func (s *Syncer) SyncNow(ctx context.Context, source Source, userID pgtype.UUID, limit time.Duration) error {
	if err := s.limit(ctx, source.Provider, userID); err != nil {
		return err
	}
	users, err := s.users(ctx, []pgtype.UUID{userID})
	if err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	user, ok := users[userID]
	if err := s.syncOne(ctx, work, source, userID, user, ok); err != nil {
		return err
	}
	// The service may have set the limit just now.
	return s.limit(context.WithoutCancel(ctx), source.Provider, userID)
}

// limit returns a LimitedError while the service wants no requests.
func (s *Syncer) limit(ctx context.Context, provider string, userID pgtype.UUID) error {
	until, err := s.service.queries.LimitedUntil(ctx, integrationsdb.LimitedUntilParams{
		UserID: userID, Provider: provider, Now: instant(s.now()),
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("check the limit of %s: %w", provider, err)
	}
	return LimitedError{Until: until.Time}
}

// MakeDue lets the next job sync a connection, unless the service limits the requests.
func (s *Service) MakeDue(ctx context.Context, userID pgtype.UUID, provider string, now time.Time) error {
	return s.queries.MakeDue(ctx, integrationsdb.MakeDueParams{UserID: userID, Provider: provider, Now: instant(now)})
}

// syncOne returns only errors that whoever runs the server has to look at.
func (s *Syncer) syncOne(ctx, work context.Context, source Source, id pgtype.UUID, user auth.User, allowed bool) error {
	conn, err := s.service.Connection(work, id, source.Provider)
	switch {
	case errors.Is(err, ErrNotConnected):
		return nil
	case errors.Is(err, secret.ErrInvalid), errors.Is(err, secret.ErrUnknownKey):
		// Reported once. After that the user knows, and the job that encrypts tokens again
		// looks whether the token can be read after all.
		return s.service.noteUnreadable(work, id, source.Provider)
	case err != nil:
		return err
	}
	var account string
	if allowed {
		account, err = source.Sync(work, conn, user)
	} else {
		// The account is archived or may no longer sign in. It should not be first in line.
		err = errNotAllowed
	}

	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTime)
	defer cancel()
	now := s.now()
	refused, isRefused := errors.AsType[RefusedError](err)
	limited, isLimited := errors.AsType[LimitedError](err)
	switch {
	case err == nil:
		return s.service.queries.FinishSync(record, integrationsdb.FinishSyncParams{
			UserID: id, Provider: source.Provider, TokenVersion: conn.version, SyncedAt: instant(now),
			NextSyncAt: instant(now.Add(source.Interval)), AccountName: pgtype.Text{String: account, Valid: account != ""},
		})
	case isRefused:
		s.logger.InfoContext(ctx, "a connected service refuses its token", "provider", source.Provider, "reason", refused.Reason)
		params := integrationsdb.RefuseSyncParams{
			UserID: id, Provider: source.Provider, TokenVersion: conn.version, Reason: refused.Reason,
			AccountName: pgtype.Text{String: account, Valid: account != ""}, NextSyncAt: instant(now.Add(refusedInterval)),
		}
		if refused.Partly {
			params.SyncedAt, params.NextSyncAt = instant(now), instant(now.Add(source.Interval))
		}
		return s.service.queries.RefuseSync(record, params)
	case isLimited:
		since, err := s.service.queries.LimitSync(record, integrationsdb.LimitSyncParams{
			UserID: id, Provider: source.Provider, TokenVersion: conn.version,
			Now: instant(now), Lasting: instant(now.Add(-lastingLimit)), NextSyncAt: instant(limited.Until),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // Disconnected meanwhile.
		}
		s.logger.WarnContext(ctx, "a connected service limits the requests", "provider", source.Provider, "since", since.Time, "until", limited.Until)
		return err
	case errors.Is(err, ErrTokensChanged):
		return nil
	}

	next := now.Add(source.Interval)
	switch {
	case errors.Is(err, errNotAllowed):
		next, err = now.Add(refusedInterval), nil
	case work.Err() != nil || errors.Is(err, ErrUnfinished):
		// Behind those that have been waiting for longer.
		next, err = now, nil
	case errors.Is(err, outbound.ErrTemporary):
		s.logger.WarnContext(ctx, "a connected service has a problem, it is asked again later", "provider", source.Provider, "error", err)
		next, err = now.Add(troubledInterval), nil
	}
	return errors.Join(err, s.service.queries.PostponeSync(record, integrationsdb.PostponeSyncParams{
		UserID: id, Provider: source.Provider, TokenVersion: conn.version, NextSyncAt: instant(next),
	}))
}

// Hold keeps the connection as it is until the transaction ends. It returns
// ErrTokensChanged when the user has disconnected or connected again since conn was
// read, so that what the old token fetched is not stored.
func (s *Service) Hold(ctx context.Context, tx pgx.Tx, conn Connection) error {
	same, err := s.queries.WithTx(tx).HoldConnection(ctx, integrationsdb.HoldConnectionParams{
		UserID: conn.UserID, Provider: conn.Provider, TokenVersion: conn.version,
	})
	if err != nil {
		return fmt.Errorf("hold %s connection: %w", conn.Provider, err)
	}
	if !same {
		return ErrTokensChanged
	}
	return nil
}

// SetMarker stores what the service gave to ask only for changes next time. Empty
// means that there is nothing.
func (s *Service) SetMarker(ctx context.Context, tx pgx.Tx, conn Connection, marker string) error {
	return s.queries.WithTx(tx).SetSyncMarker(ctx, integrationsdb.SetSyncMarkerParams{
		UserID: conn.UserID, Provider: conn.Provider, TokenVersion: conn.version,
		SyncMarker: pgtype.Text{String: marker, Valid: marker != ""},
	})
}

func instant(at time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: at, Valid: true} }

// RetryRefused makes a connection due again that lacks a permission, after the user
// changed what is asked of it.
func (s *Service) RetryRefused(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, provider string, now time.Time) error {
	return s.queries.WithTx(tx).RetryRefused(ctx, integrationsdb.RetryRefusedParams{UserID: userID, Provider: provider, Now: instant(now)})
}
