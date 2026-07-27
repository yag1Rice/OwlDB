package requests

import (
	"net/http"
	"strings"
)

// collectionOrDocumentDispatcher returns a handler that routes to
// collectionHandler for paths ending with "/" and to documentHandler otherwise
func collectionOrDocumentDispatcher(collectionHandler, documentHandler http.HandlerFunc) http.HandlerFunc {
	return databaseOrCollectionOrDocumentDispatcher(
		http.NotFound, collectionHandler, documentHandler)
}

// databaseOrCollectionDispatcher returns a handler that routes to
// databaseHandler when the path is empty and to collectionHandler for trailing-slash paths
func databaseOrCollectionDispatcher(databaseHandler, collectionHandler http.HandlerFunc) http.HandlerFunc {
	return databaseOrCollectionOrDocumentDispatcher(databaseHandler, collectionHandler, http.NotFound)
}

// databaseOrCollectionOrDocumentDispatcher dispatches based on the request path:
// empty path -> databaseHandler; trailing slash -> collectionHandler; otherwise -> documentHandler
func databaseOrCollectionOrDocumentDispatcher(databaseHandler, collectionHandler, documentHandler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.PathValue("path")
		if len(path) == 0 {
			databaseHandler(w, r)
			return
		}

		if strings.HasSuffix(r.URL.Path, "/") {
			collectionHandler(w, r)
		} else {
			documentHandler(w, r)
		}
	}
}
