package notifications

import (
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const testPause = 10 * time.Second

// A tooManyTestsError says when the user may send the next test notification.
type tooManyTestsError struct{ wait time.Duration }

func (e tooManyTestsError) Error() string { return fmt.Sprintf("next test in %v", e.wait) }

// testLimiter lets a user send one test at a time, and the next one after a pause.
type testLimiter struct {
	mu    sync.Mutex
	until map[pgtype.UUID]time.Time // Zero while the test is running.
}

// start returns how long to wait. If that is 0, the test has begun and needs finish.
func (l *testLimiter) start(user pgtype.UUID, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	for other, until := range l.until {
		if !until.IsZero() && !now.Before(until) {
			delete(l.until, other)
		}
	}
	until, waiting := l.until[user]
	switch {
	case !waiting:
		l.until[user] = time.Time{}
		return 0
	case until.IsZero():
		return testPause
	default:
		return until.Sub(now)
	}
}

func (l *testLimiter) finish(user pgtype.UUID, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.until[user] = now.Add(testPause)
}
