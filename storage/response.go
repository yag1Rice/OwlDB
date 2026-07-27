package storage

import (
	"encoding/json"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/jsondata"
	"log/slog"
)

// docResponse represents the JSON response structure for a document, including its path, content,
// and metadata.
type docResponse struct {
	Path string             `json:"path"` // full path to the document
	Doc  jsondata.JSONValue `json:"doc"`  // parsed JSON content of the document
	Meta metadata           `json:"meta"` // metadata of the document
}

// Construct a docResponse object given a document.
// We assume that docResponse will be serialized immediately after construction.
func newDocResponse(doc Document, full_path string) (docResponse, error) {
	var jsonData jsondata.JSONValue
	if err := json.Unmarshal(doc.body, &jsonData); err != nil {
		slog.Error("Error parsing JSON Data file", "error", err)
		return docResponse{}, err
	}

	return docResponse{
		Path: "/" + full_path,
		Doc:  jsonData,
		Meta: doc.meta, // do not need to create copy if we serialize docResponse immediately after, while holding lock
	}, nil
}
