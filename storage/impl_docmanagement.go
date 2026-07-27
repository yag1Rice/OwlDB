package storage

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
)

// The `GetDocument` function in the provided code snippet is a method of the `Registry` struct. It is
// used to retrieve a specific document from a database based on the provided database name and
// document path.
func (r *Registry) GetDocument(dbName string, documentPath []string) ([]byte, int, error) {

	database, found := r.databases.Find(dbName)
	if !found {
		return nil, http.StatusNotFound, fmt.Errorf("containing database %v not found", dbName)
	}

	var currentDoc Document
	var currentCollection Collection

	for i := 0; i < len(documentPath); i++ {
		if i == 0 {
			// First element: look for document in database
			doc, found := database.documents.Find(documentPath[i])
			if !found {
				return nil, http.StatusNotFound, fmt.Errorf("document %v not found", documentPath[i])
			}
			currentDoc = doc
		} else if i%2 == 1 {
			// Odd indices: look for collection in current document
			collection, found := currentDoc.collections.Find(documentPath[i])
			if !found {
				return nil, http.StatusNotFound, fmt.Errorf("collection %v not found", documentPath[i])
			}
			currentCollection = collection
		} else {
			// Even indices (after 0): look for document in current collection
			doc, found := currentCollection.documents.Find(documentPath[i])
			if !found {
				return nil, http.StatusNotFound, fmt.Errorf("document %v not found", documentPath[i])
			}
			currentDoc = doc
		}
	}

	docResponse, err := newDocResponse(currentDoc, strings.Join(documentPath, "/"))
	if err != nil {
		slog.Error("GetDocument: error creating document response", "error", err)
		return nil, http.StatusInternalServerError, fmt.Errorf("GetDocument: error creating document response: %w", err)
	}

	encoded, err := json.Marshal(docResponse)
	if err != nil {
		slog.Error("GetDocument: error marshaling document response", "error", err)
		return nil, http.StatusInternalServerError, fmt.Errorf("GetDocument: error marshaling document response: %w", err)
	}

	return encoded, http.StatusOK, nil
}

// The `PutDocument` function in the provided code snippet is a method of the `Registry` struct. It is
// used to update or insert a document in a database based on the provided database name, document
// path, request body, and username.
func (r *Registry) PutDocument(dbName string, documentPath []string, body []byte, username string, mode string) (int, error) {

	database, dbFound := r.databases.Find(dbName)
	if !dbFound {
		return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", dbName)
	}

	var currentCollection Collection
	if len(documentPath) == 1 {
		currentCollection = database

	} else {
		var currentDoc Document
		for i := 0; i < len(documentPath)-1; i++ {
			if i == 0 {
				// First element: look for document in database
				doc, found := database.documents.Find(documentPath[i])
				if !found {
					return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", documentPath[i])
				}
				currentDoc = doc
			} else if i%2 == 1 {
				// Odd indices: look for collection in current document
				collection, found := currentDoc.collections.Find(documentPath[i])
				if !found {
					return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", documentPath[i])
				}
				currentCollection = collection
			} else {
				// Even indices (after 0): look for document in current collection
				doc, found := currentCollection.documents.Find(documentPath[i])
				if !found {
					return http.StatusNotFound, fmt.Errorf("containing collection/document does not exist: %v", documentPath[i])
				}
				currentDoc = doc
			}
		}
	}

	updated, err := currentCollection.documents.Upsert(
		documentPath[len(documentPath)-1], func(key string, currValue Document, exists bool) (newValue Document, err error) {
			if exists {
				// Document already exists and we are in nooverwrite mode -> error
				if mode == "nooverwrite" {
					slog.Error("Expected an error when creating a document that already exists", "dbName", dbName)
					return Document{}, fmt.Errorf("unable to create %s: already exists", key)
				} else {
					// Document already exists and we are in overwrite mode -> Update existing document
					updatedDoc := updateDocument(currValue, body, username)
					if err = r.sendUpdateEvent(updatedDoc, dbName, documentPath); err != nil {
						err = fmt.Errorf("sendUpdateEvent failed: %w", err)
						slog.Error(err.Error()) // we avoid failing the put because of errors in sendUpdateEvent
					}
					return updatedDoc, nil
				}
			} else {
				doc := newDocument(documentPath[len(documentPath)-1], body, username, r.collectionFactory)
				if err = r.sendUpdateEvent(doc, dbName, documentPath); err != nil {
					err = fmt.Errorf("sendUpdateEvent failed: %w", err)
					slog.Error(err.Error()) // we avoid failing the put because of errors in sendUpdateEvent
				}

				return doc, nil
			}
		},
	)

	if err != nil {
		slog.Error("PutDocument: Upsert failed", "dbName", dbName, "documentPath", documentPath, "error", err)
		return http.StatusPreconditionFailed, fmt.Errorf("failed to upsert document %v in database %v: %w", strings.Join(documentPath, "/"),
			dbName, err)
	} else if updated {
		return http.StatusOK, nil
	} else {
		return http.StatusCreated, nil
	}
}

