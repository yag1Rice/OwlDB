package requests

import (
	"net/http"
	"net/url"
	"strings"
)

// parsePath splits a URL path into elements after trimming a trailing slash
func parsePath(path string) []string {
	// Remove trailing slashes to avoid empty elements
	path = strings.TrimSuffix(path, "/")
	elements := strings.Split(path, "/")
	return elements
}

// decodeRequestPath decodes percent-encoded path components into r.URL.Path
func decodeRequestPath(r *http.Request) {
	escapedPath := r.URL.RawPath
	if escapedPath == "" {
		escapedPath = r.URL.EscapedPath()
	}
	if decodedPath, err := url.PathUnescape(escapedPath); err == nil && decodedPath != "" {
		r.URL.Path = decodedPath
		r.URL.RawPath = ""
	}
}

// isValidCollectionPath reports whether the relative path has an even number of elements
func isValidCollectionPath(relativePath string) bool {
	return len(parsePath(relativePath))%2 == 0
}

// isValidDocumentPath reports whether the relative path has an odd number of elements
func isValidDocumentPath(relativePath string) bool {
	return len(parsePath(relativePath))%2 == 1
}

// doubleSlashCheck checks for double slashes in the path and returns true if it handled the error response
func doubleSlashCheck(r *http.Request) bool {
	return strings.Contains(r.URL.Path, "//")
}
