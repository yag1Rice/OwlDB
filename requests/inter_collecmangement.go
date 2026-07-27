package requests

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

// collectionManager defines an interface for managing collections in a datastore.
type collectionManager interface {
	PutCollection(dbName string, collectionPath []string) (int, error)    // PutCollection creates a new collection at the specified path within a database and returns an HTTP status code and error if any.
	DeleteCollection(dbName string, collectionPath []string) (int, error) // DeleteCollection deletes a collection at the specified path within a database and returns an HTTP status code and error if any.
}

// Handles Putting a new collection at the specified path within a document
func (rh *RequestHandler) handlePutCollection(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for collection creation
	if _, ok := checkAuth(rh.auth, w, r); !ok {
		return
	}

	dbName := r.PathValue("database") // Note: dbName is not a validated string
	collectionPath := r.PathValue("path")

	// Validate collection path format
	if !isValidCollectionPath(collectionPath) {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to create collection: bad resource path"), fmt.Sprintf("handlePutCollection: invalid collection path %s", collectionPath))
		return
	}

	// Create the collection
	code, err := rh.datastore.PutCollection(dbName, parsePath(collectionPath))
	if err != nil {
		switch code {
		case http.StatusBadRequest:
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutCollection: collection already exists at path %s", collectionPath))
			return
		case http.StatusNotFound:
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutCollection: document not found at path %s", collectionPath))
			return
		default:
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutCollection: failed to create collection at path %s", collectionPath))
			return
		}
	}

	// Successfully created the collection and return the URI
	encoded, err := json.Marshal(uri{Uri: r.URL.Path})
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("handlePutCollection: error marshaling Uri %s", collectionPath))
		return
	}

	w.WriteHeader(code)
	if _, err := w.Write(encoded); err != nil {
		writeServerErrorResponse(w, "handlePutCollection: error writing response")
	}
}

// Handles Deleting a collection at the specified path within a document
func (rh *RequestHandler) handleDeleteCollection(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for collection deletion
	if _, ok := checkAuth(rh.auth, w, r); !ok {
		return
	}

	dbName := r.PathValue("database") // Note: dbName is not a validated string
	collectionPath := r.PathValue("path")

	// Validate collection path format
	if !isValidCollectionPath(collectionPath) {
		writeErrorResponse(w, http.StatusNotFound, fmt.Errorf("unable to delete collection: bad resource path"), fmt.Sprintf("handleDeleteCollection: invalid collection path %s", collectionPath))
		return
	}

	// Delete the collection at the specified path
	code, err := rh.datastore.DeleteCollection(dbName, parsePath(collectionPath))
	if err != nil {
		if code == http.StatusNotFound {
			writeErrorResponse(w, code, err, fmt.Sprintf("handleDeleteCollection: collection not found at path %s", collectionPath))
			return
		} else {
			writeErrorResponse(w, code, err, fmt.Sprintf("handleDeleteCollection: failed to delete collection at path %s", collectionPath))
			return
		}
	}

	w.WriteHeader(code)
}

// Handles Posting a new document with a random name to the specified collection path
func (rh *RequestHandler) handlePostCollection(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for document creation and get username
	username, ok := checkAuth(rh.auth, w, r)
	if !ok {
		return
	}

	// Ensure content type is application/json for document creation
	if r.Header.Get("Content-Type") != "application/json" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("content type must be application/json"), "handlePostCollection: invalid content type for document creation")
		return
	}

	dbName := r.PathValue("database")
	collectionPath := r.PathValue("path")

	// Validate collection path format
	if !isValidCollectionPath(collectionPath) {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to create collection: bad resource path"), "handlePostCollection: invalid collection path")
		return
	}

	// Generate a random document name
	randomDocumentName, err := generateName()
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("handlePostDatabase: error generating random document name: %v\n", err))
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to read request body"), "handlePostCollection: error reading request body")
		return
	}

	defer func() {
		if err := r.Body.Close(); err != nil {
			slog.Error("Error closing request body", "Error", err)
		}
	}()

	// Validate JSON body against schema
	if err := rh.validator.ValidateData(body); err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("request body failed schema validation: %v", err), fmt.Sprintf("handlePostCollection: request body failed schema validation: %v\n", err))
		return
	}

	documentPath := append(parsePath(collectionPath), randomDocumentName)

	// Create the document at the given collection path with the random name
	code, err := rh.datastore.PutDocument(dbName, documentPath, body, username, "")
	if err != nil {
		if code == http.StatusNotFound {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePostCollection: document not found at path %s/%s", collectionPath, randomDocumentName))
			return
		} else {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePostCollection: failed to put document at path %s/%s", collectionPath, randomDocumentName))
			return
		}
	}

	// Successfully created the document and return the URI
	encoded, err := json.Marshal(uri{Uri: r.URL.Path + randomDocumentName})
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("handlePostCollection: error marshaling Uri: %v", err))
		return
	}

	w.WriteHeader(code)
	if _, err := w.Write(encoded); err != nil {
		writeServerErrorResponse(w, fmt.Sprintf("handlePutCollection: error writing response: %v", err))
	}

}
