package storage

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/jsondata"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/patcher"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/sse"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/validator"
	"iter"
	"log/slog"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
)

// mockIndex is a test-only implementation of the DBIndex interface.
type mockIndex[K cmp.Ordered, V any] struct {
	mtx   sync.RWMutex // mutex to protect concurrent access
	index map[K]V      // underlying map to store key-value pairs
}

// newMockIndex creates a new mockIndex for testing.
func newMockIndex[K cmp.Ordered, V any]() *mockIndex[K, V] {
	return &mockIndex[K, V]{
		index: make(map[K]V),
	}
}

// Upsert inserts or updates a key-value pair in the index.
func (m *mockIndex[K, V]) Upsert(key K, onUpsert func(key K, currValue V, exists bool) (newValue V, err error)) (updated bool, err error) {
	m.mtx.Lock()
	defer m.mtx.Unlock()

	currValue, exists := m.index[key]
	newValue, err := onUpsert(key, currValue, exists) // call the upsert function
	if err != nil {
		return false, err
	}
	m.index[key] = newValue
	return exists, nil
}

// Remove deletes a key-value pair from the index.
func (m *mockIndex[K, V]) Remove(key K, onRemove func(key K, currValue V) error) (removedValue V, removed bool, err error) {
	m.mtx.Lock()
	defer m.mtx.Unlock()

	currValue, exists := m.index[key] // check if the key exists
	if !exists {
		var zero V
		return zero, false, fmt.Errorf("key not found")
	}

	if err := onRemove(key, currValue); err != nil { // call the remove function
		var zero V
		return zero, false, err
	}

	delete(m.index, key)
	return currValue, true, nil
}

// Find retrieves a value by key from the index.
func (m *mockIndex[K, V]) Find(key K) (foundValue V, found bool) {
	m.mtx.RLock()
	defer m.mtx.RUnlock()
	val, ok := m.index[key]
	return val, ok
}

// Query returns an iterator over key-value pairs in the specified key range.
func (m *mockIndex[K, V]) Query(ctx context.Context, start K, end K) (iter.Seq2[K, V], error) {
	m.mtx.RLock()
	defer m.mtx.RUnlock()

	var results []struct { // temporary struct to hold key-value pairs
		k K
		v V
	}
	for k, v := range m.index { // iterate over the map
		if k >= start && k < end {
			results = append(results, struct {
				k K
				v V
			}{k, v})
		}
	}

	sort.Slice(results, func(i, j int) bool { // sort results by key
		return results[i].k < results[j].k
	})

	return func(yield func(K, V) bool) {
		for _, kv := range results {
			if !yield(kv.k, kv.v) {
				return
			}
		}
	}, nil
}

var entireRange = []string{"", string(unicode.MaxRune)}

// testDocResponse represents the structure of a document response in tests.
type testDocResponse struct {
	Path string             `json:"path"` // Full path of the document
	Doc  jsondata.JSONValue `json:"doc"`  // The actual document content
	Meta struct {
		CreatedBy      string `json:"createdBy"`      // User who created the document
		CreatedAt      int64  `json:"createdAt"`      // Creation timestamp
		LastModifiedBy string `json:"lastModifiedBy"` // User who last modified the document
		LastModifiedAt int64  `json:"lastModifiedAt"` // Last modification timestamp
	} `json:"meta"`
}

