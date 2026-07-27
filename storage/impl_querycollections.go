package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
)

// The function `GetDatabase` in the `Registry` struct is used to retrieve documents from a database
// based on the provided database name. Returns 200 if successful; 404 if database not found; 500 if query fails.
func (r *Registry) GetDatabase(dbName string, intervalParams []string) ([]byte, int, error) {

	database, found := r.databases.Find(dbName) // Look for the database in the registry
	if !found {
		return nil, http.StatusNotFound, fmt.Errorf("database not found")
	}

	ctx := context.Background()

	iter, err := database.documents.Query(ctx, intervalParams[0], intervalParams[1]) // Query documents in the database in the given range
	if err != nil {
		slog.Error("GetDatabase: Query failed", "err", err, "dbName", dbName)
		return nil, http.StatusInternalServerError, fmt.Errorf("GetDatabase: %w", err)
	}

	docResponses := make([]docResponse, 0) // Prepare a slice to hold document responses
	for _, doc := range iter {
		docResponse, err := newDocResponse(doc, doc.name)

		if err != nil {
			slog.Error("GetDocument: error creating document response", "error", err)
			return nil, http.StatusInternalServerError, fmt.Errorf("GetDocument: error creating document response: %w", err)
		}

		docResponses = append(docResponses, docResponse)
	}

	encoded, err := json.Marshal(docResponses) // Marshal the document responses into JSON
	if err != nil {
		slog.Error("GetDocument: error marshaling document response", "error", err)
		return nil, http.StatusInternalServerError, fmt.Errorf("GetDocument: error marshaling document response: %w", err)
	}

	return encoded, http.StatusOK, nil
}

// The function `GetCollection` in the `Registry` struct is used to retrieve documents from a specific
// collection within a database based on the provided database name and collection path.
func (r *Registry) GetCollection(dbName string, collectionPath []string, intervalParams []string) ([]byte, int, error) {

	database, found := r.databases.Find(dbName) // Look for the database in the registry
	if !found {
		slog.Error("GetCollection: database not found", "dbName", dbName)
		return nil, http.StatusNotFound, fmt.Errorf("database not found")
	}
	var currentCollection Collection
	var currentDoc Document

	for i := 0; i < len(collectionPath); i++ {
		if i == 0 {
			// First element: look for document in database
			doc, found := database.documents.Find(collectionPath[i])
			if !found {
				return nil, http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", collectionPath[i])
			}
			currentDoc = doc
		} else if i%2 == 1 {
			// Odd indices: look for collection in current document
			collection, found := currentDoc.collections.Find(collectionPath[i])
			if !found {
				return nil, http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", collectionPath[i])
			}
			currentCollection = collection
		} else {
			// Even indices (after 0): look for document in current collection
			doc, found := currentCollection.documents.Find(collectionPath[i])
			if !found {
				return nil, http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", collectionPath[i])
			}
			currentDoc = doc
		}
	}

	ctx := context.Background()

	iter, err := currentCollection.documents.Query(ctx, intervalParams[0], intervalParams[1]) // Query documents in the collection in the given range
	if err != nil {
		slog.Error("GetDatabase: Query failed", "err", err, "dbName", dbName, "collectionPath", collectionPath)
		return nil, http.StatusInternalServerError, fmt.Errorf("GetDatabase: %w", err)
	}

	docResponses := make([]docResponse, 0) // Prepare a slice to hold document responses
	for _, doc := range iter {
		full_path := strings.Join(collectionPath, "/")
		full_path = full_path + "/" + doc.name
		docResponse, err := newDocResponse(doc, full_path)

		if err != nil {
			slog.Error("GetDocument: error creating document response", "error", err)
			return nil, http.StatusInternalServerError, fmt.Errorf("GetDocument: error creating document response: %w", err)
		}

		docResponses = append(docResponses, docResponse)
	}

	encoded, err := json.Marshal(docResponses) // Marshal the document responses into JSON
	if err != nil {
		slog.Error("GetDocument: error marshaling document response", "error", err)
		return nil, http.StatusInternalServerError, fmt.Errorf("GetDocument: error marshaling document response: %w", err)
	}

	return encoded, http.StatusOK, nil
}
