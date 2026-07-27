// Package sse implements a simple publish-subscribe manager for server-sent events.
// It allows subscribers to listen for events on specific paths and intervals.
// Events are enqueued and dispatched to subscribers asynchronously using channels, goroutines, and double tiered queues.
// One queue holds incoming events, while each subscriber has their own queue for events they are interested in.
package sse

import (
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
)

// PubSubManager manages subscriptions to events and publishing events in an ordered manner
type PubSubManager struct {
	events        *eventQueue   // events holds the queue of events to be processed
	publishSignal chan bool     // publishSignal synchronizes receiving events and sending them to subscribers
	subscribers   subscriberMap // subscribers holds a map from subscriber ids to subscriber structs
}

// subscriberMap provides concurrent-safe access to the current subscribers
// and enables subscribers to be removed by id
type subscriberMap struct {
	mapping map[int]subscriber // mapping holds a map from subscriber ids to subscriber structs
	mtx     sync.RWMutex       // mtx provides locking for the subscriber map
	id      int                // id holds the last id used for any subscriber
}

// NewPubSubManager creates a new PubSubManager and starts a goroutine for the manager
// to begin listening to events.
func NewPubSubManager() *PubSubManager {
	m := PubSubManager{
		events:        &eventQueue{},
		publishSignal: make(chan bool),
		subscribers: subscriberMap{
			mapping: make(map[int]subscriber),
		},
	}
	go m.listen()
	return &m
}

// listen provides a continuous loop where the manager listens for an incoming publishSignal
// and pops events off of the queue and onto the subscribers' queue.
func (m *PubSubManager) listen() {
	var e event
	for {
		<-m.publishSignal

		var ok bool
		e, ok = m.events.pop()
		if !ok {
			continue
		}

		m.subscribers.mtx.RLock()
		for id := range m.subscribers.mapping {
			m.subscribers.mapping[id].enqueue(e)
		}
		m.subscribers.mtx.RUnlock()
	}
}

// Enqueue adds an event with the given path, name, and data to the event queue.
// It then sends a publishSignal.
func (m *PubSubManager) Enqueue(path, name string, data string) {
	m.events.push(event{
		name: name,
		data: data,
		id:   rand.Int63(),
		path: path,
	})
	go func() { m.publishSignal <- true }()
}

// AddSubscriber adds a new subscriber to the given path and interval.
// interval should be parsed by caller, such that the full interval [,] is represented by the slice ["", string(unicode.MaxRune)]
func (m *PubSubManager) AddSubscriber(path string, interval []string) (chan string, int) {
	sub := newSubscriber(path, interval)

	m.subscribers.mtx.Lock()
	defer m.subscribers.mtx.Unlock()

	m.subscribers.id++
	sub.id = m.subscribers.id
	m.subscribers.mapping[sub.id] = sub

	return sub.inbox, sub.id
}

// RemoveSubscriber removes the subscriber with the given id in the subscribers map, if it exists.
// It then terminates the subscriber's listening behavior by sending a killSignal.
func (m *PubSubManager) RemoveSubscriber(id int) {
	m.subscribers.mtx.Lock()
	defer m.subscribers.mtx.Unlock()

	sub, ok := m.subscribers.mapping[id]
	if !ok {
		err := fmt.Errorf("RemoveSubscriber failed: subscriber %d does not exist", id)
		slog.Error(err.Error())
	}

	delete(m.subscribers.mapping, id)
	go func() { sub.killSignal <- true }()
}
