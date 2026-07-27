// Package requests wires OwlDB's HTTP API endpoints, middleware, and routing.
// It configures authentication routes (/auth), database/collection/document
// handlers under /v1/{database}/{path...}, centralized OPTIONS handling, and a
// path middleware that decodes URL escapes, sets CORS headers, and rejects
// invalid paths. GET requests with mode=subscribe upgrade to Server-Sent Events
// (SSE) streams for live updates to databases, collections, and documents.
// New returns an http.Handler ready to serve OwlDB.
package requests

import (
	"fmt"
	"net/http"
)

// New returns an http.Handler with all OwlDB routes, OPTIONS handlers, and
// middleware configured using the provided RequestHandler.
func New(rh RequestHandler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth", rh.handleLogin)
	mux.HandleFunc("DELETE /auth", rh.handleLogout) // validates token inside handler
	mux.HandleFunc("OPTIONS /auth", handleOptionsAuth)

	mux.HandleFunc("OPTIONS /", rh.basicOptionsHandler) // catch-all for OPTIONS on unknown paths
	mux.HandleFunc("GET /", rh.notFoundHandler)         // catch-all for GET on unknown paths
	mux.HandleFunc("POST /", rh.notFoundHandler)        // catch-all for POST on unknown paths
	mux.HandleFunc("PUT /", rh.notFoundHandler)         // catch-all for PUT on unknown paths
	mux.HandleFunc("PATCH /", rh.notFoundHandler)       // catch-all for PATCH on unknown paths
	mux.HandleFunc("DELETE /", rh.notFoundHandler)      // catch-all for DELETE on unknown paths

	mux.HandleFunc("GET /v1/", rh.badGatewayHandler)     // catch-all for GET on /v1/
	mux.HandleFunc("POST /v1/", rh.badGatewayHandler)    // catch-all for POST on /v1/
	mux.HandleFunc("PUT /v1/", rh.badGatewayHandler)     // catch-all for PUT on /v1/
	mux.HandleFunc("PATCH /v1/", rh.badGatewayHandler)   // catch-all for PATCH on /v1/
	mux.HandleFunc("DELETE /v1/", rh.badGatewayHandler)  // catch-all for DELETE on /v1/
	mux.HandleFunc("OPTIONS /v1/", rh.allOptionsHandler) // catch-all for OPTIONS on /v1/

	mux.HandleFunc("PUT /v1/{database}", rh.handlePutDatabase)
	mux.HandleFunc("DELETE /v1/{database}", rh.handleDeleteDatabase)
	mux.HandleFunc("OPTIONS /v1/{database}", handleOptionsDatabase) // preflight only

	mux.HandleFunc("GET /v1/{database}/{path...}",
		databaseOrCollectionOrDocumentDispatcher(
			rh.handleGetDatabase,
			rh.handleGetCollection,
			rh.handleGetDocument),
	)

	mux.HandleFunc("POST /v1/{database}/{path...}",
		databaseOrCollectionDispatcher(
			rh.handlePostDatabase,
			rh.handlePostCollection),
	)

	mux.HandleFunc("PUT /v1/{database}/{path...}",
		collectionOrDocumentDispatcher(
			rh.handlePutCollection,
			rh.handlePutDocument),
	)

	mux.HandleFunc("PATCH /v1/{database}/{path...}", rh.handlePatchDocument)

	mux.HandleFunc("DELETE /v1/{database}/{path...}",
		collectionOrDocumentDispatcher(
			rh.handleDeleteCollection,
			rh.handleDeleteDocument),
	)

	mux.HandleFunc("OPTIONS /v1/{database}/{path...}",
		databaseOrCollectionOrDocumentDispatcher(
			handleOptionsDatabase,
			handleOptionsCollectionPath,
			handleOptionsDocumentPath,
		),
	)

	return pathMiddleware(mux)
}

// Handling HTTP requests that should never reach the datastore as they do not have a valid path
func (rh *RequestHandler) badGatewayHandler(w http.ResponseWriter, r *http.Request) {
	// Enforce auth for bad gateway responses
	_, ok := checkAuth(rh.auth, w, r)
	if !ok {
		return
	}
	writeErrorResponse(w, http.StatusBadGateway, fmt.Errorf("Bad Gateway"), "badGatewayHandler: invalid path reached bad gateway handler")
}

// NotFoundHandler handles all requests that do not start with /v1/
func (rh *RequestHandler) notFoundHandler(w http.ResponseWriter, r *http.Request) {
	writeErrorResponse(w, http.StatusNotFound, fmt.Errorf("Not Found"), "notFoundHandler: path does not start with /v1/")
}

// pathMiddleware decodes the URL path (to catch %2F as '/'), sets CORS headers,
// short-circuits OPTIONS preflight, validates double slashes, then forwards to next.
func pathMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Universal headers
		setBasicResponseHeaders(w)

		// Decode % escapes (e.g., %2F -> '/'); keep EscapedPath for reliable '//' check
		decodeRequestPath(r)
		badPath := doubleSlashCheck(r)
		isPreflight := r.Method == http.MethodOptions

		switch {
		case isPreflight && badPath: // Preflight on non-canonical path
			setBadDefaultOptions(w)
			return
		case !isPreflight && badPath: // Non-OPTIONS with bad path, reject
			writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("bad path: // not allowed"), "pathMiddleware: bad path with // detected")
			return
		default: // Everything else
			next.ServeHTTP(w, r)
		}
	})
}

// setBasicResponseHeaders sets basic headers for all responses
func setBasicResponseHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json")
}
