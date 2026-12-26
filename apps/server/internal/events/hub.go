// Package events tells a user's open apps which data changed.
package events

import (
	"maps"
	"slices"
	"sync"

	"github.com/google/uuid"
)

// Publisher announces changed resources for a user.
type Publisher interface {
	Publish(userID uuid.UUID, resources ...string)
}

// Hub keeps subscribers in memory. It assumes a single server instance.
type Hub struct {
	mu          sync.Mutex
	subscribers map[uuid.UUID]map[*Subscription]struct{}
}

// NewHub creates an empty hub.
func NewHub() *Hub { return &Hub{subscribers: map[uuid.UUID]map[*Subscription]struct{}{}} }

// Subscription merges changes until its reader collects them, so a slow reader
// never blocks a writer and never misses a resource.
type Subscription struct {
	hub     *Hub
	userID  uuid.UUID
	pending map[string]struct{}
	signal  chan struct{}
}

// Subscribe registers a reader. The caller must call Close.
func (h *Hub) Subscribe(userID uuid.UUID) *Subscription {
	subscription := &Subscription{hub: h, userID: userID, pending: map[string]struct{}{}, signal: make(chan struct{}, 1)}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subscribers[userID] == nil {
		h.subscribers[userID] = map[*Subscription]struct{}{}
	}
	h.subscribers[userID][subscription] = struct{}{}
	return subscription
}

// Publish implements Publisher.
func (h *Hub) Publish(userID uuid.UUID, resources ...string) {
	if len(resources) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for subscription := range h.subscribers[userID] {
		for _, resource := range resources {
			subscription.pending[resource] = struct{}{}
		}
		select {
		case subscription.signal <- struct{}{}:
		default:
		}
	}
}

// Ready signals that Take has something to return.
func (s *Subscription) Ready() <-chan struct{} { return s.signal }

// Take returns and clears the changed resources, sorted by name.
func (s *Subscription) Take() []string {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	names := slices.Sorted(maps.Keys(s.pending))
	clear(s.pending)
	return names
}

// Close removes the subscription.
func (s *Subscription) Close() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	delete(s.hub.subscribers[s.userID], s)
	if len(s.hub.subscribers[s.userID]) == 0 {
		delete(s.hub.subscribers, s.userID)
	}
}
