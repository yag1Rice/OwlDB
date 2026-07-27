package storage

import (
	"bytes"
	"encoding/json"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/sse"
	"log/slog"
	"net/http"
	"testing"
	"time"
)

// TestNewDocumentMode tests the PutDocument and GetDocument methods of the Registry with different modes and verifies metadata handling.
func TestNewDocumentMode(t *testing.T) {
	// 1. Arrange: Create a new Registry instance
	collectionFactory := func() DBIndex[string, Collection] {
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] {
		return newMockIndex[string, Document]()
	}
	pubSub := sse.NewPubSubManager()
	reg := NewRegistry(collectionFactory, documentFactory, nil, nil, pubSub)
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

	// 3. Act & Assert: Put a new document into the database w/ overwrite mode
	doc1Path := []string{"doc1"}
	doc1Body := []byte(`{"power_level":9001}`)
	code, err = reg.PutDocument(dbName, doc1Path, doc1Body, username1, "overwrite")
	if err != nil {
		slog.Error("Failed to put document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to put document '%v': %v", doc1Path, err)
	}
	if code != http.StatusCreated {
		slog.Error("Failed to put document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when putting document, but got %d", http.StatusCreated, code)
	}

	// 4. Act & Assert: Get the document back and verify its contents and metadata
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

	// 5. Act & Assert: Update the document with new content and a different user w/ overwrite mode
	doc1UpdatedBody := []byte(`{"power_level":"over 9000!"}`)
	code, err = reg.PutDocument(dbName, doc1Path, doc1UpdatedBody, username2, "overwrite")
	if err != nil {
		slog.Error("Failed to update document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to update document '%v': %v", doc1Path, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to update document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when updating document, but got %d", http.StatusOK, code)
	}

	// 6. Act & Assert: Get the updated document and verify its new state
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

	// 7. Act & Assert: Add a second document to the same database w/ default mode (which is overwrite)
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

	// 8. Act & Assert: List all documents in the database and verify them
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

	// 9. Act & Assert: Try to put a document with nooverwrite mode where the document already exists, expecting a precondition failed error
	code, err = reg.PutDocument(dbName, doc1Path, []byte(`{"power_level":5000}`), username1, "nooverwrite")
	if err == nil {
		slog.Error("Expected error when putting document with nooverwrite mode that already exists", "dbName", dbName, "docPath", doc1Path)
		t.Fatal("Expected error when putting document with nooverwrite mode that already exists, but got nil")
	}
	if code != http.StatusPreconditionFailed {
		slog.Error("Expected precondition failed error when putting document with nooverwrite mode that already exists", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected status code %d when putting document with nooverwrite mode that already exists, but got %d", http.StatusPreconditionFailed, code)
	}

	// 10. Act & Assert: Update the document with new content and a different user w/ default mode
	doc1LatestBody := []byte(`{"power_level":5000}`)
	code, err = reg.PutDocument(dbName, doc1Path, doc1LatestBody, username2, "")
	if err != nil {
		slog.Error("Failed to update document with default mode", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to update document '%v': %v", doc1Path, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to update document with default mode", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatalf("Expected to successfully update document '%v', but got %d", doc1Path, code)
	}

	// 11. Get the updated document and verify its new state
	newDocBytes, code, err := reg.GetDocument(dbName, doc1Path)
	if err != nil {
		slog.Error("Got unexpected error when getting updated document", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Got unexpected error when getting updated document: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to get updated document", "dbName", dbName, "docPath", doc1Path, "statusCode", code)
		t.Fatal("Expected to find updated document, but it was not found")
	}

	var newDocResp testDocResponse
	if err := json.Unmarshal(newDocBytes, &newDocResp); err != nil {
		slog.Error("Failed to unmarshal updated document response", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to unmarshal document response: %v", err)
	}

	newDocResponseBody, err := json.Marshal(newDocResp.Doc)
	if err != nil {
		slog.Error("Failed to marshal updated document body for comparison", "dbName", dbName, "docPath", doc1Path, "error", err)
		t.Fatalf("Failed to marshal document body for comparison: %v", err)
	}

	if !bytes.Equal(newDocResponseBody, doc1LatestBody) {
		slog.Error("Updated document body does not match expected", "dbName", dbName, "docPath", doc1Path, "expected", string(doc1LatestBody), "got", string(newDocResponseBody))
		t.Errorf("Expected updated body '%s', but got '%s'", string(doc1LatestBody), string(newDocResponseBody))
	}
	// --- Verification of metadata update ---
	if newDocResp.Meta.CreatedBy != username1 {
		slog.Error("CreatedBy should remain unchanged after update", "dbName", dbName, "docPath", doc1Path, "expected", username1, "got", newDocResp.Meta.CreatedBy)
		t.Errorf("CreatedBy should remain '%s' after update, but got '%s'", username1, newDocResp.Meta.CreatedBy)
	}
	if newDocResp.Meta.LastModifiedBy != username2 {
		slog.Error("LastModifiedBy should be updated to the new user", "dbName", dbName, "docPath", doc1Path, "expected", username2, "got", newDocResp.Meta.LastModifiedBy)
		t.Errorf("LastModifiedBy should now be '%s', but got '%s'", username2, newDocResp.Meta.LastModifiedBy)
	}
	if newDocResp.Meta.LastModifiedAt <= newDocResp.Meta.CreatedAt {
		slog.Error("LastModifiedAt should be greater than CreatedAt after an update", "dbName", dbName, "docPath", doc1Path, "createdAt", newDocResp.Meta.CreatedAt, "lastModifiedAt", newDocResp.Meta.LastModifiedAt)
		t.Error("LastModifiedAt should be greater than CreatedAt after an update")
	}
}

func TestNewDatabaseInterval(t *testing.T) {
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

	// 3. Act & Assert: Put a new document into the database
	doc1Path := []string{"alpha"}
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

	// 4. Act & Assert: Update the document with new content and a different user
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

	// 5. Act & Assert: Add a second document to the same database
	doc2Path := []string{"bravo"}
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

	// 6. Act & Assert: Add a second document to the same database
	doc3Path := []string{"charlie"}
	doc3Body := []byte(`{"character":"trunks"}`)
	code, err = reg.PutDocument(dbName, doc3Path, doc3Body, username2, "overwrite")
	if err != nil {
		slog.Error("Failed to put second document", "dbName", dbName, "docPath", doc3Path, "error", err)
		t.Fatalf("Failed to put second document '%v': %v", doc3Path, err)
	}
	if code != http.StatusCreated {
		slog.Error("Failed to put second document", "dbName", dbName, "docPath", doc3Path, "statusCode", code)
		t.Fatalf("Expected to successfully put document '%v', but got %d", doc3Path, code)
	}

	// 7. Act & Assert: List all documents in the database and verify them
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

	if len(allDocs) != 3 {
		slog.Error("Expected 3 documents in database listing, but found different count", "dbName", dbName, "foundCount", len(allDocs))
		t.Fatalf("Expected to find 3 documents, but got %d", len(allDocs))
	}

	// Create a map to verify the contents since order is not guaranteed
	expectedDocs := map[string]bool{
		string(doc1UpdatedBody): false,
		string(doc2Body):        false,
		string(doc3Body):        false,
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

	// 8. Act & Assert: List documents in a sub-range and verify only the expected documents are returned
	subRange := []string{"b", "d"} // Should include "bravo" and "charlie", but not "alpha"
	subDbBytes, code, err := reg.GetDatabase(dbName, subRange)
	if err != nil {
		slog.Error("Failed to list documents in sub-range", "dbName", dbName, "subRange", subRange, "error", err)
		t.Fatalf("Failed to list documents in sub-range '%v': %v", subRange, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in sub-range", "dbName", dbName, "subRange", subRange, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents in sub-range, but got %d", http.StatusOK, code)
	}

	var subDocs []testDocResponse
	if err := json.Unmarshal(subDbBytes, &subDocs); err != nil {
		slog.Error("Failed to unmarshal sub-range database response", "dbName", dbName, "subRange", subRange, "error", err)
		t.Fatalf("Failed to unmarshal sub-range database response: %v", err)
	}

	if len(subDocs) != 2 {
		slog.Error("Expected 2 documents in sub-range database listing, but found different count", "dbName", dbName, "subRange", subRange, "foundCount", len(subDocs))
		t.Fatalf("Expected to find 2 documents in sub-range, but got %d", len(subDocs))
	}

	// Create a map to verify the contents since order is not guaranteed
	expectedSubDocs := map[string]bool{
		string(doc2Body): false,
		string(doc3Body): false,
	}

	for _, d := range subDocs {
		docBody, err := json.Marshal(d.Doc)
		if err != nil {
			slog.Error("Failed to marshal document body for comparison", "dbName", dbName, "docPath", d.Path, "error", err)
			t.Fatalf("Failed to marshal document body for comparison: %v", err)
		}
		expectedSubDocs[string(docBody)] = true
	}

	for body, wasFound := range expectedSubDocs {
		if !wasFound {
			slog.Error("Expected document body not found in sub-range database listing", "dbName", dbName, "subRange", subRange, "expectedBody", body)
			t.Errorf("Expected to find document with body '%s' in the sub-range database listing, but it was missing", body)
		}
	}

	// 9. Act & Assert: Try to list documents in an empty range and verify no documents are returned
	emptyRange := []string{"x", "z"} // No documents should fall within this range
	emptyDbBytes, code, err := reg.GetDatabase(dbName, emptyRange)
	if err != nil {
		slog.Error("Failed to list documents in empty range", "dbName", dbName, "emptyRange", emptyRange, "error", err)
		t.Fatalf("Failed to list documents in empty range '%v': %v", emptyRange, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in empty range", "dbName", dbName, "emptyRange", emptyRange, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents in empty range, but got %d", http.StatusOK, code)
	}

	var emptyDocs []testDocResponse
	if err := json.Unmarshal(emptyDbBytes, &emptyDocs); err != nil {
		slog.Error("Failed to unmarshal empty range database response", "dbName", dbName, "emptyRange", emptyRange, "error", err)
		t.Fatalf("Failed to unmarshal empty range database response: %v", err)
	}

	if len(emptyDocs) != 0 {
		slog.Error("Expected 0 documents in empty range database listing, but found different count", "dbName", dbName, "emptyRange", emptyRange, "foundCount", len(emptyDocs))
		t.Fatalf("Expected to find 0 documents in empty range, but got %d", len(emptyDocs))
	}

	// 10. Act & Assert: Try to list documents in inverted range and verify no documents are returned
	invertedRange := []string{"d", "a"} // Invalid range, should return no documents
	invertedDbBytes, code, err := reg.GetDatabase(dbName, invertedRange)
	if err != nil {
		slog.Error("Failed to list documents in inverted range", "dbName", dbName, "invertedRange", invertedRange, "error", err)
		t.Fatalf("Failed to list documents in inverted range '%v': %v", invertedRange, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in inverted range", "dbName", dbName, "invertedRange", invertedRange, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents in inverted range, but got %d", http.StatusOK, code)
	}

	var invertedDocs []testDocResponse
	if err := json.Unmarshal(invertedDbBytes, &invertedDocs); err != nil {
		slog.Error("Failed to unmarshal inverted range database response", "dbName", dbName, "invertedRange", invertedRange, "error", err)
		t.Fatalf("Failed to unmarshal inverted range database response: %v", err)
	}

	if len(invertedDocs) != 0 {
		slog.Error("Expected 0 documents in inverted range database listing, but found different count", "dbName", dbName, "invertedRange", invertedRange, "foundCount", len(invertedDocs))
		t.Fatalf("Expected to find 0 documents in inverted range, but got %d", len(invertedDocs))
	}

}

func TestNewCollectionInterval(t *testing.T) {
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
	docBPath := []string{"docA", "colA", "bravo"}
	docBBody := []byte(`{"name":"docB"}`)
	docCPath := []string{"docA", "colA", "charlie"}
	docCBody := []byte(`{"name":"docC"}`)
	docDPath := []string{"docA", "colA", "delta"}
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
	if code, err := reg.PutDocument(dbName, docCPath, docCBody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document for nested path test", "dbName", dbName, "docPath", docCPath, "error", err)
		t.Fatalf("Setup failed: could not create docC. Code: %d, Err: %v", code, err)
	}
	if code, err := reg.PutDocument(dbName, docDPath, docDBody, username, ""); err != nil || code != http.StatusCreated {
		slog.Error("Failed to create document for nested path test", "dbName", dbName, "docPath", docDPath, "error", err)
		t.Fatalf("Setup failed: could not create docD. Code: %d, Err: %v", code, err)
	}

	// 1. Act & Assert: List all documents in the collection and verify them
	colBytes, code, err := reg.GetCollection(dbName, colAPath, entireRange)

	if err != nil {
		slog.Error("Failed to get nested collection", "dbName", dbName, "colPath", colAPath, "error", err)
		t.Fatalf("Failed to get nested collection: %v", err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to get nested collection", "dbName", dbName, "colPath", colAPath, "statusCode", code)
		t.Fatalf("Expected status %d for GetCollection, got %d", http.StatusOK, code)
	}

	// 2. Assert: Verify the contents of the collection
	var allDocs []testDocResponse

	if err := json.Unmarshal(colBytes, &allDocs); err != nil {
		slog.Error("Failed to unmarshal collection response", "dbName", dbName, "colPath", colAPath, "error", err)
		t.Fatalf("Failed to unmarshal collection response: %v", err)
	}

	if len(allDocs) != 3 {
		slog.Error("Expected 3 documents in collection, but found different count", "dbName", dbName, "colPath", colAPath, "foundCount", len(allDocs))
		t.Fatalf("Expected to find 3 documents, but got %d", len(allDocs))
	}

	// Create a map to verify the contents since order is not guaranteed
	expectedDocs := map[string]bool{
		string(docBBody): false,
		string(docCBody): false,
		string(docDBody): false,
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

	// 3. Act & Assert: List documents in a sub-range and verify only the expected documents are returned
	subRange := []string{"c", "e"} // Should include "charlie" and "delta", but not "alpha" or "bravo"
	subDbBytes, code, err := reg.GetCollection(dbName, colAPath, subRange)
	if err != nil {
		slog.Error("Failed to list documents in sub-range", "dbName", dbName, "subRange", subRange, "error", err)
		t.Fatalf("Failed to list documents in sub-range '%v': %v", subRange, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in sub-range", "dbName", dbName, "subRange", subRange, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents in sub-range, but got %d", http.StatusOK, code)
	}

	var subDocs []testDocResponse
	if err := json.Unmarshal(subDbBytes, &subDocs); err != nil {
		slog.Error("Failed to unmarshal sub-range database response", "dbName", dbName, "subRange", subRange, "error", err)
		t.Fatalf("Failed to unmarshal sub-range database response: %v", err)
	}

	if len(subDocs) != 2 {
		slog.Error("Expected 2 documents in sub-range database listing, but found different count", "dbName", dbName, "subRange", subRange, "foundCount", len(subDocs))
		t.Fatalf("Expected to find 2 documents in sub-range, but got %d", len(subDocs))
	}

	// Create a map to verify the contents since order is not guaranteed
	expectedSubDocs := map[string]bool{
		string(docCBody): false,
		string(docDBody): false,
	}

	for _, d := range subDocs {
		docBody, err := json.Marshal(d.Doc)
		if err != nil {
			slog.Error("Failed to marshal document body for comparison", "dbName", dbName, "docPath", d.Path, "error", err)
			t.Fatalf("Failed to marshal document body for comparison: %v", err)
		}
		expectedSubDocs[string(docBody)] = true
	}

	for body, wasFound := range expectedSubDocs {
		if !wasFound {
			slog.Error("Expected document body not found in sub-range database listing", "dbName", dbName, "subRange", subRange, "expectedBody", body)
			t.Errorf("Expected to find document with body '%s' in the sub-range database listing, but it was missing", body)
		}
	}

	// 4. Act & Assert: Try to list documents in an empty range and verify no documents are returned
	emptyRange := []string{"x", "z"} // No documents should fall within this range
	emptyDbBytes, code, err := reg.GetCollection(dbName, colAPath, emptyRange)
	if err != nil {
		slog.Error("Failed to list documents in empty range", "dbName", dbName, "emptyRange", emptyRange, "error", err)
		t.Fatalf("Failed to list documents in empty range '%v': %v", emptyRange, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in empty range", "dbName", dbName, "emptyRange", emptyRange, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents in empty range, but got %d", http.StatusOK, code)
	}

	var emptyDocs []testDocResponse
	if err := json.Unmarshal(emptyDbBytes, &emptyDocs); err != nil {
		slog.Error("Failed to unmarshal empty range database response", "dbName", dbName, "emptyRange", emptyRange, "error", err)
		t.Fatalf("Failed to unmarshal empty range database response: %v", err)
	}

	if len(emptyDocs) != 0 {
		slog.Error("Expected 0 documents in empty range database listing, but found different count", "dbName", dbName, "emptyRange", emptyRange, "foundCount", len(emptyDocs))
		t.Fatalf("Expected to find 0 documents in empty range, but got %d", len(emptyDocs))
	}

	// 5. Act & Assert: Try to list documents in inverted range and verify no documents are returned
	invertedRange := []string{"e", "c"} // Invalid range, should return no documents
	invertedDbBytes, code, err := reg.GetCollection(dbName, colAPath, invertedRange)
	if err != nil {
		slog.Error("Failed to list documents in inverted range", "dbName", dbName, "invertedRange", invertedRange, "error", err)
		t.Fatalf("Failed to list documents in inverted range '%v': %v", invertedRange, err)
	}
	if code != http.StatusOK {
		slog.Error("Failed to list documents in inverted range", "dbName", dbName, "invertedRange", invertedRange, "statusCode", code)
		t.Fatalf("Expected status code %d when listing documents in inverted range, but got %d", http.StatusOK, code)
	}

	var invertedDocs []testDocResponse
	if err := json.Unmarshal(invertedDbBytes, &invertedDocs); err != nil {
		slog.Error("Failed to unmarshal inverted range database response", "dbName", dbName, "invertedRange", invertedRange, "error", err)
		t.Fatalf("Failed to unmarshal inverted range database response: %v", err)
	}

	if len(invertedDocs) != 0 {
		slog.Error("Expected 0 documents in inverted range database listing, but found different count", "dbName", dbName, "invertedRange", invertedRange, "foundCount", len(invertedDocs))
		t.Fatalf("Expected to find 0 documents in inverted range, but got %d", len(invertedDocs))
	}

}
