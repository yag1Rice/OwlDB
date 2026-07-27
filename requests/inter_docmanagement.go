package requests

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"unicode"
)

// documentManager defines an interface for managing documents in a datastore.
type documentManager interface {
	GetDocument(dbName string, documentPath []string) ([]byte, int, error)                                                                         // GetDocument retrieves a document by its path within a database and returns its JSON representation, HTTP status code, and error if any.
	PutDocument(dbName string, documentPath []string, body []byte, username string, mode string) (int, error)                                      // PutDocument creates or replaces a document at the specified path within a database and returns an HTTP status code and error if any.
	DeleteDocument(dbName string, documentPath []string) (int, error)                                                                              // DeleteDocument deletes a document at the specified path within a database and returns an HTTP status code and error if any.
	PatchDocument(dbName string, documentPath []string, patches []byte, username string) (patchFailed bool, message string, status int, err error) // PatchDocument patches a document at the specified path within a database and returns an HTTP status code and error if any.
}

// handleGetDocument retrieves the document at the given path or, when
// mode=subscribe, establishes an SSE stream for updates to that document.
func (rh *RequestHandler) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth
	if _, ok := checkAuth(rh.auth, w, r); !ok {
		return
	}

	dbName := r.PathValue("database")
	documentPath := r.PathValue("path")

	// Validate document path format
	if !isValidDocumentPath(documentPath) {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to get document: bad resource path"), fmt.Sprintf("handleGetDocument: invalid document path %s", documentPath))
		return
	}

	// Check for mode query parameter and if it's not valid return an error
	mode := r.URL.Query().Get("mode")
	if mode != subscribeMode && mode != noSubscribeMode && mode != "" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("invalid mode query parameter %v", mode), fmt.Sprintf("handleGetDocument: invalid mode query parameter %v", mode))
		return
	}

	pathElements := parsePath(documentPath)
	encodedResponse, code, err := rh.datastore.GetDocument(dbName, pathElements)
	if err != nil {
		switch code {
		case http.StatusInternalServerError:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetDocument: error marshaling document %s", documentPath))
			return
		case http.StatusNotFound:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetDocument: document not found %s", documentPath))
			return
		default:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetDocument: failed to get document %s", documentPath))
			return
		}
	}
	// If mode is subscribe, upgrade the connection to SSE and stream updates
	// Otherwise, return the document as JSON
	if mode == subscribeMode {
		rh.handleSubscription(w, r, encodedResponse, dbName, pathElements, []string{"", string(unicode.MaxRune)})
	} else {
		w.WriteHeader(code)
		if _, err := w.Write(encodedResponse); err != nil {
			writeServerErrorResponse(w, "handleGetDocument: error writing response")
		}
	}
}

// handlePutDocument handles creating or replacing a document at the specified path in the specified database
func (rh *RequestHandler) handlePutDocument(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	username, ok := checkAuth(rh.auth, w, r)
	if !ok {
		return
	}

	if r.Header.Get("Content-Type") != "application/json" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("content type must be application/json"), "handlePutDocument: invalid content type for document creation")
		return
	}

	dbName := r.PathValue("database")
	documentPath := r.PathValue("path")

	// Validate document path format
	if !isValidDocumentPath(documentPath) {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to create/replace document: bad resource path"), fmt.Sprintf("handlePutDocument: invalid document path %s", documentPath))
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to read request body"), "handlePutDocument: error reading request body")
		return
	}
	defer func() {
		if err := r.Body.Close(); err != nil {
			slog.Error("Error closing response body", "Error", err)
		}
	}()

	// Validate JSON body against schema
	if err := rh.validator.ValidateData(body); err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("request body failed schema validation: %v", err), fmt.Sprintf("handlePutDocument: request body failed schema validation %s", documentPath))
		return
	}

	// Check for mode query parameter and if it's not valid return an error
	mode := r.URL.Query().Get("mode")
	if mode != "nooverwrite" && mode != "" && mode != "overwrite" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("invalid mode query parameter %v", mode), fmt.Sprintf("handlePutDocument: invalid mode query parameter %s", documentPath))
		return
	}

	code, err := rh.datastore.PutDocument(dbName, parsePath(documentPath), body, username, mode)
	if err != nil {
		switch code {
		case http.StatusPreconditionFailed:
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutDocument: invalid request to put document %s", documentPath))
			return
		case http.StatusNotFound:
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutDocument: document not found %s", documentPath))
			return
		default:
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePutDocument: failed to put document %s", documentPath))
			return
		}
	}

	encoded, err := json.Marshal(uri{Uri: r.URL.Path})
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), fmt.Sprintf("handlePutDocument: error marshaling Uri %s", documentPath))
		return
	}

	w.WriteHeader(code)
	if _, err := w.Write(encoded); err != nil {
		writeServerErrorResponse(w, fmt.Sprintf("handlePutCollection: error writing response: %v", err))
	}
}

