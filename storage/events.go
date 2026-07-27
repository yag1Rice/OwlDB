package storage

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
)

// This is an interface for enquing linearized events to be processed by an event handler.
type eventPublisher interface {
	Enqueue(path, name string, data string) // Enqueue an event to be processed later.
}

// This function sends an event to the event publisher when a document is created, updated, or patched (which is just inserting the patched document
func (r *Registry) sendUpdateEvent(doc Document, dbName string, documentPath []string) error {
	docResp, err := newDocResponse(doc, strings.Join(documentPath, "/")) // create a document response in JSON format for the event that will be sent out
	if err != nil {
		slog.Error("sendEvent: error creating document response", "error", err)
		return fmt.Errorf("sendEvent: error creating document response: %w", err)
	}

	encoded, err := json.Marshal(docResp) // marshal the document response to JSON
	if err != nil {
		slog.Error("sendEvent: error marshaling document response", "error", err)
		return fmt.Errorf("sendEvent: error marshaling document response: %w", err)
	}

	r.eventPublisher.Enqueue(dbName+docResp.Path, "update", string(encoded)) // enqueue the event to the event publisher
	return nil
}

// This function sends an event to the event publisher when a document is deleted
func (r *Registry) sendDeleteEvent(dbName string, remainingPath []string) {
	docPath := "/" + strings.Join(remainingPath, "/") // construct the document path from the remaining path
	if len(remainingPath)%2 == 0 && len(remainingPath) > 0 {
		docPath += "/"
	}

	fullPath := dbName + docPath // construct the full path for the event using the database name and document path

	r.eventPublisher.Enqueue(fullPath, "delete", fmt.Sprintf("\"%s\"", docPath)) // enqueue the event to the event publisher
}
