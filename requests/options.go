package requests

import "net/http"

// setGoodDefaultOptions sets headers for OPTIONS requests with specified allowed methods
func setGoodDefaultOptions(w http.ResponseWriter, allowedMethods string) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Allow", allowedMethods)
	w.Header().Set("Access-Control-Allow-Methods", allowedMethods)
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	w.WriteHeader(http.StatusOK)
}

// setBadDefaultOptions sets headers for OPTIONS requests with all methods allowed
func setBadDefaultOptions(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Allow", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	w.WriteHeader(http.StatusOK)
}

// Handlers for OPTIONS requests for auth
func handleOptionsAuth(w http.ResponseWriter, r *http.Request) {
	setGoodDefaultOptions(w, "POST, DELETE, OPTIONS")
}

// Handles OPTIONS requests for /v1/{database}
func handleOptionsDatabase(w http.ResponseWriter, r *http.Request) {
	setGoodDefaultOptions(w, "GET, POST, PUT, DELETE, OPTIONS")
}

// Handles OPTIONS requests for /v1/{database}/{collectionPath...}
func handleOptionsCollectionPath(w http.ResponseWriter, r *http.Request) {
	setGoodDefaultOptions(w, "GET, POST, PUT, DELETE, OPTIONS")
}

// Handles OPTIONS requests for /v1/{database}/{documentPath...}
func handleOptionsDocumentPath(w http.ResponseWriter, r *http.Request) {
	setGoodDefaultOptions(w, "GET, PATCH, PUT, DELETE, OPTIONS")
}

// Handles OPTIONS requests for /v1/
func (rh *RequestHandler) allOptionsHandler(w http.ResponseWriter, r *http.Request) {
	setBadDefaultOptions(w)
}

// Handles OPTIONS requests for unknown paths
func (rh *RequestHandler) basicOptionsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	w.Header().Set("Access-Control-Allow-Methods", "")
	w.Header().Set("Allow", "")
	w.WriteHeader(http.StatusOK)
}
