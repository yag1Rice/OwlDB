package requests

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"
)

// collectionQuerier defines an interface for querying collections from a datastore.
type collectionQuerier interface {
	GetDatabase(dbName string, intervalParams []string) ([]byte, int, error)                            // GetDatabase retrieves a database by name and returns its JSON representation, HTTP status code, and error if any.
	GetCollection(dbName string, collectionPath []string, intervalParams []string) ([]byte, int, error) // GetCollection retrieves a collection by its path within a database and returns its JSON representation, HTTP status code, and error if any.
}

// handleGetDatabase returns the current database contents or, when
// mode=subscribe, upgrades the connection to SSE and streams updates.
func (rh *RequestHandler) handleGetDatabase(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for database reads
	if _, ok := checkAuth(rh.auth, w, r); !ok {
		return
	}

	dbName := r.PathValue("database")

	// Identify interval query parameter and parse it to pass to datastore
	interval := r.URL.Query().Get("interval")
	intervalParams, err := parseIntervalParam(interval)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, err, "handleGetDatabase: bad query parameter in request")
		return
	}

	// Check for mode query parameter and if it's not valid return an error
	mode := r.URL.Query().Get("mode")
	if mode != subscribeMode && mode != noSubscribeMode && mode != "" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("invalid mode query parameter %v", mode), fmt.Sprintf("handleGetDatabase: invalid mode query parameter %v", mode))
		return
	}

	encodedResponse, code, err := rh.datastore.GetDatabase(dbName, intervalParams)
	if err != nil {
		switch code {
		case http.StatusInternalServerError:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetDatabase: error marshaling database %s", dbName))
			return
		case http.StatusNotFound:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetDatabase: database not found %s", dbName))
			return
		default:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetDatabase: failed to get database %s", dbName))
			return
		}
	}
	// If mode is subscribe, upgrade the connection to SSE and stream updates
	// Otherwise, return the database as JSON
	if mode == subscribeMode {
		rh.handleSubscription(w, r, encodedResponse, dbName, []string{}, intervalParams)
	} else {
		w.WriteHeader(code)
		if _, err := w.Write(encodedResponse); err != nil {
			writeServerErrorResponse(w, "handleGetDatabase: error writing response")
		}
	}
}

// handleGetCollection returns the collection at the given path or, when
// mode=subscribe, establishes an SSE stream for updates within that collection.
func (rh *RequestHandler) handleGetCollection(w http.ResponseWriter, r *http.Request) {
	setBasicResponseHeaders(w)

	// Enforce auth for collection reads
	if _, ok := checkAuth(rh.auth, w, r); !ok {
		return
	}

	dbName := r.PathValue("database")
	collectionPath := r.PathValue("path")

	// Validate collection path format
	if !isValidCollectionPath(collectionPath) {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("unable to get collection: bad resource path"), "handleGetCollection: invalid collection path format")
		return
	}

	// Identify interval query parameter and parse it to pass to datastore
	interval := r.URL.Query().Get("interval")
	intervalParams, err := parseIntervalParam(interval)
	if err != nil {
		writeErrorResponse(w, http.StatusBadRequest, err, "handleGetCollection: bad query parameter in request")
		return
	}

	// Check for mode query parameter and if it's not valid return an error
	mode := r.URL.Query().Get("mode")
	if mode != subscribeMode && mode != noSubscribeMode && mode != "" {
		writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("invalid mode query parameter %v", mode), fmt.Sprintf("handleGetCollection: invalid mode query parameter %v", mode))
		return
	}

	// Get the collection at the specified path
	pathElements := parsePath(collectionPath)
	encodedResponse, code, err := rh.datastore.GetCollection(dbName, pathElements, intervalParams)
	if err != nil {
		switch code {
		case http.StatusInternalServerError:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetCollection: error marshaling collection at path %s", collectionPath))
			return
		case http.StatusNotFound:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetCollection: collection not found at path %s", collectionPath))
			return
		default:
			writeErrorResponse(w, code, err, fmt.Sprintf("handleGetCollection: failed to get collection at path %s", collectionPath))
			return
		}
	}

	if mode == subscribeMode {
		rh.handleSubscription(w, r, encodedResponse, dbName, pathElements, intervalParams)
	} else {
		w.WriteHeader(code)
		if _, err := w.Write(encodedResponse); err != nil {
			writeServerErrorResponse(w, fmt.Sprintf("handleGetCollection: error writing response: %v", err))
		}
	}
}

// parseIntervalParam parses the interval query parameter into its two
// components, defaulting to the full range when omitted or empty.
func parseIntervalParam(intervalString string) (params []string, err error) {
	if intervalString == "" || intervalString == "[,]" || intervalString == "(,)" || intervalString == "[,)" || intervalString == "(,]" {
		return []string{"", string(unicode.MaxRune)}, nil // Default interval if none provided
	} else {
		if strings.HasPrefix(intervalString, "[") {
			intervalString, _ = strings.CutPrefix(intervalString, "[")
		} else if strings.HasPrefix(intervalString, "(") {
			intervalString, _ = strings.CutPrefix(intervalString, "(")
		} else {
			return nil, fmt.Errorf("invalid interval format, missing prefix [ or (") // Return an error if the prefix is missing
		}
		if strings.HasSuffix(intervalString, "]") {
			intervalString, _ = strings.CutSuffix(intervalString, "]")
		} else if strings.HasSuffix(intervalString, ")") {
			intervalString, _ = strings.CutSuffix(intervalString, ")")
		} else {
			return nil, fmt.Errorf("invalid interval format, missing suffix ] or )") // Return an error if the suffix is missing
		}

		interval := strings.Split(intervalString, ",")
		if len(interval) != 2 {
			return nil, fmt.Errorf("invalid interval range, expected two values") // Return an error if there are not exactly two values
		}

		if interval[1] == "" {
			interval[1] = string(unicode.MaxRune) // Set to max rune if no upper bound provided
		}

		return interval, nil // Return the two interval parameters and no error on success
	}

}
