package requests

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// mockEventSubscriber is a mock implementation of the eventSubscriber interface for testing.
type mockEventSubscriber struct{}

// AddSubscriber returns a channel that will remain empty and a dummy ID.
// This is sufficient because the test only validates the initial snapshot.
func (m *mockEventSubscriber) AddSubscriber(path string, interval []string) (chan string, int) {
	return make(chan string), 1
}

// RemoveSubscriber is a no-op for this test.
func (m *mockEventSubscriber) RemoveSubscriber(id int) {}

func EventsRequest(method, path string, body io.Reader, mode string, interval string) *http.Request {
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Accept", "text/event-stream")
	q := req.URL.Query() // Add query parameters if needed
	q.Set("mode", mode)
	req.URL.RawQuery = q.Encode()
	return req
}

// Testing the events handler with successful authentication and connection
func TestHandleDocumentEventsSuccess(t *testing.T) {

	mockDS := &mockDatastore{
		GetDocumentFunc: func(db string, path []string) ([]byte, int, error) {
			return []byte(`{"doc":"ok"}`), http.StatusOK, nil
		},
	}

	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false), eventSubscriber: &mockEventSubscriber{}}
	server := New(rh)

	w := httptest.NewRecorder()

	req := EventsRequest(http.MethodGet, "/v1/testdb/doc1", nil, "subscribe", "")

	ctx, cancel := context.WithCancel(req.Context())

	req = req.WithContext(ctx)

	done := make(chan bool)
	go func() {
		server.ServeHTTP(w, req)

		done <- true
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("test timed out waiting for ServeHTTP to finish")
	}

	// Check if the connection was successful
	if w.Code != http.StatusOK {
		t.Errorf("expected status 200 OK, got %d", w.Code)
	}

	// Read the event stream
	reader := bufio.NewReader(w.Body)

	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}

	if !strings.HasPrefix(line, "event: update") {
		t.Errorf("expected event stream line to start with 'event: update', got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	if !strings.HasPrefix(line, "data: {\"doc\":\"ok\"}") {
		t.Errorf("expected event stream data to be the document, got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	if !strings.HasPrefix(line, "id: ") {
		t.Errorf("expected event stream id line to start with 'id: ', got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	if line != "\n" {
		t.Errorf("expected event stream to have a blank line after each event, got '%s'", line)
	}
}

func TestHandleCollectionEventsSuccess(t *testing.T) {

	mockDS := &mockDatastore{
		GetCollectionFunc: func(db string, path []string, intervalParams []string) ([]byte, int, error) {
			return []byte(`[{"path":"/doc1","doc":{"doc":"ok1"},"meta":{"createdBy":"user1","createdAt":1234567890,"lastModifiedBy":"user1","lastModifiedAt":1234567890}},{"path":"/doc2","doc":{"doc":"ok2"},"meta":{"createdBy":"user2","createdAt":1234567891,"lastModifiedBy":"user2","lastModifiedAt":1234567891}}]`), http.StatusOK, nil
		},
	}

	rh := RequestHandler{datastore: mockDS, auth: newMockAuthenticator(false), validator: newMockValidator(false), eventSubscriber: &mockEventSubscriber{}}
	server := New(rh)

	w := httptest.NewRecorder()

	req := EventsRequest(http.MethodGet, "/v1/testdb/doc1/coll1/", nil, "subscribe", "")

	ctx, cancel := context.WithCancel(req.Context())

	req = req.WithContext(ctx)

	done := make(chan bool)
	go func() {
		server.ServeHTTP(w, req)
		done <- true
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("test timed out waiting for ServeHTTP to finish")
	}

	// Check if the connection was successful
	if w.Code != http.StatusOK {
		t.Errorf("expected status 200 OK, got %d", w.Code)
	}

	// Read the event stream
	reader := bufio.NewReader(w.Body)

	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}

	if !strings.HasPrefix(line, "event: update") {
		t.Errorf("expected event stream line to start with 'event: update', got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	expectedDataPrefix := "data: {\"path\":\"/doc1\",\"doc\":{\"doc\":\"ok1\"},\"meta\":{\"createdBy\":\"user1\",\"createdAt\":1234567890,\"lastModifiedBy\":\"user1\",\"lastModifiedAt\":1234567890}"
	if !strings.HasPrefix(line, expectedDataPrefix) {
		t.Errorf("expected event stream data to be the collection documents, got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	if !strings.HasPrefix(line, "id: ") {
		t.Errorf("expected event stream id line to start with 'id: ', got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	if line != "\n" {
		t.Errorf("expected event stream to have a blank line after each event, got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}

	if !strings.HasPrefix(line, "event: update") {
		t.Errorf("expected event stream line to start with 'event: update', got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	expectedDataPrefix = "data: {\"path\":\"/doc2\",\"doc\":{\"doc\":\"ok2\"},\"meta\":{\"createdBy\":\"user2\",\"createdAt\":1234567891,\"lastModifiedBy\":\"user2\",\"lastModifiedAt\":1234567891}"
	if !strings.HasPrefix(line, expectedDataPrefix) {
		t.Errorf("expected event stream data to be the collection documents, got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	if !strings.HasPrefix(line, "id: ") {
		t.Errorf("expected event stream id line to start with 'id: ', got '%s'", line)
	}

	line, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed to read from event stream: %v", err)
	}
	if line != "\n" {
		t.Errorf("expected event stream to have a blank line after each event, got '%s'", line)
	}
}
