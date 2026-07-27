package sse

import (
	"fmt"
	"sync"
)

// event represents a server-sent event and the storage path associated with the event
type event struct {
	name string // the name of the event
	data string // the payload of the event
	id   int64  // id of the event

	path string // storage path associated with the event
}

// String provides a server-sent event string representation of the event struct
// the string includes two trailing newlines to indicate the end of the SSE
func (e event) String() string {
	var s string
	if e.name != "" {
		s += fmt.Sprintf("event: %s\n", e.name)
	}

	s += fmt.Sprintf("data: %s\n", e.data)
	s += fmt.Sprintf("id: %d\n\n", e.id)

	return s
}

// eventQueue holds a queue of event objects, where operations are held safe with a mutex
type eventQueue struct {
	events []event    // events holds the list of event structs in the queue
	mtx    sync.Mutex // mtx provides locking for the queue
}

// push enqueues an element onto eventQueue
func (eq *eventQueue) push(e event) {
	eq.mtx.Lock()
	defer eq.mtx.Unlock()
	eq.events = append(eq.events, e)
}

// pop dequeues an element from eventQueue.
// It returns ok==false if the queue is empty, in which case the event return value should be disregarded
func (eq *eventQueue) pop() (e event, ok bool) {
	eq.mtx.Lock()
	defer eq.mtx.Unlock()

	if len(eq.events) == 0 {
		return event{}, false
	}

	e = eq.events[0]
	eq.events = eq.events[1:]
	return e, true
}
