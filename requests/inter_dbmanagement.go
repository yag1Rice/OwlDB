package requests

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

// databaseManager defines an interface for managing databases in a datastore.
type databaseManager interface {
	PutDatabase(name string) (int, error)    // PutDatabase creates a new database with the specified name and returns an HTTP status code and error if any.
	DeleteDatabase(name string) (int, error) // DeleteDatabase deletes the database with the specified name and returns an HTTP status code and error if any.
}

func (rh *RequestHandler) handlePutDatabase(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for database creation
	if _, ok := checkAuth(rh.auth, w, r); !ok {
		return
	}

	dbName := r.PathValue("database") // Note: dbName is not a validated string

	code, err := rh.datastore.PutDatabase(dbName)
	if err != nil {
		if code == http.StatusBadRequest {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutDatabase: database already exists at path %s", dbName))
			return
		} else {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutDatabase: failed to create database at path %s", dbName))
			return
		}
	}

	encoded, err := json.Marshal(uri{Uri: r.URL.Path})
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("handlePutDatabase: error marshaling Uri %s", dbName))
		return
	}

	w.WriteHeader(code)
	if _, err := w.Write(encoded); err != nil {
		writeServerErrorResponse(w, "handlePutDatabase: error writing response")
	}
}

func (rh *RequestHandler) handleDeleteDatabase(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for database deletion
	if _, ok := checkAuth(rh.auth, w, r); !ok {
		return
	}

	dbName := r.PathValue("database")

	code, err := rh.datastore.DeleteDatabase(dbName)
	if err != nil {
		if code == http.StatusNotFound {
			writeErrorResponse(w, code, err, fmt.Sprintf("handleDeleteDatabase: invalid request to delete database %s", dbName))
			return
		} else {
			writeErrorResponse(w, code, err, fmt.Sprintf("handleDeleteDatabase: failed to delete database %s", dbName))
			return
		}
	}

	w.WriteHeader(code)
}

// Handles Posting a new document with a random name to the specified database
func (rh *RequestHandler) handlePostDatabase(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for document creation and get username
	username, ok := checkAuth(rh.auth, w, r)
	if !ok {
		return
	}

	// Ensure content type is application/json for document creation
	if r.Header.Get("Content-Type") != "application/json" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("content type must be application/json"), "handlePostDatabase: invalid content type for document creation")
		return
	}

	dbName := r.PathValue("database")

	// Generate a random document name
	randomDocumentName, err := generateName()
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), "handlePostDatabase: error generating random document name")
		return
	}

	documentPath := []string{randomDocumentName}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to read request body"), "handlePostDatabase: error reading request body")
		return
	}

	defer func() {
		if err := r.Body.Close(); err != nil {
			slog.Error("Error closing request body", "Error", err)
		}
	}()

	// Validate JSON body against schema
	if err := rh.validator.ValidateData(body); err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("request body failed schema validation"), fmt.Sprintf("handlePostDatabase: request body failed schema validation %s", documentPath[0]))
		return
	}

	// Create the document at the given database with the random name
	code, err := rh.datastore.PutDocument(dbName, documentPath, body, username, "")
	if err != nil {
		if code == http.StatusNotFound {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePostDatabase: document not found at path %s/%s", dbName, documentPath[0]))
			return
		} else {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePostDatabase: failed to put document at path %s/%s", dbName, documentPath[0]))
			return
		}
	}

	// Successfully created the document and return the URI
	encoded, err := json.Marshal(uri{Uri: r.URL.Path + documentPath[0]})
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("handlePostDatabase: error marshaling Uri %s/%s", dbName, documentPath[0]))
		return
	}

	w.WriteHeader(code)
	if _, err := w.Write(encoded); err != nil {
		writeServerErrorResponse(w, fmt.Sprintf("handlePostDatabase: error writing response: %v", err))
	}
}
