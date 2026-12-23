// Package live tells the open devices of a user that their data changed, so
// that they load it again. It never sends the data itself. See ADR 0018.
package live

import (
	"errors"
	"slices"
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
	streams map[pgtype.UUID][]*subscription // Oldest first.
	total   int
}

type subscription struct {
	userID   pgtype.UUID
	clientID string
	// changed holds at most one signal. More changes before it is read add nothing.
	changed chan struct{}
	// end stops the stream.
	end func()
}

func newHub() *Hub {
	return &Hub{streams: map[pgtype.UUID][]*subscription{}}
}

// Publish tells every stream of the user that something changed, except those of
// the client that made the change. It never waits for a stream. An empty
// clientID excludes nobody. Work outside a request, such as a job that changes
// what a user sees, has to call it itself.
func (h *Hub) Publish(userID pgtype.UUID, clientID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, sub := range h.streams[userID] {
		if clientID != "" && sub.clientID == clientID {
			continue
		}
		select {
		case sub.changed <- struct{}{}:
		default:
		}
	}
}

// subscribe adds a stream that end stops. A page on a bad network can leave dead
// streams behind, so at the limit it replaces its own oldest one. Below the limit
// it must not, or two streams of one page would keep ending each other.
func (h *Hub) subscribe(userID pgtype.UUID, clientID string, end func()) (*subscription, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.streams[userID]) >= maxStreamsPerUser {
		oldest := slices.IndexFunc(h.streams[userID], func(sub *subscription) bool {
			return clientID != "" && sub.clientID == clientID
		})
		if oldest < 0 {
			return nil, errTooManyForUser
		}
		replaced := h.streams[userID][oldest]
		h.remove(replaced)
		replaced.end()
	}
	if h.total >= maxStreams {
		return nil, errTooMany
	}
	sub := &subscription{userID: userID, clientID: clientID, changed: make(chan struct{}, 1), end: end}
	h.streams[userID] = append(h.streams[userID], sub)
	h.total++
	return sub, nil
}

func (h *Hub) unsubscribe(sub *subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.remove(sub)
}

// remove does nothing for a stream that was replaced before it ended.
func (h *Hub) remove(sub *subscription) {
	streams := h.streams[sub.userID]
	i := slices.Index(streams, sub)
	if i < 0 {
		return
	}
	h.total--
	if len(streams) == 1 {
		delete(h.streams, sub.userID)
		return
	}
	h.streams[sub.userID] = slices.Delete(streams, i, i+1)
}
