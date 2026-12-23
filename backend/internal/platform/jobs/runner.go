// Package jobs runs periodic work when a scheduler outside the server asks for
// it, because a free server may be asleep at the scheduled time.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// The lock holds a transaction open, and Neon ends an idle one after five minutes.
	defaultTimeout = time.Minute
	// How long a job may take to notice that its time is over.
	defaultGrace = 5 * time.Second
	// Taking a lock may have to wake the database or wait for a free connection.
	lockTimeout    = 30 * time.Second
	releaseTimeout = 5 * time.Second
)

const (
	statusOK       = "ok"
	statusFailed   = "failed"
	statusTimedOut = "timed_out"
	// statusSkipped means that another call is taking care of the job.
	statusSkipped = "skipped"
	// statusStuck means that an earlier run was given up on and still has not ended.
	statusStuck = "stuck"
)

// A Job is work that is safe to repeat. Run must return soon after its context
// ends. Its error goes to the log, so it must not quote a token or what a user
// wrote. An error of net/http quotes the whole URL.
type Job struct {
	Name string
	Run  func(ctx context.Context) error
}

// Result is what the caller learns about one job.
type Result struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMS int64  `json:"durationMs"`
}

type Runner struct {
	pool           *pgxpool.Pool
	logger         *slog.Logger
	jobs           []Job
	timeout, grace time.Duration
	// running lets one call at a time use database connections.
	running sync.Mutex
	// unfinished holds the names of the jobs that have not returned.
	unfinished sync.Map
}

func NewRunner(pool *pgxpool.Pool, logger *slog.Logger, jobs ...Job) *Runner {
	return &Runner{pool: pool, logger: logger, jobs: jobs, timeout: defaultTimeout, grace: defaultGrace}
}

// Run runs every job, one after the other. A running job needs two connections,
// its own and the one that holds its lock, so jobs do not run side by side.
func (r *Runner) Run(ctx context.Context) []Result {
	free := r.running.TryLock()
	if free {
		defer r.running.Unlock()
	}
	results := make([]Result, 0, len(r.jobs))
	for _, job := range r.jobs {
		start, status := time.Now(), statusSkipped
		if free {
			status = r.run(ctx, job)
		}
		results = append(results, Result{Name: job.Name, Status: status, DurationMS: time.Since(start).Milliseconds()})
	}
	return results
}

func (r *Runner) run(ctx context.Context, job Job) string {
	// Jobs run one at a time, so this one was left behind by an earlier call. The
	// lock is no proof of that, because the database may have ended its transaction.
	if _, stuck := r.unfinished.Load(job.Name); stuck {
		r.logger.ErrorContext(ctx, "job is still running long after its time limit", "job", job.Name)
		return statusStuck
	}
	release, locked, err := r.lock(ctx, job)
	if err != nil {
		return r.failed(ctx, job, err)
	}
	if !locked {
		return statusSkipped
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	r.unfinished.Store(job.Name, true)
	done := make(chan string, 1)
	go func() {
		defer cancel()
		status := statusOK
		if err := r.call(ctx, job); err != nil {
			status = r.failed(ctx, job, err)
		}
		release()
		r.unfinished.Delete(job.Name)
		done <- status
	}()

	select {
	case status := <-done:
		return status
	case <-ctx.Done():
	}
	select {
	case status := <-done:
		return status
	case <-time.After(r.grace):
		// Nothing can stop the job from here. Later calls report it as stuck.
		r.logger.ErrorContext(ctx, "job ignores its time limit", "job", job.Name)
		return statusTimedOut
	}
}

// lock takes the advisory lock of a job, which another server may hold. The lock
// belongs to a transaction, because connection poolers such as Neon's break locks
// that belong to a session. If the server dies, PostgreSQL releases it.
func (r *Runner) lock(ctx context.Context, job Job) (release func(), locked bool, err error) {
	lockCtx, cancel := context.WithTimeout(ctx, lockTimeout)
	defer cancel()
	tx, err := r.pool.Begin(lockCtx)
	if err != nil {
		return nil, false, fmt.Errorf("begin lock transaction: %w", err)
	}
	release = func() {
		// The job may have used up its time, and the connection is still good.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
		defer cancel()
		if err := tx.Rollback(ctx); err != nil {
			r.logger.WarnContext(ctx, "release job lock", "job", job.Name, "error", err)
		}
	}
	// Advisory locks are shared by all schemas of a database, so the name has the schema in it.
	const query = `SELECT pg_try_advisory_xact_lock(hashtextextended('jobs:' || current_schema() || ':' || $1::text, 0))`
	if err := tx.QueryRow(lockCtx, query, job.Name).Scan(&locked); err != nil {
		release()
		return nil, false, fmt.Errorf("take job lock: %w", err)
	}
	if !locked {
		release()
	}
	return release, locked, nil
}

func (r *Runner) call(ctx context.Context, job Job) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v\n%s", recovered, debug.Stack())
		}
	}()
	return job.Run(ctx)
}

func (r *Runner) failed(ctx context.Context, job Job, err error) string {
	r.logger.ErrorContext(ctx, "job failed", "job", job.Name, "error", err)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return statusTimedOut
	}
	return statusFailed
}
