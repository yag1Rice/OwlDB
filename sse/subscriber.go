package sse

import (
	"slices"
	"strings"
)

// Struct that holds the information for a subscriber to the event stream
type subscriber struct {
	id            int         // unique identifier for the subscriber
	events        *eventQueue // secondary queue of events for the subscriber
	path          string      // subscribed path
	interval      []string    // subscribed collection interval
	inbox         chan string // channel to send events to the subscriber
	publishSignal chan bool   // signal to publish events
	killSignal    chan bool   // signal to kill the subscriber
}

// This function constructs a new subscriber for the event stream
func newSubscriber(path string, interval []string) subscriber {
	sub := subscriber{
		events:        &eventQueue{},     // secondary queue of events for the subscriber that is initially empty
		path:          path,              // subscribed path
		interval:      interval,          // subscribed collection interval
		inbox:         make(chan string), // channel to send events to the subscriber
		publishSignal: make(chan bool),   // signal to publish events
		killSignal:    make(chan bool),   // signal to kill the subscriber
	}
	go sub.listenAndPublish() // start listening and publishing events for the subscriber
	return sub
}

// This function enqueues an event to the subscriber's event queue and signals to publish it to the subscriber
func (s subscriber) enqueue(e event) {
	s.events.push(e)
	go func() { s.publishSignal <- true }() // signal to publish the event
}

// This function listens for publish signals and sends events to the subscriber's inbox channel
func (s subscriber) listenAndPublish() {
	var e event
	listening := true
	for listening {
		select {
		case <-s.killSignal: // signal to kill the subscriber if received
			listening = false
			close(s.inbox)
		case <-s.publishSignal: // signal to publish an event if received
			var ok bool
			e, ok = s.events.pop() // pop an event from the subscriber's event queue
			if !ok || !s.subscribedPath(e.path) {
				continue
			}
			s.inbox <- e.String()
		}
	}
}

// This function checks if the subscriber is subscribed to the given path
func (s subscriber) subscribedPath(path string) bool {
	if path == s.path { // if the path matches exactly, the subscriber is subscribed
		return true
	}

	// Check for collection or database interval subscription
	subscribedPathElements := strings.Split(s.path, "/")
	if len(subscribedPathElements)%2 != 1 { // not a valid collection path
		return false
	}

	pathElements := strings.Split(path, "/")
	if len(pathElements) <= len(subscribedPathElements) { // path is not long enough to match the subscribed collection
		return false
	}

	collectionPathElements := pathElements[:len(pathElements)-1]
	if !slices.Equal(subscribedPathElements, collectionPathElements) { // path does not match the subscribed collection path up to the document name
		return false
	}

	docName := pathElements[len(pathElements)-1]
	return docName >= s.interval[0] && docName <= s.interval[1] // check if the document name is within the subscribed interval
}