// The `DeleteDocument` function in the provided code snippet is a method of the `Registry` struct. It
// is used to delete a specific document from a database based on the provided database name and
// document path.
func (r *Registry) DeleteDocument(dbName string, documentPath []string) (int, error) {
	database, dbFound := r.databases.Find(dbName)
	if !dbFound {
		return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", dbName)
	}

	var currentCollection Collection
	if len(documentPath) == 1 {
		currentCollection = database

	} else {
		var currentDoc Document
		for i := 0; i < len(documentPath)-1; i++ {
			if i == 0 {
				// First element: look for document in database
				doc, found := database.documents.Find(documentPath[i])
				if !found {
					return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", documentPath[i])
				}
				currentDoc = doc
			} else if i%2 == 1 {
				// Odd indices: look for collection in current document
				collection, found := currentDoc.collections.Find(documentPath[i])
				if !found {
					return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", documentPath[i])
				}
				currentCollection = collection
			} else {
				// Even indices (after 0): look for document in current collection
				doc, found := currentCollection.documents.Find(documentPath[i])
				if !found {
					return http.StatusNotFound, fmt.Errorf("containing collection/document not found: %v", documentPath[i])
				}
				currentDoc = doc
			}
		}
	}

	_, removed, err := currentCollection.documents.Remove(documentPath[len(documentPath)-1], func(key string, currValue Document) (err error) {
		r.sendDeleteEvent(dbName, documentPath)
		return
	})

	if err != nil || !removed {
		// err may be non-nil if key is not in DBIndex or the onRemove call failed
		slog.Error(fmt.Sprintf("DeleteDocument: deletion failed (likely because document %v not found)", documentPath[len(documentPath)-1]))
		return http.StatusNotFound, fmt.Errorf("not found")
	}

	return http.StatusNoContent, nil
}

// PatchDocument applies the provided patches to the document at the given path. The patches are applied sequentially.
// If the document is not found, a 404 is returned with a non-nil error.
// If the document is found but the request body was invalid, a 400 is returned with a non-nil error.
// If the patches were not successfully applied, patchFailed will be true, message will be non-empty, status will be 200 with a nil error.
// If the patches were successfully applied, patchFailed will be false, message will be non-empty, status will be 200 with a nil error.
func (r *Registry) PatchDocument(dbName string, documentPath []string, patches []byte, username string) (patchFailed bool, message string, status int, err error) {
	database, dbFound := r.databases.Find(dbName)
	if !dbFound {
		err = fmt.Errorf("containing collection/document does not exist: %v", dbName)
		slog.Error(err.Error())
		return false, "", http.StatusNotFound, err
	}

	var currentCollection Collection
	if len(documentPath) == 1 {
		currentCollection = database
	} else {
		var currentDoc Document
		for i := 0; i < len(documentPath)-1; i++ {
			if i == 0 {
				// First element: look for document in database
				doc, found := database.documents.Find(documentPath[i])
				if !found {
					err = fmt.Errorf("containing collection/document does not exist: %v", documentPath[i])
					slog.Error(err.Error())
					return false, "", http.StatusNotFound, err
				}
				currentDoc = doc
			} else if i%2 == 1 {
				// Odd indices: look for collection in current document
				collection, found := currentDoc.collections.Find(documentPath[i])
				if !found {
					err = fmt.Errorf("containing collection/document does not exist: %v", documentPath[i])
					slog.Error(err.Error())
					return false, "", http.StatusNotFound, err
				}
				currentCollection = collection
			} else {
				// Even indices (after 0): look for document in current collection
				doc, found := currentCollection.documents.Find(documentPath[i])
				if !found {
					err = fmt.Errorf("containing collection/document does not exist: %v", documentPath[i])
					slog.Error(err.Error())
					return false, "", http.StatusNotFound, err
				}
				currentDoc = doc
			}
		}
	}

	var notFound, badRequest bool
	_, err = currentCollection.documents.Upsert(
		documentPath[len(documentPath)-1], func(key string, currDoc Document, exists bool) (newValue Document, err error) {
			if exists {
				var newBody []byte
				newBody, patchFailed, badRequest, err = r.docPatcher.Apply(currDoc.body, patches)
				if err != nil {
					err = fmt.Errorf("patcher Apply failed: %w", err)
					slog.Error(err.Error())
					return Document{}, err
				}

				if err := r.docSchemaValidator.ValidateData(newBody); err != nil {
					patchFailed = true

					err = fmt.Errorf("patch result failed valiation: %w", err)
					slog.Error(err.Error())
					return Document{}, err
				}

				updatedDoc := updateDocument(currDoc, newBody, username)
				if err = r.sendUpdateEvent(updatedDoc, dbName, documentPath); err != nil {
					err = fmt.Errorf("sendUpdateEvent failed: %w", err)
					slog.Error(err.Error()) // we avoid failing the patch because of errors in sendUpdateEvent
				}
				return updatedDoc, nil
			}

			notFound = true
			return Document{}, fmt.Errorf("document to patch does not exist")
		},
	)

	if err != nil {
		if notFound {
			err = fmt.Errorf("patch failed on upsert: %w", err)
			slog.Error(err.Error())
			return false, "", http.StatusNotFound, err
		} else if patchFailed {
			slog.Error("PatchDocument: Upsert failed", "dbName", dbName, "documentPath", documentPath, "error", err)
			return true, err.Error(), http.StatusOK, nil
		} else { // badRequest
			slog.Error("PatchDocument: Upsert failed", "dbName", dbName, "documentPath", documentPath, "badRequest", badRequest, "error", err)
			return false, "", http.StatusBadRequest, fmt.Errorf("failed to update document %v in database %v: %w", strings.Join(documentPath, "/"),
				dbName, err)
		}
	}

	return false, "patch applied", http.StatusOK, nil
}
