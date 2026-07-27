package storage

import (
	"log/slog"
	"testing"
)

// Create a test "database", which is just a top-level collection
func newTestDatabase() Collection {
	return NewCollection("mydb", func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	})
}

// The TestPutAndGetDocument function tests the functionality of putting and getting a document in a
// database.
func TestPutAndGetDocument(t *testing.T) {
	db := newTestDatabase()

	// PUT document "doc1"
	_, err := db.documents.Upsert("doc1", func(key string, curr Document, exists bool) (Document, error) {
		// now := time.Now().UnixMilli()
		if exists {
			slog.Error("Document already exists", "key", key)
			t.Fatalf("doc %s should not exist yet", key)
		}
		return newDocument(key, []byte(`{"foo":"bar"}`), "alice", func() DBIndex[string, Collection] {
			return newMockIndex[string, Collection]()
		}), nil
	})
	if err != nil {
		slog.Error("Error creating document", "error", err)
		t.Fatalf("unexpected error creating document: %v", err)
	}

	// GET document
	doc, found := db.documents.Find("doc1")
	if !found {
		slog.Error("Document not found", "key", "doc1")
		t.Fatalf("expected document doc1 to exist")
	}
	if string(doc.body) != `{"foo":"bar"}` {
		slog.Error("Document body does not match", "expected", `{"foo":"bar"}`, "got", string(doc.body))
		t.Errorf("expected body {\"foo\":\"bar\"}, got %s", string(doc.body))
	}
}