// Handles Deleting a document at the specified path in the specified database
func (rh *RequestHandler) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for document deletion
	_, ok := checkAuth(rh.auth, w, r)
	if !ok {
		return
	}

	dbName := r.PathValue("database")
	documentPath := r.PathValue("path")

	// Validate document path format
	if !isValidDocumentPath(documentPath) {
		writeErrorResponse(w, http.StatusNotFound, fmt.Errorf("unable to delete document: bad resource path"), fmt.Sprintf("handleDeleteDocument: invalid document path %s", documentPath)) // Weird edge case but consistent with other handlers
		return
	}

	// Delete the document at the specified path
	code, err := rh.datastore.DeleteDocument(dbName, parsePath(documentPath))
	if err != nil {
		if code == http.StatusNotFound {
			writeErrorResponse(w, code, err, fmt.Sprintf("handleDeleteDocument: document not found %s", documentPath))
			return
		} else {
			writeErrorResponse(w, code, err, fmt.Sprintf("handleDeleteDocument: failed to delete document %s", documentPath))
			return
		}
	}

	w.WriteHeader(code)
}

// handlePatchDocument handles patching a document at the specified path in the specified database
func (rh *RequestHandler) handlePatchDocument(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	username, ok := checkAuth(rh.auth, w, r)
	if !ok {
		return
	}

	if r.Header.Get("Content-Type") != "application/json" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("content type must be application/json"), "handlePatchDocument: invalid content type")
		return
	}

	dbName := r.PathValue("database")
	documentPath := r.PathValue("path")

	// Validate document path format
	if !isValidDocumentPath(documentPath) {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to create/replace document: bad resource path"), fmt.Sprintf("handlePatchDocument: invalid document path %s", documentPath))
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to read request body"), "handlePatchDocument: error reading request body")
		return
	}
	defer func() {
		if err := r.Body.Close(); err != nil {
			slog.Error("Error closing response body", "Error", err)
		}
	}()

	patchFailed, message, code, err := rh.datastore.PatchDocument(dbName, parsePath(documentPath), body, username)
	if err != nil {
		if code == http.StatusNotFound || code == http.StatusBadRequest {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePatchDocument: PatchDocument failed at path %s", documentPath))
			return
		} else {
			writeErrorResponse(w, code, err, fmt.Sprintf("handlePatchDocument: PatchDocument failed unexpectedly at path %s", documentPath))
			return
		}
	}

	encoded, err := json.Marshal(patchResult{Uri: r.URL.Path, PatchFailed: patchFailed, Message: message})
	if err != nil {
		writeErrorResponse(w, http.StatusInternalServerError, fmt.Errorf("internal server error"), "handlePatchDocument: error marshaling Uri")
		return
	}

	w.WriteHeader(code)
	if _, err := w.Write(encoded); err != nil {
		writeServerErrorResponse(w, "handlePatchDocument: error writing response")
	}
}
