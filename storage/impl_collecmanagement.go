package storage

import (
	"fmt"
	"log/slog"
	"net/http"
)

// The `PutCollection` function in the provided code snippet is a method of the `Registry` struct. It
// is used to add or update a collection within a specified database in the storage system.
func (r *Registry) PutCollection(dbName string, collectionPath []string) (int, error) {
	database, dbFound := r.databases.Find(dbName)
	if !dbFound {
		return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", dbName)
	}
	var currentCollection Collection
	var currentDoc Document

	for i := 0; i < len(collectionPath)-1; i++ {
		if i == 0 {
			// First element: look for document in database
			doc, found := database.documents.Find(collectionPath[i])
			if !found {
				return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", collectionPath[i])
			}
			currentDoc = doc
		} else if i%2 == 1 {
			// Odd indices: look for collection in current document
			collection, found := currentDoc.collections.Find(collectionPath[i])
			if !found {
				return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", collectionPath[i])
			}
			currentCollection = collection
		} else {
			// Even indices (after 0): look for document in current collection
			doc, found := currentCollection.documents.Find(collectionPath[i])
			if !found {
				return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", collectionPath[i])
			}
			currentDoc = doc
		}
	}
	// There may be a case where there is an error when trying to create a new collection that isn't just "already exists"
	_, err := currentDoc.collections.Upsert(collectionPath[len(collectionPath)-1], func(key string, currValue Collection, exists bool) (newValue Collection, err error) {
		if exists {
			slog.Error("Expected an error when creating a collection that already exists", "dbName", dbName, "colPath", key)
			return Collection{}, fmt.Errorf("unable to create %s: exists", key)
		}
		return NewCollection(collectionPath[len(collectionPath)-1], r.documentFactory), nil
	})
	if err != nil {
		slog.Error("PutCollection: Upsert failed", "err", err, "dbName", dbName, "colPath", collectionPath)
		return http.StatusBadRequest, err
	}

	return http.StatusCreated, nil
}

// The `DeleteCollection` function in the provided code snippet is a method of the `Registry` struct.
// It is used to delete a collection from a specified database within the storage system.
func (r *Registry) DeleteCollection(dbName string, collectionPath []string) (int, error) {
	database, dbFound := r.databases.Find(dbName)
	if !dbFound {
		return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", dbName)
	}
	var currentCollection Collection
	var currentDoc Document

	for i := 0; i < len(collectionPath)-1; i++ {
		if i == 0 {
			// First element: look for document in database
			doc, found := database.documents.Find(collectionPath[i])
			if !found {
				return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", collectionPath[i])
			}
			currentDoc = doc
		} else if i%2 == 1 {
			// Odd indices: look for collection in current document
			collection, found := currentDoc.collections.Find(collectionPath[i])
			if !found {
				return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", collectionPath[i])
			}
			currentCollection = collection
		} else {
			// Even indices (after 0): look for document in current collection
			doc, found := currentCollection.documents.Find(collectionPath[i])
			if !found {
				return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", collectionPath[i])
			}
			currentDoc = doc
		}
	}

	_, removed, err := currentDoc.collections.Remove(collectionPath[len(collectionPath)-1], func(key string, currValue Collection) (err error) {
		r.sendDeleteEvent(dbName, collectionPath)
		return
	})

	if err != nil || !removed {
		// err may be non-nil if key is not in DBIndex or the onRemove call failed
		slog.Error(fmt.Sprintf("DeleteCollection: deletion failed (likely because collection %v not found)", collectionPath[len(collectionPath)-1]))
		return http.StatusNotFound, fmt.Errorf("not found")
	}

	return http.StatusNoContent, nil
}
