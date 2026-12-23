// Package live tells the open devices of a user that their data changed, so
// that they load it again. It never sends the data itself. See ADR 0018.
package live

import (
	"errors"
	"sync"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	maxStreamsPerUser = 10
	maxStreams        = 200
)

var (
	errTooManyForUser = errors.New("user has too many open streams")
	errTooMany        = errors.New("server has too many open streams")
)

// Hub knows the open streams of this process.
type Hub struct {
	mu      sync.Mutex
	streams map[pgtype.UUID]map[*subscription]struct{}
	total   int
}

type subscription struct {
	userID   pgtype.UUID
	clientID string
	// changed holds at most one signal. More changes before it is read add nothing.
	changed chan struct{}
}

func newHub() *Hub {
	return &Hub{streams: map[pgtype.UUID]map[*subscription]struct{}{}}
}

// Publish tells every stream of the user that something changed, except those of
// the client that made the change. It never waits for a stream. An empty
// clientID excludes nobody. Work outside a request, such as a job that changes
// what a user sees, has to call it itself.
func (h *Hub) Publish(userID pgtype.UUID, clientID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.streams[userID] {
		if clientID != "" && sub.clientID == clientID {
			continue
		}
		select {
		case sub.changed <- struct{}{}:
		default:
		}
	}
}

func (h *Hub) subscribe(userID pgtype.UUID, clientID string) (*subscription, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.streams[userID]) >= maxStreamsPerUser {
		return nil, errTooManyForUser
	}
	if h.total >= maxStreams {
		return nil, errTooMany
	}
	sub := &subscription{userID: userID, clientID: clientID, changed: make(chan struct{}, 1)}
	if h.streams[userID] == nil {
		h.streams[userID] = map[*subscription]struct{}{}
	}
	h.streams[userID][sub] = struct{}{}
	h.total++
	return sub, nil
}

func (h *Hub) unsubscribe(sub *subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams[sub.userID], sub)
	if len(h.streams[sub.userID]) == 0 {
		delete(h.streams, sub.userID)
	}
	h.total--
}
