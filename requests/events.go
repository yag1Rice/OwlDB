package requests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"github.com/RICE-COMP318-FALL25/owldb-p1group19/jsondata"
)

const subscribeMode = "subscribe"     // subscribeMode is the mode for subscribing to events
const noSubscribeMode = "nosubscribe" // noSubscribeMode is the mode for not subscribing to events

// eventSubscriber defines the interface for managing event subscribers.
type eventSubscriber interface {
	AddSubscriber(path string, interval []string) (chan string, int) // AddSubscriber adds a new subscriber to the given path and interval.
	RemoveSubscriber(id int)                                         // RemoveSubscriber removes a subscriber with the given ID.
}

// writeFlusher is an interface that combines http.ResponseWriter and http.Flusher to support streaming events back to the client.
type writeFlusher interface {
	http.ResponseWriter // writeFlusher is a writer that can flush
	http.Flusher        // flush is a method that flushes the writer
}

// We redefine metadata and docResponse here to ensure that the initial subscription
// snapshot matches the format of subsequent update events.

// metadata holds information about the creation and last modification of a document.
type metadata struct {
	CreatedBy      string `json:"createdBy"`      // username of the creator
	CreatedAt      int64  `json:"createdAt"`      // creation timestamp in milliseconds since epoch
	LastModifiedBy string `json:"lastModifiedBy"` // username of the last modifier
	LastModifiedAt int64  `json:"lastModifiedAt"` // last modification timestamp in milliseconds since epoch
}

// docResponse represents the JSON response structure for a document, including its path, content, and metadata.
type docResponse struct {
	Path string             `json:"path"` // full path to the document
	Doc  jsondata.JSONValue `json:"doc"`  // parsed JSON content of the document
	Meta metadata           `json:"meta"` // metadata of the document
}

// handleSubscription upgrades the HTTP connection to an SSE stream, sends the
// initial snapshot, registers the subscriber for the given path/interval, and
// forwards update/delete events and periodic keep-alives until the client
// disconnects.
func (rh *RequestHandler) handleSubscription(
	w http.ResponseWriter,
	r *http.Request,
	messages []byte,
	dbName string,
	remainingPath []string,
	interval []string,
) {
	wf, ok := w.(writeFlusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	slog.Info("Converted to writeFlusher")

	// Set up event stream connection
	wf.Header().Set("Content-Type", "text/event-stream")
	wf.Header().Set("Cache-Control", "no-cache")
	wf.Header().Set("Connection", "keep-alive")
	wf.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Last-Event-ID")
	wf.Header().Set("Access-Control-Allow-Origin", "*")
	wf.WriteHeader(http.StatusOK)
	wf.Flush()

	slog.Info("Sent headers")

	if len(remainingPath)%2 == 1 { // Subscription for a document
		send(wf, stringifyEvent(string(messages)))
	} else { // Subscription for a collection
		var docs []docResponse
		if err := json.Unmarshal(messages, &docs); err != nil {
			writeServerErrorResponse(w, fmt.Sprintf("handleSubscription: error unmarshaling array of docResponse: %v", err))
			return
		}

		// Marshal the documents and send the events
		var doc docResponse
		for _, doc = range docs {
			encoded, err := json.Marshal(doc)
			if err != nil {
				writeServerErrorResponse(w, fmt.Sprintf("handleSubscription: error marshaling docResponse: %v", err))
				return
			}
			// Send the event
			send(wf, stringifyEvent(string(encoded)))
		}
	}

	path := dbName
	if len(remainingPath) > 0 {
		path += "/" + strings.Join(remainingPath, "/")
	}

	// Add the subscriber to the event subscriber
	inbox, subscriberId := rh.eventSubscriber.AddSubscriber(path, interval)

	// Create a ticker to send keep-alive messages every 15 seconds
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			rh.eventSubscriber.RemoveSubscriber(subscriberId)
			return
		case message := <-inbox:
			send(wf, message)
		case <-ticker.C:
			send(wf, ": keep alive \n\n")
		}
	}
}

// send writes the given SSE-formatted message to the client and flushes the
// connection. If the write fails, it logs the error and returns without
// flushing.
func send(wf writeFlusher, message string) {
	var evt bytes.Buffer
	evt.WriteString(message)

	slog.Info("Sending", "msg", evt.String())

	// Send event (don't call Flush if Write fails)
	_, err := wf.Write(evt.Bytes())
	if err != nil {
		slog.Error("Failed to write to writeFlusher", "error", err)
		return
	}
	wf.Flush()
}

// stringifyEvent wraps the provided data string in a minimal SSE "update"
// event envelope, assigning a random id and returning the formatted message.
func stringifyEvent(data string) string {
	var s string
	s += "event: update\n"
	s += fmt.Sprintf("data: %s\n", data)
	s += fmt.Sprintf("id: %d\n\n", rand.Int63())

	return s
}
