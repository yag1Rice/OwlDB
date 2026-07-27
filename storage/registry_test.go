package storage

import (
	"log/slog"
	"testing"
)

// Helper: create a Registry backed by MapIndex
func newTestRegistry() *Registry {
	collectionFactory := func() DBIndex[string, Collection] { // each database maps to collections
		return newMockIndex[string, Collection]()
	}
	documentFactory := func() DBIndex[string, Document] { // each collection maps to documents
		return newMockIndex[string, Document]()
	}
	return NewRegistry(collectionFactory, documentFactory, nil, nil, nil)
}

// This function is a test function for putting and getting data from a database.
func TestPutAndGetDatabase(t *testing.T) {
	reg := newTestRegistry()

	// PUT database "testdb"
	_, err := reg.databases.Upsert("testdb", func(key string, curr Collection, exists bool) (Collection, error) {
		if exists {
			slog.Error("TestPutAndGetDatabase: database already exists", "dbName", key)
			t.Fatalf("database %s should not exist yet", key)
		}
		return Collection{
			name:      "testdb",
			documents: reg.documentFactory(),
		}, nil
	})
	if err != nil {
		slog.Error("TestPutAndGetDatabase: error creating db", "error", err)
		t.Fatalf("unexpected error creating db: %v", err)
	}

	// GET database "testdb"
	db, found := reg.databases.Find("testdb")
	if !found {
		slog.Error("TestPutAndGetDatabase: database not found after creation", "dbName", "testdb")
		t.Fatalf("expected database %s to exist", "testdb")
	}
	if db.name != "testdb" {
		slog.Error("TestPutAndGetDatabase: database name mismatch", "expected", "testdb", "got", db.name)
		t.Errorf("expected db name 'testdb', got %s", db.name)
	}
}

// This function is to test the duplication of a database.
func TestDuplicateDatabase(t *testing.T) {
	reg := newTestRegistry()

	// First create
	_, err := reg.databases.Upsert("dupdb", func(key string, curr Collection, exists bool) (Collection, error) {
		return Collection{name: key, documents: reg.documentFactory()}, nil
	})

	if err != nil {
		slog.Error("TestDuplicateDatabase: error creating db", "error", err)
		t.Fatalf("unexpected error creating db: %v", err)
	}

	// Second create should hit exists=true
	updated, _ := reg.databases.Upsert("dupdb", func(key string, curr Collection, exists bool) (Collection, error) {
		if !exists {
			slog.Error("TestDuplicateDatabase: database does not exist on second insert", "dbName", key)
			t.Fatalf("expected %s to already exist", key)
		}
		return curr, nil // no change
	})

	if !updated {
		slog.Error("TestDuplicateDatabase: expected updated=true when re-putting db", "dbName", "dupdb")
		t.Errorf("expected updated=true when re-putting db")
	}
}