// TestSimpleRegistryWorkflow simulates a complete, standard user workflow.
// It covers creating a registry, adding a database, putting, getting,
// updating, listing, and deleting documents.
func TestSimpleRegistryWorkflow(t *testing.T) {
	// 1. Arrange: Create a new Registry instance
	collectionFactory := func() DBIndex[string, Collection] {
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	}
	reg := NewRegistry(collectionFactory, documentFactory, nil, nil, sse.NewPubSubManager())
	dbName := "testdb"
	username1 := "goku"
	username2 := "vegeta"

	// 2. Act & Assert: Add a new database
	code, err := reg.PutDatabase(dbName)
	if err != nil {
		slog.Error("Failed to add new database", "dbName", dbName, "error", err)
		t.Fatalf("Failed to add new database '%s': %v", dbName, err)
	}
	if code != http.StatusCreated {
		slog.Error("Failed to add new database", "dbName", dbName, "statusCode", code)
		t.Fatalf("Expected status code %d when adding new database, but got %d", http.StatusCreated, code)
	}

	// 3. Act & Assert: Attempt to add a duplicate database, expecting an error
	code, err = reg.PutDatabase(dbName)
	if err == nil {
		slog.Error("Expected an error when adding a duplicate database, but got nil", "dbName", dbName)
		t.Fatalf("Expected an error when adding a duplicate database, but got nil")
	}
	if code != http.StatusBadRequest {
		t.Fatalf("Expected status code %d when adding duplicate database, but got %d", http.StatusBadRequest, code)
	}

	// 4. Act & Assert: Put a new document into the database
	doc1Path := []string{"doc1"}
	doc1Body := []byte(`{"power_level":9001}`)
	code, err = reg.PutDocument(dbName, doc1Path, doc1Body, username1, "")
	if err != nil {
		slog.Error("Failed to put document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to put document '%v': %v", doc1Path, err)
	}
	if code != http.StatusCreated {
		slog.Error("Failed to put document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when putting document, but got %d", http.StatusCreated, code)
	}

	// 5. Act & Assert: Get the document back and verify its contents and metadata
	docBytes, code, err := reg.GetDocument(dbName, doc1Path)
	if err != nil {
		slog.Error("Got unexpected error when getting document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Got unexpected error when getting document: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to get document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected to find document '%v', but it was not found", doc1Path)
	}

	var docResp testDocResponse
	if err := json.Unmarshal(docBytes, &docResp); err != nil {
		slog.Error("Failed to unmarshal document response", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to unmarshal document response: %v", err)
	}

	docResponseBody, err := json.Marshal(docResp.Doc)
	if err != nil {
		slog.Error("Failed to marshal document body for comparison", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to marshal document body for comparison: %v", err)
	}

	if !bytes.Equal(docResponseBody, doc1Body) {
		slog.Error("Document body does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", string(doc1Body), "got", string(docResponseBody))
		t.Errorf("Expected document body '%s', but got '%s'", string(doc1Body), string(docResponseBody))
	}
	if docResp.Meta.CreatedBy != username1 {
		slog.Error("CreatedBy does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", username1, "got", docResp.Meta.CreatedBy)
		t.Errorf("Expected CreatedBy to be '%s', but got '%s'", username1, docResp.Meta.CreatedBy)
	}
	if docResp.Meta.LastModifiedBy != username1 {
		slog.Error("LastModifiedBy does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", username1, "got", docResp.Meta.LastModifiedBy)
		t.Errorf("Expected LastModifiedBy to be '%s', but got '%s'", username1, docResp.Meta.LastModifiedBy)
	}
	if docResp.Path != ("/" + doc1Path[0]) {
		slog.Error("Document path does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", "/"+doc1Path[0], "got", docResp.Path)
		t.Errorf("Expected Path to be '/%v', but got '%s'", doc1Path[0], docResp.Path)
	}

	time.Sleep(2 * time.Millisecond)

	// 6. Act & Assert: Update the document with new content and a different user
	doc1UpdatedBody := []byte(`{"power_level":"over 9000!"}`)
	code, err = reg.PutDocument(dbName, doc1Path, doc1UpdatedBody, username2, "")
	if err != nil {
		slog.Error("Failed to update document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to update document '%v': %v", doc1Path, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to update document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when updating document, but got %d", http.StatusOK, code)
	}

	// 7. Act & Assert: Get the updated document and verify its new state
	updatedDocBytes, code, err := reg.GetDocument(dbName, doc1Path)
	if err != nil {
		slog.Error("Got unexpected error when getting updated document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Got unexpected error when getting updated document: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to get updated document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatal("Expected to find updated document, but it was not found")
	}

	var updatedDocResp testDocResponse
	if err := json.Unmarshal(updatedDocBytes, &updatedDocResp); err != nil {
		slog.Error("Failed to unmarshal updated document response", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to unmarshal document response: %v", err)
	}

	updatedDocResponseBody, err := json.Marshal(updatedDocResp.Doc)
	if err != nil {
		slog.Error("Failed to marshal updated document body for comparison", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to marshal document body for comparison: %v", err)
	}

	if !bytes.Equal(updatedDocResponseBody, doc1UpdatedBody) {
		slog.Error("Updated document body does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", string(doc1UpdatedBody), "got", string(updatedDocResponseBody))
		t.Errorf("Expected updated body '%s', but got '%s'", string(doc1UpdatedBody), string(updatedDocResponseBody))
	}
	// --- Verification of metadata update ---
	if updatedDocResp.Meta.CreatedBy != username1 {
		slog.Error("CreatedBy should remain unchanged after update", "dbName", dbName, "docPath", doc1Path, "expected", username1, "got", updatedDocResp.Meta.CreatedBy)
		t.Errorf("CreatedBy should remain '%s' after update, but got '%s'", username1, updatedDocResp.Meta.CreatedBy)
	}
	if updatedDocResp.Meta.LastModifiedBy != username2 {
		slog.Error("LastModifiedBy should be updated to the new user", "dbName", dbName, "docPath", doc1Path, "expected", username2, "got", updatedDocResp.Meta.LastModifiedBy)
		t.Errorf("LastModifiedBy should now be '%s', but got '%s'", username2, updatedDocResp.Meta.LastModifiedBy)
	}
	if updatedDocResp.Meta.LastModifiedAt <= updatedDocResp.Meta.CreatedAt {
		slog.Error("LastModifiedAt should be greater than CreatedAt after an update", "dbName", dbName, "docPath", doc1Path, "createdAt", updatedDocResp.Meta.CreatedAt, "lastModifiedAt", updatedDocResp.Meta.LastModifiedAt)
		t.Error("LastModifiedAt should be greater than CreatedAt after an update")
	}

	// 8. Act & Assert: Add a second document to the same database
	doc2Path := []string{"doc2"}
	doc2Body := []byte(`{"character":"piccolo"}`)
	code, err = reg.PutDocument(dbName, doc2Path, doc2Body, username1, "")
	if err != nil {
		slog.Error("Failed to put second document", "dbName", dbName, "docPath", doc2Path, "error", err)
		t.Fatalf("Failed to put second document '%v': %v", doc2Path, err)
	}
	if code != http.StatusCreated {
		slog.Error("Failed to put second document", "dbName", dbName, "docPath", doc2Path, "statusCode", code)
		t.Fatalf("Expected to successfully put document '%v', but got %d", doc2Path, code)
	}

	// 9. Act & Assert: List all documents in the database and verify them
	dbBytes, code, err := reg.GetDatabase(dbName, entireRange)
	if err != nil {
		slog.Error("Failed to list documents in database", "dbName", dbName, "error", err)
		t.Fatalf("Failed to list documents in database '%s': %v", dbName, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in database", "dbName", dbName, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents, but got %d", http.StatusOK, code)
	}

	var allDocs []testDocResponse
	if err := json.Unmarshal(dbBytes, &allDocs); err != nil {
		slog.Error("Failed to unmarshal database response", "dbName", dbName, "error", err)
		t.Fatalf("Failed to unmarshal database response: %v", err)
	}

	if len(allDocs) != 2 {
		slog.Error("Expected 2 documents in database listing, but found different count", "dbName", dbName, "foundCount", len(allDocs))
		t.Fatalf("Expected to find 2 documents, but got %d", len(allDocs))
	}

	// Create a map to verify the contents since order is not guaranteed
	expectedDocs := map[string]bool{
		string(doc1UpdatedBody): false,
		string(doc2Body):        false,
	}

	for _, d := range allDocs {
		docBody, err := json.Marshal(d.Doc)
		if err != nil {
			slog.Error("Failed to marshal document body for comparison", "dbName", dbName, "docPath", d.Path, "error", err)
			t.Fatalf("Failed to marshal document body for comparison: %v", err)
		}
		expectedDocs[string(docBody)] = true
	}

	for body, wasFound := range expectedDocs {
		if !wasFound {
			slog.Error("Expected document body not found in database listing", "dbName", dbName, "expectedBody", body)
			t.Errorf("Expected to find document with body '%s' in the database listing, but it was missing", body)
		}
	}

	// 10. Act & Assert: Delete one of the documents
	code, err = reg.DeleteDocument(dbName, doc2Path)
	if err != nil {
		slog.Error("Failed to delete document", "dbName", dbName, "docPath", doc2Path, "error", err)
		t.Fatalf("Failed to delete document '%v': %v", doc2Path, err)
	}
	if code != http.StatusNoContent {
		slog.Error("Failed to delete document", "dbName", dbName, "docPath", doc2Path, "statusCode", code)
		t.Fatalf("Expected status code %d when deleting document, but got %d", http.StatusNoContent, code)
	}

	// 11. Act & Assert: Try to get the deleted document, expecting a not found error
	_, code, err = reg.GetDocument(dbName, doc2Path)
	if code != http.StatusNotFound {
		slog.Error("Expected not found error when getting deleted document", "dbName", dbName, "docPath", doc2Path, "statusCode", code)
		t.Fatalf("Expected status code %d when getting a deleted document, but got %d", http.StatusNotFound, code)
	}
	if err == nil {
		slog.Error("Expected an error when getting a deleted document, but got nil", "dbName", dbName, "docPath", doc2Path)
		t.Fatal("Expected an error when getting a deleted document, but got nil")
	}

	// 12. Act & Assert: List documents again to ensure only one is left
	dbBytes, code, err = reg.GetDatabase(dbName, entireRange)
	if err != nil {
		slog.Error("Failed to list documents in database after deletion", "dbName", dbName, "error", err)
		t.Fatalf("Failed to list documents after deletion: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in database after deletion", "dbName", dbName, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents after deletion, but got %d", http.StatusOK, code)
	}
	var remainingDocs []testDocResponse
	if err := json.Unmarshal(dbBytes, &remainingDocs); err != nil {
		slog.Error("Failed to unmarshal database response after deletion", "dbName", dbName, "error", err)
		t.Fatalf("Failed to unmarshal database response after deletion: %v", err)
	}
	if len(remainingDocs) != 1 {
		slog.Error("Expected 1 document after deletion, but found different count", "dbName", dbName, "foundCount", len(remainingDocs))
		t.Fatalf("Expected 1 document after deletion, but found %d", len(remainingDocs))
	}

	// Verify the remaining document is the correct one
	remainingDocBody, _ := json.Marshal(remainingDocs[0].Doc)
	if !bytes.Equal(remainingDocBody, doc1UpdatedBody) {
		slog.Error("Remaining document body does not match expected", "dbName", dbName, "expected", string(doc1UpdatedBody), "got", string(remainingDocBody))
		t.Errorf("Expected remaining document to have body '%s', but got '%s'", string(doc1UpdatedBody), string(remainingDocBody))
	}

	// 13. Act & Assert: Delete the entire database
	code, err = reg.DeleteDatabase(dbName)
	if err != nil {
		slog.Error("Failed to delete database", "dbName", dbName, "error", err)
		t.Fatalf("Failed to delete database '%s': %v", dbName, err)
	}
	if code != http.StatusNoContent {
		slog.Error("Failed to delete database", "dbName", dbName, "statusCode", code)
		t.Fatalf("Expected status code %d when deleting database, but got %d", http.StatusNoContent, code)
	}

	// 14. Act & Assert: Try to get a document from the deleted database, expecting a not found error
	_, code, err = reg.GetDocument(dbName, doc1Path)
	if code != http.StatusNotFound {
		slog.Error("Expected not found error when getting document from deleted database", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Errorf("Expected status code %d when getting a document from a deleted database, but got %d", http.StatusNotFound, code)
	}
	if err == nil {
		slog.Error("Expected an error when getting a document from a deleted database, but got nil", "dbName", dbName, "docPath", doc1Path)
		t.Errorf("Expected an error when getting a document from a deleted database, but got nil")
	}
}

// TestSimpleErrorConditions covers various failure scenarios and edge cases.
func TestSimpleErrorConditions(t *testing.T) {
	// Arrange: Create a registry and a single database for testing
	collectionFactory := func() DBIndex[string, Collection] {
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	}
	reg := NewRegistry(collectionFactory, documentFactory, nil, nil, nil)
	dbName := "errordb"
	_, _ = reg.PutDatabase(dbName) // Ignore error, TestRegistryWorkflow covers duplicate check
	username := "krillin"

	t.Run("Get document from non-existent database", func(t *testing.T) {
		_, code, err := reg.GetDocument("non-existent-db", []string{"doc1"})
		if code != http.StatusNotFound {
			slog.Error("Failed to get document from non-existent database", "dbName", "non-existent-db", "docPath", "doc1", "error", err)
			t.Errorf("Expected status code %d for a non-existent database, but got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when getting document from non-existent database, but got nil", "dbName", "non-existent-db", "docPath", "doc1")
			t.Errorf("Expected an error for a non-existent database, but got: %v", err)
		}
	})

	t.Run("Get non-existent document from existing database", func(t *testing.T) {
		_, code, err := reg.GetDocument(dbName, []string{"non-existent-doc"})
		if code != http.StatusNotFound {
			slog.Error("Failed to get non-existent document from existing database", "dbName", dbName, "docPath", "non-existent-doc", "error", err)
			t.Errorf("Expected status code %d for a non-existent document, but got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for a non-existent document, but got nil", "dbName", dbName, "docPath", "non-existent-doc")
			t.Errorf("Expected an error for a non-existent document, but got: %v", err)
		}
	})

	t.Run("List documents from non-existent database", func(t *testing.T) {
		_, code, err := reg.GetDatabase("non-existent-db", entireRange)
		if code != http.StatusNotFound {
			slog.Error("Failed to list documents from non-existent database", "dbName", "non-existent-db", "error", err)
			t.Errorf("Expected status code %d for a non-existent database, but got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for a non-existent database, but got nil", "dbName", "non-existent-db")
			t.Errorf("Expected no error for a non-existent document, but got: %v", err)
		}
	})

	t.Run("List documents from an empty database", func(t *testing.T) {
		emptyDbName := "empty-db"
		_, _ = reg.PutDatabase(emptyDbName)
		docsBytes, code, err := reg.GetDatabase(emptyDbName, entireRange)
		if err != nil {
			slog.Error("Failed to list documents in empty database", "dbName", emptyDbName, "error", err)
			t.Fatalf("Got unexpected error when listing an empty database: %v", err)
		}
		if code != http.StatusOK {
			slog.Error("Failed to list documents in empty database", "dbName", emptyDbName, "statusCode", code)
			t.Fatal("Expected to find documents in the database, but it was not found")
		}
		var docs []testDocResponse
		if err := json.Unmarshal(docsBytes, &docs); err != nil {
			slog.Error("Failed to unmarshal documents from empty database", "dbName", emptyDbName, "error", err)
			t.Fatalf("Failed to unmarshal empty database response: %v", err)
		}
		if len(docs) != 0 {
			slog.Error("Expected 0 documents from an empty database, but found some", "dbName", emptyDbName, "foundCount", len(docs))
			t.Errorf("Expected 0 documents from an empty database, but got %d", len(docs))
		}
	})

	t.Run("Delete non-existent document", func(t *testing.T) {
		code, err := reg.DeleteDocument(dbName, []string{"non-existent-doc"})
		if code != http.StatusNotFound {
			slog.Error("Expected not found error when deleting non-existent document", "dbName", dbName, "docPath", "non-existent-doc", "statusCode", code)
			t.Errorf("Expected status code %d for deleting a non-existent document, but got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for deleting a non-existent document, but got nil", "dbName", dbName, "docPath", "non-existent-doc")
			t.Errorf("Expected an error for deleting a non-existent document, but got nil")
		}
	})

	t.Run("Delete document from non-existent database", func(t *testing.T) {
		code, err := reg.DeleteDocument("non-existent-db", []string{"any-doc"})
		if code != http.StatusNotFound {
			slog.Error("Expected not found error when deleting document from non-existent database", "dbName", "non-existent-db", "docPath", "any-doc", "statusCode", code)
			t.Errorf("Expected status code %d for deleting from a non-existent database, but got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for deleting from a non-existent database, but got nil", "dbName", "non-existent-db", "docPath", "any-doc")
			t.Errorf("Expected an error for deleting from a non-existent database, but got nil")
		}
	})

	t.Run("Put document in non-existent database", func(t *testing.T) {
		code, err := reg.PutDocument("non-existent-db", []string{"any-doc"}, []byte(`{"name":"test"}`), username, "")
		if code != http.StatusNotFound {
			slog.Error("Expected not found error when putting document in non-existent database", "dbName", "non-existent-db", "docPath", "any-doc", "statusCode", code)
			t.Errorf("Expected status code %d for putting a document in a non-existent database, but got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for putting a document in a non-existent database, but got nil", "dbName", "non-existent-db", "docPath", "any-doc")
			t.Errorf("Expected an error for putting a document in a non-existent database, but got nil")
		}
	})

	t.Run("Delete a database that does not exist", func(t *testing.T) {
		code, err := reg.DeleteDatabase("non-existent-db")
		if code != http.StatusNotFound {
			slog.Error("Expected not found error when deleting non-existent database", "dbName", "non-existent-db", "statusCode", code)
			t.Errorf("Expected status code %d for deleting a non-existent database, but got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for deleting a non-existent database, but got nil", "dbName", "non-existent-db")
			t.Errorf("Expected an error for deleting a non-existent database, but got nil")
		}
	})

}

// TestNestedPathsAndCollections tests creation and retrieval of documents
// and collections at arbitrary path lengths.
func TestNestedPathsAndCollections(t *testing.T) {
	// Arrange
	collectionFactory := func() DBIndex[string, Collection] {
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	}
	reg := NewRegistry(collectionFactory, documentFactory, nil, nil, sse.NewPubSubManager())
	dbName := "nesteddb"
	username := "shenron"
	_, _ = reg.PutDatabase(dbName)

	// Build a nested structure to test against
	// Path: /docA/colA/docB
	docAPath := []string{"docA"}
	docABody := []byte(`{"name":"docA"}`)
	colAPath := []string{"docA", "colA"}
	docBPath := []string{"docA", "colA", "docB"}
	docBBody := []byte(`{"name":"docB"}`)

	if code, err := reg.PutDocument(dbName, docAPath, docABody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document", "dbName", dbName, "docPath", docAPath, "error", err)
		t.Fatalf("Setup failed: could not create docA. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutCollection(dbName, colAPath); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create collection", "dbName", dbName, "colPath", colAPath, "error", err)
		t.Fatalf("Setup failed: could not create colA. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutDocument(dbName, docBPath, docBBody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document", "dbName", dbName, "docPath", docBPath, "error", err)
		t.Fatalf("Setup failed: could not create docB. Code: %d, Err: %v", code, err)
	}

	t.Run("Put collection at an arbitrary long path", func(t *testing.T) {
		// Act: Put a new collection deep inside the nested structure
		longColPath := []string{"docA", "colA", "docB", "anotherCol"}
		code, err := reg.PutCollection(dbName, longColPath)

		// Assert: Check for successful creation
		if err != nil {
			slog.Error("Failed to put collection at long path", "dbName", dbName, "colPath", longColPath, "error", err)
			t.Fatalf("Failed to put collection at long path '%v': %v", longColPath, err)
		}
		if code != http.StatusCreated {
			slog.Error("Failed to put collection at long path", "dbName", dbName, "colPath", longColPath, "statusCode", code)
			t.Fatalf("Expected status %d for new collection, got %d", http.StatusCreated, code)
		}

		// Verify by creating a document inside the new collection
		docInNewColPath := append(longColPath, "docInNew")
		docInNewColBody := []byte(`{"test":"success"}`)
		code, err = reg.PutDocument(dbName, docInNewColPath, docInNewColBody, username, "")
		if err != nil || code != http.StatusCreated {
			slog.Error("Failed to put document in newly created collection", "dbName", dbName, "docPath", docInNewColPath, "error", err)
			t.Fatalf("Failed to create doc in new collection to verify. Code: %d, Err: %v", code, err)
		}
		docBytes, code, err := reg.GetDocument(dbName, docInNewColPath)
		if err != nil {
			slog.Error("Failed to get document from newly created collection", "dbName", dbName, "docPath", docInNewColPath, "error", err)
			t.Fatalf("Failed to get document from long path: %v", err)
		}
		if code != http.StatusOK {
			slog.Error("Failed to retrieve document from newly created collection", "dbName", dbName, "docPath", docInNewColPath, "statusCode", code)
			t.Errorf("Could not retrieve document from newly created collection, verification failed.")
		}

		var docResp testDocResponse
		if err := json.Unmarshal(docBytes, &docResp); err != nil {
			slog.Error("Failed to unmarshal document response from long path", "dbName", dbName, "docPath", docInNewColPath, "error", err)
			t.Fatalf("Failed to unmarshal response from long path: %v", err)
		}

		if respBody, _ := json.Marshal(docResp.Doc); !bytes.Equal(respBody, docInNewColBody) {
			slog.Error("Document body from newly created collection does not match expected", "dbName", dbName, "docPath", docInNewColPath, "expected", string(docInNewColBody), "got", string(respBody))
			t.Errorf("Expected body '%s', got '%s'", string(docInNewColBody), string(respBody))
		}
		expectedPath := "/" + strings.Join(docInNewColPath, "/")
		if docResp.Path != expectedPath {
			slog.Error("Document path from newly created collection does not match expected", "dbName", dbName, "docPath", docInNewColPath, "expected", expectedPath, "got", docResp.Path)
			t.Errorf("Expected path '%s', got '%s'", expectedPath, docResp.Path)
		}
	})

	t.Run("Put collection where intermediate collection is missing", func(t *testing.T) {
		// Act: Try to put a collection where an intermediate collection does not exist
		invalidColPath := []string{"docA", "nonExistentCol", "docB", "someCol"}
		code, err := reg.PutCollection(dbName, invalidColPath)

		// Assert: Expect failure due to missing intermediate collection
		if err == nil {
			slog.Error("Expected an error when putting collection at path with missing intermediate collection, but got nil", "dbName", dbName, "colPath", invalidColPath)
			t.Fatalf("Expected error when putting collection at path with missing intermediate collection, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when putting collection at path with missing intermediate collection", "dbName", dbName, "colPath", invalidColPath, "statusCode", code)
			t.Fatalf("Expected status %d for missing intermediate collection, got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Put collection where intermediate document is missing", func(t *testing.T) {
		// Act: Try to put a collection where an intermediate document does not exist
		invalidColPath := []string{"docA", "colA", "nonExistentDoc", "someCol"}
		code, err := reg.PutCollection(dbName, invalidColPath)

		// Assert: Expect failure due to missing intermediate document
		if err == nil {
			slog.Error("Expected an error when putting collection at path with missing intermediate document, but got nil", "dbName", dbName, "colPath", invalidColPath)
			t.Fatalf("Expected error when putting collection at path with missing intermediate document, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when putting collection at path with missing intermediate document", "dbName", dbName, "colPath", invalidColPath, "statusCode", code)
			t.Fatalf("Expected status %d for missing intermediate document, got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Put document at an arbitrary long path", func(t *testing.T) {
		// Act: Put a new document deep inside the nested structure
		longDocPath := []string{"docA", "colA", "docB", "colB", "finalDoc"}
		longDocBody := []byte(`{"dragon":"porunga"}`)

		// First, create the collection that will contain the final document
		parentColPath := longDocPath[:len(longDocPath)-1]
		code, err := reg.PutCollection(dbName, parentColPath)
		if err != nil || code != http.StatusCreated {
			slog.Error("Failed to create parent collection for long path document", "dbName", dbName, "colPath", parentColPath, "error", err)
			t.Fatalf("Failed to create parent collection for long path test: %v", err)
		}

		// Now, put the final document
		code, err = reg.PutDocument(dbName, longDocPath, longDocBody, username, "")
		if err != nil {
			slog.Error("Failed to put document at long path", "dbName", dbName, "docPath", longDocPath, "error", err)
			t.Fatalf("Failed to put document at long path '%v': %v", longDocPath, err)
		}
		if code != http.StatusCreated {
			slog.Error("Failed to put document at long path", "dbName", dbName, "docPath", longDocPath, "statusCode", code)
			t.Fatalf("Expected status %d for new doc at long path, got %d", http.StatusCreated, code)
		}

		// Assert: Get the document back and verify it
		docBytes, code, err := reg.GetDocument(dbName, longDocPath)
		if err != nil {
			slog.Error("Failed to get document from long path", "dbName", dbName, "docPath", longDocPath, "error", err)
			t.Fatalf("Failed to get document from long path: %v", err)
		}
		if code != http.StatusOK {
			slog.Error("Failed to retrieve document from long path", "dbName", dbName, "docPath", longDocPath, "statusCode", code)
			t.Fatalf("Expected status %d when getting doc from long path, got %d", http.StatusOK, code)
		}

		var docResp testDocResponse
		if err := json.Unmarshal(docBytes, &docResp); err != nil {
			slog.Error("Failed to unmarshal document response from long path", "dbName", dbName, "docPath", longDocPath, "error", err)
			t.Fatalf("Failed to unmarshal response from long path: %v", err)
		}

		if respBody, _ := json.Marshal(docResp.Doc); !bytes.Equal(respBody, longDocBody) {
			slog.Error("Document body from long path does not match expected", "dbName", dbName, "docPath", longDocPath, "expected", string(longDocBody), "got", string(respBody))
			t.Errorf("Expected body '%s', got '%s'", string(longDocBody), string(respBody))
		}
		expectedPath := "/" + strings.Join(longDocPath, "/")
		if docResp.Path != expectedPath {
			slog.Error("Document path from long path does not match expected", "dbName", dbName, "docPath", longDocPath, "expected", expectedPath, "got", docResp.Path)
			t.Errorf("Expected path '%s', got '%s'", expectedPath, docResp.Path)
		}
	})

	t.Run("Put document where intermediate document is missing", func(t *testing.T) {
		longDocPath := []string{"docA", "colA", "nonExistentDoc", "colB", "finalDoc"}
		longDocBody := []byte(`{"dragon":"porunga"}`)

		// Act: Try to put the document
		code, err := reg.PutDocument(dbName, longDocPath, longDocBody, username, "")

		// Assert: Expect failure due to missing intermediate document
		if err == nil {
			slog.Error("Expected an error when putting document at path with missing intermediate document, but got nil", "dbName", dbName, "docPath", longDocPath)
			t.Fatalf("Expected error when putting document at path with missing intermediate document, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when putting document at path with missing intermediate document", "dbName", dbName, "docPath", longDocPath, "statusCode", code)
			t.Fatalf("Expected status %d for missing intermediate document, got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Get collection", func(t *testing.T) {
		// Arrange: Put a few documents into a specific collection to be fetched
		targetColPath := []string{"docA", "colA"}
		docCPath := append(targetColPath, "docC")
		docDPath := append(targetColPath, "docD")
		docCBody := []byte(`{"name":"docC"}`)
		docDBody := []byte(`{"name":"docD"}`)

		_, err := reg.PutDocument(dbName, docCPath, docCBody, username, "")
		if err != nil {
			slog.Error("Failed to create document for collection retrieval test", "dbName", dbName, "docPath", docCPath, "error", err)
			t.Fatalf("Setup failed: could not create docC. Err: %v", err)
		}
		_, err = reg.PutDocument(dbName, docDPath, docDBody, username, "")
		if err != nil {
			slog.Error("Failed to create document for collection retrieval test", "dbName", dbName, "docPath", docDPath, "error", err)
			t.Fatalf("Setup failed: could not create docD. Err: %v", err)
		}

		// Act: Get the collection
		colBytes, code, err := reg.GetCollection(dbName, targetColPath, entireRange)
		if err != nil {
			slog.Error("Failed to get collection", "dbName", dbName, "colPath", targetColPath, "error", err)
			t.Fatalf("Failed to get collection: %v", err)
		}
		if code != http.StatusOK {
			slog.Error("Failed to retrieve collection", "dbName", dbName, "colPath", targetColPath, "statusCode", code)
			t.Fatalf("Expected status %d for GetCollection, got %d", http.StatusOK, code)
		}

		// Assert: Verify the contents of the collection
		var docsInCol []testDocResponse
		if err := json.Unmarshal(colBytes, &docsInCol); err != nil {
			slog.Error("Failed to unmarshal collection response", "dbName", dbName, "colPath", targetColPath, "error", err)
			t.Fatalf("Failed to unmarshal collection response: %v", err)
		}

		// The collection should contain docB (from setup), docC, and docD.
		if len(docsInCol) != 3 {
			slog.Error("Expected 3 documents in collection, but found different count", "dbName", dbName, "colPath", targetColPath, "foundCount", len(docsInCol))
			t.Fatalf("Expected 3 documents in collection, but got %d", len(docsInCol))
		}

		expectedDocs := map[string]bool{
			string(docBBody): false,
			string(docCBody): false,
			string(docDBody): false,
		}

		for _, d := range docsInCol {
			docBody, _ := json.Marshal(d.Doc)
			key := string(docBody)
			if _, exists := expectedDocs[key]; exists {
				expectedDocs[key] = true
			} else {
				slog.Error("Found unexpected document in collection", "dbName", dbName, "colPath", targetColPath, "docBody", key)
				t.Errorf("Found unexpected document in collection with body: %s", key)
			}
		}

		for body, found := range expectedDocs {
			if !found {
				slog.Error("Expected document body not found in collection", "dbName", dbName, "colPath", targetColPath, "expectedBody", body)
				t.Errorf("Expected to find document with body '%s', but it was missing.", body)
			}
		}

		expectedPath := map[string]bool{
			string("/" + strings.Join(docBPath, "/")): false,
			string("/" + strings.Join(docCPath, "/")): false,
			string("/" + strings.Join(docDPath, "/")): false,
		}

		for _, d := range docsInCol {
			if _, exists := expectedPath[d.Path]; exists {
				expectedPath[d.Path] = true
			} else {
				slog.Error("Found unexpected document path in collection", "dbName", dbName, "colPath", targetColPath, "docPath", d.Path)
				t.Errorf("Found unexpected document path in collection: %s", d.Path)
			}
		}

		for path, found := range expectedPath {
			if !found {
				slog.Error("Expected document path not found in collection", "dbName", dbName, "colPath", targetColPath, "expectedPath", path)
				t.Errorf("Expected to find document with path '%s', but it was missing.", path)
			}
		}
	})

	t.Run("Delete document from a nested path", func(t *testing.T) {
		// Arrange: Create a document to be deleted
		nestedDocPath := []string{"docA", "colA", "docToDelete"}
		nestedDocBody := []byte(`{"status":"temporary"}`)
		code, err := reg.PutDocument(dbName, nestedDocPath, nestedDocBody, username, "")
		if err != nil || code != http.StatusCreated {
			slog.Error("Failed to create document for deletion test", "dbName", dbName, "docPath", nestedDocPath, "error", err)
			t.Fatalf("Setup failed: could not create document to delete. Code: %d, Err: %v", code, err)
		}

		// Act: Delete the document
		code, err = reg.DeleteDocument(dbName, nestedDocPath)
		if err != nil {
			slog.Error("Failed to delete document at nested path", "dbName", dbName, "docPath", nestedDocPath, "error", err)
			t.Fatalf("Failed to delete document at nested path: %v", err)
		}
		if code != http.StatusNoContent {
			slog.Error("Failed to delete document at nested path", "dbName", dbName, "docPath", nestedDocPath, "statusCode", code)
			t.Fatalf("Expected status %d for deleting nested doc, got %d", http.StatusNoContent, code)
		}

		// Assert: Verify the document is gone
		_, code, err = reg.GetDocument(dbName, nestedDocPath)
		if err == nil {
			slog.Error("Expected an error when getting a deleted nested doc, but got nil", "dbName", dbName, "docPath", nestedDocPath)
			t.Fatalf("Expected an error when getting a deleted nested doc, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when getting a deleted nested doc", "dbName", dbName, "docPath", nestedDocPath, "statusCode", code)
			t.Errorf("Expected status %d when getting a deleted nested doc, but got %d", http.StatusNotFound, code)
		}

	})

	t.Run("Delete collection from a nested path", func(t *testing.T) {
		// Arrange: Create a collection and a document inside it to be deleted
		nestedColPath := []string{"docA", "colToDelete"}
		docInColPath := []string{"docA", "colToDelete", "docInside"}
		docInColBody := []byte(`{"status":"also temporary"}`)

		code, err := reg.PutCollection(dbName, nestedColPath)
		if err != nil || code != http.StatusCreated {
			slog.Error("Failed to create collection for deletion test", "dbName", dbName, "colPath", nestedColPath, "error", err)
			t.Fatalf("Setup failed: could not create collection to delete. Code: %d, Err: %v", code, err)
		}
		code, err = reg.PutDocument(dbName, docInColPath, docInColBody, username, "")
		if err != nil || code != http.StatusCreated {
			slog.Error("Failed to create document inside collection for deletion test", "dbName", dbName, "docPath", docInColPath, "error", err)
			t.Fatalf("Setup failed: could not create document inside collection to delete. Code: %d, Err: %v", code, err)
		}

		// Act: Delete the collection
		code, err = reg.DeleteCollection(dbName, nestedColPath)
		if err != nil {
			slog.Error("Failed to delete collection at nested path", "dbName", dbName, "colPath", nestedColPath, "error", err)
			t.Fatalf("Failed to delete collection at nested path: %v", err)
		}
		if code != http.StatusNoContent {
			slog.Error("Failed to delete collection at nested path", "dbName", dbName, "colPath", nestedColPath, "statusCode", code)
			t.Fatalf("Expected status %d for deleting nested collection, got %d", http.StatusNoContent, code)
		}

		// Assert: Verify that trying to access the document inside the deleted collection fails
		_, code, err = reg.GetDocument(dbName, docInColPath)
		if err == nil {
			slog.Error("Expected an error when getting a document from a deleted collection, but got nil", "dbName", dbName, "docPath", docInColPath)
			t.Fatalf("Expected an error when getting a document from a deleted collection, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when getting a document from a deleted collection", "dbName", dbName, "docPath", docInColPath, "statusCode", code)
			t.Errorf("Expected status %d when getting doc from deleted collection, but got %d", http.StatusNotFound, code)
		}
		// Also assert that trying to create a new document in that collection fails
		code, err = reg.PutDocument(dbName, docInColPath, docInColBody, username, "")
		if err == nil {
			slog.Error("Expected an error when putting a document in a deleted collection, but got nil", "dbName", dbName, "docPath", docInColPath)
			t.Fatalf("Expected an error when putting a document in a deleted collection, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when putting a document in a deleted collection", "dbName", dbName, "docPath", docInColPath, "statusCode", code)
			t.Errorf("Expected status %d when putting doc in deleted collection, but got %d", http.StatusNotFound, code)
		}
	})
}

// TestNestedPathsAndCollectionsErrorConditions tests failure modes for nested paths.
func TestNestedPathsAndCollectionsErrorConditions(t *testing.T) {
	// Arrange
	collectionFactory := func() DBIndex[string, Collection] {
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	}
	reg := NewRegistry(collectionFactory, documentFactory, nil, nil, sse.NewPubSubManager())
	dbName := "nested_error_db"
	username := "mr_popo"
	_, _ = reg.PutDatabase(dbName)

	// Setup a valid base structure: /docA/colA
	docAPath := []string{"docA"}
	docABody := []byte(`{"name":"docA"}`)
	colAPath := []string{"docA", "colA"}
	_, _ = reg.PutDocument(dbName, docAPath, docABody, username, "")
	_, _ = reg.PutCollection(dbName, colAPath)

	t.Run("Put document in non-existent parent document", func(t *testing.T) {
		path := []string{"nonExistentDoc", "someCol", "newDoc"}
		body := []byte(`{"a":1}`)
		code, err := reg.PutDocument(dbName, path, body, username, "")
		if code != http.StatusNotFound {
			slog.Error("Failed to put document in non-existent parent document", "dbName", dbName, "docPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when putting a document in a non-existent parent document, but got nil", "dbName", dbName, "docPath", path)
			t.Error("Expected an error, got nil")
		}
	})

	t.Run("Put document in non-existent parent collection", func(t *testing.T) {
		path := []string{"docA", "nonExistentCol", "newDoc"}
		body := []byte(`{"a":1}`)
		code, err := reg.PutDocument(dbName, path, body, username, "")
		if code != http.StatusNotFound {
			slog.Error("Failed to put document in non-existent parent collection", "dbName", dbName, "docPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when putting a document in a non-existent parent collection, but got nil", "dbName", dbName, "docPath", path)
			t.Error("Expected an error, got nil")
		}
	})

	t.Run("Put collection in non-existent parent document", func(t *testing.T) {
		path := []string{"nonExistentDoc", "newCol"}
		code, err := reg.PutCollection(dbName, path)
		if code != http.StatusNotFound {
			slog.Error("Failed to put collection in non-existent parent document", "dbName", dbName, "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when putting a collection in a non-existent parent document, but got nil", "dbName", dbName, "colPath", path)
			t.Error("Expected an error, got nil")
		}
	})

	t.Run("Get document from non-existent nested path", func(t *testing.T) {
		path := []string{"docA", "colA", "nonExistentDoc"}
		_, code, err := reg.GetDocument(dbName, path)
		if code != http.StatusNotFound {
			slog.Error("Failed to get document from non-existent nested path", "dbName", dbName, "docPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when getting a document from a non-existent nested path, but got nil", "dbName", dbName, "docPath", path)
			t.Error("Expected an error, got nil")
		}
	})

	t.Run("Get collection from non-existent nested path", func(t *testing.T) {
		path := []string{"docA", "nonExistentCol"}
		_, code, err := reg.GetCollection(dbName, path, entireRange)
		if code != http.StatusNotFound {
			slog.Error("Failed to get collection from non-existent nested path", "dbName", dbName, "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when getting a collection from a non-existent nested path, but got nil", "dbName", dbName, "colPath", path)
			t.Error("Expected an error, got nil")
		}
	})

	t.Run("Delete document from non-existent nested path", func(t *testing.T) {
		path := []string{"docA", "colA", "nonExistentDoc"}
		code, err := reg.DeleteDocument(dbName, path)
		if code != http.StatusNotFound {
			slog.Error("Failed to delete document from non-existent nested path", "dbName", dbName, "docPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when deleting a document from a non-existent nested path, but got nil", "dbName", dbName, "docPath", path)
			t.Error("Expected an error, got nil")
		}
	})

	t.Run("Delete document from a nested path where parent collection does not exist", func(t *testing.T) {
		// Act: Try to delete a document where the parent collection does not exist
		code, err := reg.DeleteDocument(dbName, []string{"docA", "nonExistentCol", "someDoc"})
		if err == nil {
			slog.Error("Expected an error when deleting a document from a non-existent collection, but got nil", "dbName", dbName, "docPath", []string{"docA", "nonExistentCol", "someDoc"})
			t.Fatalf("Expected an error when deleting a document from a non-existent collection, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when deleting from a non-existent collection", "dbName", dbName, "docPath", []string{"docA", "nonExistentCol", "someDoc"}, "statusCode", code)
			t.Errorf("Expected status %d when deleting from a non-existent collection, but got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Delete document from a nested path where parent document does not exist", func(t *testing.T) {
		// Act: Try to delete a document where the parent document does not exist
		code, err := reg.DeleteDocument(dbName, []string{"nonExistentDoc", "someCol", "someDoc"})
		if err == nil {
			slog.Error("Expected an error when deleting a document from a non-existent parent document, but got nil", "dbName", dbName, "docPath", []string{"nonExistentDoc", "someCol", "someDoc"})
			t.Fatalf("Expected an error when deleting a document from a non-existent parent document, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when deleting from a non-existent parent document", "dbName", dbName, "docPath", []string{"nonExistentDoc", "someCol", "someDoc"}, "statusCode", code)
			t.Errorf("Expected status %d when deleting from a non-existent parent document, but got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Delete collection from non-existent nested path", func(t *testing.T) {
		path := []string{"docA", "nonExistentCol"}
		code, err := reg.DeleteCollection(dbName, path)
		if code != http.StatusNotFound {
			slog.Error("Expected an error when deleting a collection from a non-existent nested path, but got nil", "dbName", dbName, "colPath", path)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error when deleting a collection from a non-existent nested path, but got nil", "dbName", dbName, "colPath", path)
			t.Error("Expected an error, got nil")
		}
	})

	t.Run("Put existing collection", func(t *testing.T) {
		path := []string{"docA", "colA"}
		code, err := reg.PutCollection(dbName, path)
		if code != http.StatusBadRequest {
			slog.Error("Expected bad request error when putting an existing collection", "dbName", dbName, "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, code)
		}
		if err == nil {
			slog.Error("Expected an error for putting an existing collection, but got nil", "dbName", dbName, "colPath", path)
			t.Error("Expected an error for putting an existing collection, but got nil")
		}
	})

	t.Run("Put a collection to a non-existent database", func(t *testing.T) {
		path := []string{"anyCol"}
		code, err := reg.PutCollection("nonExistentDB", path)
		if code != http.StatusNotFound {
			slog.Error("Expected an error for putting a collection in a non-existent database", "dbName", "nonExistentDB", "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for putting a collection in a non-existent database, but got nil", "dbName", "nonExistentDB", "colPath", path)
			t.Error("Expected an error for putting a collection in a non-existent database, but got nil")
		}
	})

	t.Run("Get a collection from a non-existent database", func(t *testing.T) {
		path := []string{"anyCol"}
		_, code, err := reg.GetCollection("nonExistentDB", path, entireRange)
		if code != http.StatusNotFound {
			slog.Error("Expected an error for getting a collection from a non-existent database", "dbName", "nonExistentDB", "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for getting a collection from a non-existent database, but got nil", "dbName", "nonExistentDB", "colPath", path)
			t.Error("Expected an error for getting a collection from a non-existent database, but got nil")
		}
	})

	t.Run("Delete a collection from a non-existent database", func(t *testing.T) {
		path := []string{"anyCol"}
		code, err := reg.DeleteCollection("nonExistentDB", path)
		if code != http.StatusNotFound {
			slog.Error("Expected an error for deleting a collection from a non-existent database", "dbName", "nonExistentDB", "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for deleting a collection from a non-existent database, but got nil", "dbName", "nonExistentDB", "colPath", path)
			t.Error("Expected an error for deleting a collection from a non-existent database, but got nil")
		}
	})

	t.Run("Delete a collection where parent document does not exist", func(t *testing.T) {
		path := []string{"nonExistentDoc", "someCol"}
		code, err := reg.DeleteCollection(dbName, path)
		if code != http.StatusNotFound {
			slog.Error("Expected an error for deleting a collection with non-existent parent document", "dbName", dbName, "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for deleting a collection with non-existent parent document, but got nil", "dbName", dbName, "colPath", path)
			t.Error("Expected an error for deleting a collection with non-existent parent document, but got nil")
		}
	})

	t.Run("Get a collection where parent document does not exist", func(t *testing.T) {
		path := []string{"nonExistentDoc", "someCol"}
		_, code, err := reg.GetCollection(dbName, path, entireRange)
		if code != http.StatusNotFound {
			slog.Error("Expected an error for getting a collection with non-existent parent document", "dbName", dbName, "colPath", path, "statusCode", code)
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, code)
		}
		if err == nil {
			slog.Error("Expected an error for getting a collection with non-existent parent document, but got nil", "dbName", dbName, "colPath", path)
			t.Error("Expected an error for getting a collection with non-existent parent document, but got nil")
		}
	})
}

func TestLONGERNestedPathsAndCollections(t *testing.T) {
	collectionFactory := func() DBIndex[string, Collection] {
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	}
	reg := NewRegistry(collectionFactory, documentFactory, nil, nil, sse.NewPubSubManager())
	dbName := "nesteddb"
	username := "shenron"
	_, _ = reg.PutDatabase(dbName)

	// Build a nested structure to test against
	// Path: /docA/colA/docB
	docAPath := []string{"docA"}
	docABody := []byte(`{"name":"docA"}`)
	colAPath := []string{"docA", "colA"}
	docBPath := []string{"docA", "colA", "docB"}
	docBBody := []byte(`{"name":"docB"}`)
	colBPath := []string{"docA", "colA", "docB", "colB"}
	docCPath := []string{"docA", "colA", "docB", "colB", "docC"}
	docCBody := []byte(`{"name":"docC"}`)
	colCPath := []string{"docA", "colA", "docB", "colB", "docC", "colC"}
	docDPath := []string{"docA", "colA", "docB", "colB", "docC", "colC", "docD"}
	docDBody := []byte(`{"name":"docD"}`)

	if code, err := reg.PutDocument(dbName, docAPath, docABody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document for nested path test", "dbName", dbName, "docPath", docAPath, "error", err)
		t.Fatalf("Setup failed: could not create docA. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutCollection(dbName, colAPath); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create collection for nested path test", "dbName", dbName, "colPath", colAPath, "error", err)
		t.Fatalf("Setup failed: could not create colA. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutDocument(dbName, docBPath, docBBody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document for nested path test", "dbName", dbName, "docPath", docBPath, "error", err)
		t.Fatalf("Setup failed: could not create docB. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutCollection(dbName, colBPath); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create collection for nested path test", "dbName", dbName, "colPath", colBPath, "error", err)
		t.Fatalf("Setup failed: could not create colB. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutDocument(dbName, docCPath, docCBody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document for nested path test", "dbName", dbName, "docPath", docCPath, "error", err)
		t.Fatalf("Setup failed: could not create docC. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutCollection(dbName, colCPath); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create collection for nested path test", "dbName", dbName, "colPath", colCPath, "error", err)
		t.Fatalf("Setup failed: could not create colC. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutDocument(dbName, docDPath, docDBody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document for nested path test", "dbName", dbName, "docPath", docDPath, "error", err)
		t.Fatalf("Setup failed: could not create docD. Code: %d, Err: %v", code, err)
	}

	t.Run("Delete document where parent document does not exist", func(t *testing.T) {
		// Act: Try to delete a document where the parent document does not exist
		code, err := reg.DeleteDocument(dbName, []string{"docA", "colA", "nonExistentDoc", "colB", "docC"})
		if err == nil {
			slog.Error("Expected an error when deleting a document with a non-existent parent document, but got nil", "dbName", dbName, "docPath", []string{"docA", "colA", "nonExistentDoc", "colB", "docC"})
			t.Fatalf("Expected an error when deleting a document with a non-existent parent document, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when deleting with a non-existent parent document", "dbName", dbName, "docPath", []string{"docA", "colA", "nonExistentDoc", "colB", "docC"}, "statusCode", code)
			t.Errorf("Expected status %d when deleting with a non-existent parent document, but got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Delete collection where parent document does not exist", func(t *testing.T) {
		// Act: Try to delete a collection where the parent document does not exist
		code, err := reg.DeleteCollection(dbName, []string{"docA", "colA", "nonExistentDoc", "colB"})
		if err == nil {
			slog.Error("Expected an error when deleting a collection with a non-existent parent document, but got nil", "dbName", dbName, "colPath", []string{"docA", "colA", "nonExistentDoc", "colB"})
			t.Fatalf("Expected an error when deleting a collection with a non-existent parent document, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when deleting with a non-existent parent document", "dbName", dbName, "colPath", []string{"docA", "colA", "nonExistentDoc", "colB"}, "statusCode", code)
			t.Errorf("Expected status %d when deleting with a non-existent parent document, but got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Delete collection where parent collection does not exist", func(t *testing.T) {
		// Act: Try to delete a collection where the parent collection does not exist
		code, err := reg.DeleteCollection(dbName, []string{"docA", "colA", "docB", "nonExistentCol", "docC", "someCol"})
		if err == nil {
			slog.Error("Expected an error when deleting a collection with a non-existent parent collection, but got nil", "dbName", dbName, "colPath", []string{"docA", "colA", "docB", "nonExistentCol", "docC", "someCol"})
			t.Fatalf("Expected an error when deleting a collection with a non-existent parent collection, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when deleting with a non-existent parent collection", "dbName", dbName, "colPath", []string{"docA", "colA", "docB", "nonExistentCol", "docC", "someCol"}, "statusCode", code)
			t.Errorf("Expected status %d when deleting with a non-existent parent collection, but got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Get nested collection", func(t *testing.T) {
		// Act: Get the deepest collection
		colBytes, code, err := reg.GetCollection(dbName, colCPath, entireRange)
		if err != nil {
			slog.Error("Failed to get nested collection", "dbName", dbName, "colPath", colCPath, "error", err)
			t.Fatalf("Failed to get nested collection: %v", err)
		}
		if code != http.StatusOK {
			slog.Error("Failed to get nested collection", "dbName", dbName, "colPath", colCPath, "statusCode", code)
			t.Fatalf("Expected status %d for GetCollection, got %d", http.StatusOK, code)
		}

		// Assert: Verify the contents of the collection
		var docsInCol []testDocResponse
		if err := json.Unmarshal(colBytes, &docsInCol); err != nil {
			slog.Error("Failed to unmarshal collection response", "dbName", dbName, "colPath", colCPath, "error", err)
			t.Fatalf("Failed to unmarshal collection response: %v", err)
		}

		// The collection should contain docD.
		if len(docsInCol) != 1 {
			slog.Error("Unexpected number of documents in nested collection", "dbName", dbName, "colPath", colCPath, "docCount", len(docsInCol))
			t.Fatalf("Expected 1 document in nested collection, but got %d", len(docsInCol))
		}

		expectedBody := string(docDBody)
		if respBody, _ := json.Marshal(docsInCol[0].Doc); string(respBody) != expectedBody {
			slog.Error("Document body in nested collection does not match expected", "dbName", dbName, "colPath", colCPath, "expectedBody", expectedBody, "actualBody", string(respBody))
			t.Errorf("Expected body '%s', got '%s'", expectedBody, string(respBody))
		}
		expectedPath := "/" + strings.Join(docDPath, "/")
		if docsInCol[0].Path != expectedPath {
			slog.Error("Document path in nested collection does not match expected", "dbName", dbName, "colPath", colCPath, "expectedPath", expectedPath, "actualPath", docsInCol[0].Path)
			t.Errorf("Expected path '%s', got '%s'", expectedPath, docsInCol[0].Path)
		}
	})

	t.Run("Get collection where parent document does not exist", func(t *testing.T) {
		// Act: Try to get a collection where the parent document does not exist
		_, code, err := reg.GetCollection(dbName, []string{"docA", "colA", "nonExistentDoc", "colB"}, entireRange)
		if err == nil {
			slog.Error("Expected an error when getting a collection with a non-existent parent document, but got nil", "dbName", dbName, "colPath", []string{"docA", "colA", "nonExistentDoc", "colB"})
			t.Fatalf("Expected an error when getting a collection with a non-existent parent document, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when getting with a non-existent parent document", "dbName", dbName, "colPath", []string{"docA", "colA", "nonExistentDoc", "colB"}, "statusCode", code)
			t.Errorf("Expected status %d when getting with a non-existent parent document, but got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Delete nested document", func(t *testing.T) {
		// Act: Delete the deepest document
		code, err := reg.DeleteDocument(dbName, docDPath)
		if err != nil {
			slog.Error("Failed to delete nested document", "dbName", dbName, "docPath", docDPath, "error", err)
			t.Fatalf("Failed to delete nested document: %v", err)
		}
		if code != http.StatusNoContent {
			slog.Error("Failed to delete nested document", "dbName", dbName, "docPath", docDPath, "statusCode", code)
			t.Fatalf("Expected status %d for deleting nested doc, got %d", http.StatusNoContent, code)
		}

		// Assert: Verify the document is gone
		_, code, err = reg.GetDocument(dbName, docDPath)
		if err == nil {
			slog.Error("Expected an error when getting a deleted nested doc, but got nil", "dbName", dbName, "docPath", docDPath)
			t.Fatalf("Expected an error when getting a deleted nested doc, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when getting a deleted nested doc", "dbName", dbName, "docPath", docDPath, "statusCode", code)
			t.Errorf("Expected status %d when getting a deleted nested doc, but got %d", http.StatusNotFound, code)
		}
	})

	t.Run("Delete nested collection", func(t *testing.T) {
		// Act: Delete the deepest collection
		code, err := reg.DeleteCollection(dbName, colCPath)
		if err != nil {
			slog.Error("Failed to delete nested collection", "dbName", dbName, "colPath", colCPath, "error", err)
			t.Fatalf("Failed to delete nested collection: %v", err)
		}
		if code != http.StatusNoContent {
			slog.Error("Failed to delete nested collection", "dbName", dbName, "colPath", colCPath, "statusCode", code)
			t.Fatalf("Expected status %d for deleting nested collection, got %d", http.StatusNoContent, code)
		}

		// Assert: Verify that trying to access the document inside the deleted collection fails
		_, code, err = reg.GetDocument(dbName, docDPath)
		if err == nil {
			slog.Error("Expected an error when getting a document from a deleted nested collection, but got nil", "dbName", dbName, "docPath", docDPath)
			t.Fatalf("Expected an error when getting a document from a deleted nested collection, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when getting a document from a deleted nested collection", "dbName", dbName, "docPath", docDPath, "statusCode", code)
			t.Errorf("Expected status %d when getting doc from deleted nested collection, but got %d", http.StatusNotFound, code)
		}
		// Also assert that trying to create a new document in that collection fails
		code, err = reg.PutDocument(dbName, docDPath, docDBody, username, "")
		if err == nil {
			slog.Error("Expected an error when putting a document in a deleted nested collection, but got nil", "dbName", dbName, "docPath", docDPath)
			t.Fatalf("Expected an error when putting a document in a deleted nested collection, but got nil")
		}
		if code != http.StatusNotFound {
			slog.Error("Expected not found status when putting a document in a deleted nested collection", "dbName", dbName, "docPath", docDPath, "statusCode", code)
			t.Errorf("Expected status %d when putting doc in deleted nested collection, but got %d", http.StatusNotFound, code)
		}
	})
}

func TestPatchWorkflow(t *testing.T) {
	// Create a new Registry instance
	collectionFactory := func() DBIndex[string, Collection] {
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	}
	schemaValidator, err := validator.NewValidator("test_schema.json")
	if err != nil {
		slog.Error("failed to create schema validator", "error", err)
		t.Fatalf("failed to create schema validator: %v", err)
	}
	docPatcher := patcher.NewPatcher()
	reg := NewRegistry(collectionFactory, documentFactory, schemaValidator, docPatcher, sse.NewPubSubManager())
	dbName := "testdb"
	username1 := "goku"
	username2 := "vegeta"

	// Add a new database
	code, err := reg.PutDatabase(dbName)
	if err != nil {
		slog.Error("Failed to add new database", "dbName", dbName, "error", err)
		t.Fatalf("Failed to add new database '%s': %v", dbName, err)
	}
	if code != http.StatusCreated {
		slog.Error("Failed to add new database", "dbName", dbName, "statusCode", code)
		t.Fatalf("Expected status code %d when adding new database, but got %d", http.StatusCreated, code)
	}

	// Put a new document into the database
	doc1Path := []string{"doc1"}
	doc1Body := []byte(`{"a":1, "b":2, "names": ["lloyd"], "ages": [99]}`)
	code, err = reg.PutDocument(dbName, doc1Path, doc1Body, username1, "")
	if err != nil {
		slog.Error("Failed to put document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to put document '%v': %v", doc1Path, err)
	}
	if code != http.StatusCreated {
		slog.Error("Failed to put document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when putting document, but got %d", http.StatusCreated, code)
	}

	// Get the document back and verify its contents and metadata
	docBytes, code, err := reg.GetDocument(dbName, doc1Path)
	if err != nil {
		slog.Error("Got unexpected error when getting document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Got unexpected error when getting document: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to get document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected to find document '%v', but it was not found", doc1Path)
	}

	var docResp testDocResponse
	if err := json.Unmarshal(docBytes, &docResp); err != nil {
		slog.Error("Failed to unmarshal document response", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to unmarshal document response: %v", err)
	}

	docResponseBody, err := json.Marshal(docResp.Doc)
	if err != nil {
		slog.Error("Failed to marshal document body for comparison", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to marshal document body for comparison: %v", err)
	}

	if !isJSONEqual(docResponseBody, doc1Body, t) {
		slog.Error("Document body does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", string(doc1Body), "got", string(docResponseBody))
		t.Errorf("Expected document body '%s', but got '%s'", string(doc1Body), string(docResponseBody))
	}
	if docResp.Meta.CreatedBy != username1 {
		slog.Error("CreatedBy does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", username1, "got", docResp.Meta.CreatedBy)
		t.Errorf("Expected CreatedBy to be '%s', but got '%s'", username1, docResp.Meta.CreatedBy)
	}
	if docResp.Meta.LastModifiedBy != username1 {
		slog.Error("LastModifiedBy does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", username1, "got", docResp.Meta.LastModifiedBy)
		t.Errorf("Expected LastModifiedBy to be '%s', but got '%s'", username1, docResp.Meta.LastModifiedBy)
	}
	if docResp.Path != ("/" + doc1Path[0]) {
		slog.Error("Document path does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", "/"+doc1Path[0], "got", docResp.Path)
		t.Errorf("Expected Path to be '/%v', but got '%s'", doc1Path[0], docResp.Path)
	}

	// Bad request
	doc1Patches := []byte(`[
	  {
		"op": "ObjectAdd",
		"path": "/c",
		"value": [
	  },
	]`)

	// Test nonexistent doc in existing path
	_, _, code, err = reg.PatchDocument(dbName, []string{"doc2"}, doc1Patches, username2)
	if err == nil || code != http.StatusNotFound {
		slog.Error("Expected 404 on patch document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when patching document, but got %d: %v", http.StatusNotFound, code, err)
	}
	// Test nonexistent doc in nonexisting path
	_, _, code, err = reg.PatchDocument(dbName, []string{"doc1", "col1", "doc2"}, doc1Patches, username2)
	if err == nil || code != http.StatusNotFound {
		slog.Error("Expected 404 on patch document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when patching document, but got %d: %v", http.StatusNotFound, code, err)
	}
	// Test bad request on existing doc
	_, _, code, err = reg.PatchDocument(dbName, doc1Path, doc1Patches, username2)
	if err == nil {
		slog.Error("Expected error on patch", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Expected error on patch'%v': %v", doc1Path, err)
	}
	if code != http.StatusBadRequest {
		slog.Error("Expected 400 on patch document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when patching document, but got %d", http.StatusBadRequest, code)
	}

	// Test patch that does not pass schema validation
	doc1Patches = []byte(`[
	  {
		"op": "ArrayAdd",
		"path": "/names",
		"value": 3 
	  },
	  {
		"op": "ArrayAdd",
		"path": "/ages",
		"value": "lol" 
	  }
	]`)

	patchFailed, message, code, err := reg.PatchDocument(dbName, doc1Path, doc1Patches, username2)
	if err != nil {
		slog.Error("Error on failed patch document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Error on failed patch document '%v': %v", doc1Path, err)
	}
	if code != http.StatusOK {
		slog.Error("Expected 200 on patch document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when patching document, but got %d", http.StatusOK, code)
	}
	if !patchFailed || message == "patch applied" {
		slog.Error("Expected patch failure", "dbName", dbName, "docPath", doc1Path, "patchFailed", patchFailed, "message", message)
		t.Fatalf("Expected patch failure but got patchFailed==%v with message==%q", patchFailed, message)
	}

	// Test failed patch and verify no change to document
	doc1Patches = []byte(`[
	  {
		"op": "ObjectAdd",
		"path": "/c",
		"value": []
	  },
	  {
		"op": "ArrayAdd",
		"path": "/d",
		"value": 4 
	  }
	]`)

	patchFailed, message, code, err = reg.PatchDocument(dbName, doc1Path, doc1Patches, username2)
	if err != nil {
		slog.Error("Error on failed patch document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Error on failed patch document '%v': %v", doc1Path, err)
	}
	if code != http.StatusOK {
		slog.Error("Expected 200 on patch document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when patching document, but got %d", http.StatusOK, code)
	}
	if !patchFailed || message == "patch applied" {
		slog.Error("Expected patch failure", "dbName", dbName, "docPath", doc1Path, "patchFailed", patchFailed, "message", message)
		t.Fatalf("Expected patch failure but got patchFailed==%v with message==%q", patchFailed, message)
	}

	updatedDocBytes, code, err := reg.GetDocument(dbName, doc1Path)
	if err != nil {
		slog.Error("Got unexpected error when getting updated document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Got unexpected error when getting updated document: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to get updated document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatal("Expected to find updated document, but it was not found")
	}

	var updatedDocResp testDocResponse
	if err := json.Unmarshal(updatedDocBytes, &updatedDocResp); err != nil {
		slog.Error("Failed to unmarshal updated document response", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to unmarshal document response: %v", err)
	}

	updatedDocResponseBody, err := json.Marshal(updatedDocResp.Doc)
	if err != nil {
		slog.Error("Failed to marshal updated document body for comparison", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to marshal document body for comparison: %v", err)
	}

	if !isJSONEqual(docResponseBody, updatedDocResponseBody, t) {
		slog.Error("Updated document body does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", string(docResponseBody), "got", string(updatedDocResponseBody))
		t.Errorf("Expected updated body '%s', but got '%s'", string(docResponseBody), string(updatedDocResponseBody))
	}

	time.Sleep(2 * time.Millisecond)

	// Update the document with new content and a different user
	doc1Patches = []byte(`[
	  {
		"op": "ObjectAdd",
		"path": "/c",
		"value": [] 
	  },
	  {
		"op": "ArrayAdd",
		"path": "/c",
		"value": 3
	  },
	  {
		"op": "ArrayAdd",
		"path": "/c",
		"value": 4
	  },
	  {
		"op": "ArrayRemove",
		"path": "/c",
		"value": 5
	  },
	  {
		"op": "ArrayRemove",
		"path": "/c",
		"value": 3
	  }
	]`)

	expectedDoc1BodyBytes := []byte(`{"a":1,"ages":[99],"b":2,"c":[4],"names":["lloyd"]}`)

	patchFailed, message, code, err = reg.PatchDocument(dbName, doc1Path, doc1Patches, username2)
	if err != nil {
		slog.Error("Failed to patch document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to patch document '%v': %v", doc1Path, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to patch document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when patching document, but got %d", http.StatusOK, code)
	}
	if patchFailed {
		slog.Error("Failed to patch document unexpectedly", "dbName", dbName, "docPath", doc1Path, "message", message)
		t.Fatalf("Failed to patch document unexpectedly")
	}
	if message != "patch applied" {
		slog.Error("Patch message unexpected", "dbName", dbName, "docPath", doc1Path, "message", message)
		t.Fatalf("Expected patch message %q but got %q", "patch applied", message)
	}

	// Get the updated document and verify its new state
	updatedDocBytes, code, err = reg.GetDocument(dbName, doc1Path)
	if err != nil {
		slog.Error("Got unexpected error when getting updated document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Got unexpected error when getting updated document: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to get updated document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatal("Expected to find updated document, but it was not found")
	}

	if err := json.Unmarshal(updatedDocBytes, &updatedDocResp); err != nil {
		slog.Error("Failed to unmarshal updated document response", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to unmarshal document response: %v", err)
	}

	updatedDocResponseBody, err = json.Marshal(updatedDocResp.Doc)
	if err != nil {
		slog.Error("Failed to marshal updated document body for comparison", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to marshal document body for comparison: %v", err)
	}

	if !isJSONEqual(expectedDoc1BodyBytes, updatedDocResponseBody, t) {
		slog.Error("Updated document body does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", string(expectedDoc1BodyBytes), "got", string(updatedDocResponseBody))
		t.Errorf("Expected updated body '%s', but got '%s'", string(expectedDoc1BodyBytes), string(updatedDocResponseBody))
	}
	// --- Verification of metadata update ---
	if updatedDocResp.Meta.CreatedBy != username1 {
		slog.Error("CreatedBy should remain unchanged after update", "dbName", dbName, "docPath", doc1Path, "expected", username1, "got", updatedDocResp.Meta.CreatedBy)
		t.Errorf("CreatedBy should remain '%s' after update, but got '%s'", username1, updatedDocResp.Meta.CreatedBy)
	}
	if updatedDocResp.Meta.LastModifiedBy != username2 {
		slog.Error("LastModifiedBy should be updated to the new user", "dbName", dbName, "docPath", doc1Path, "expected", username2, "got", updatedDocResp.Meta.LastModifiedBy)
		t.Errorf("LastModifiedBy should now be '%s', but got '%s'", username2, updatedDocResp.Meta.LastModifiedBy)
	}
	if updatedDocResp.Meta.LastModifiedAt <= updatedDocResp.Meta.CreatedAt {
		slog.Error("LastModifiedAt should be greater than CreatedAt after an update", "dbName", dbName, "docPath", doc1Path, "createdAt", updatedDocResp.Meta.CreatedAt, "lastModifiedAt", updatedDocResp.Meta.LastModifiedAt)
		t.Error("LastModifiedAt should be greater than CreatedAt after an update")
	}
}

func isJSONEqual(aBytes, bBytes []byte, t *testing.T) bool {
	var a jsondata.JSONValue
	if err := json.Unmarshal(aBytes, &a); err != nil {
		slog.Error("Failed to unmarshal", "error", err)
		t.Fatalf("Failed to unmarshal: %v", err)
	}
	var b jsondata.JSONValue
	if err := json.Unmarshal(bBytes, &b); err != nil {
		slog.Error("Failed to unmarshal", "error", err)
		t.Fatalf("Failed to unmarshal: %v", err)
	}
	return reflect.DeepEqual(a, b)
}
