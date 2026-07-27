// Package patcher applies limited document PATCH operations for OwlDB. It
// supports three ops: "ArrayAdd", "ArrayRemove", and "ObjectAdd". Paths are
// JSON Pointers with RFC6901 decoding (~1 -> "/", ~0 -> "~"). Array indices in
// paths are 1-based. For array ops, the path should locate the target array
// (an empty path "" targets the root array). For ObjectAdd, the path refers to
// the object and final property to set if absent. Apply evaluates operations in
// order; callers should commit the result only when patchFailed and applyFailed
// are both false to preserve atomic behavior.
package patcher

import (
	"encoding/json"
	"fmt"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/jsondata"
	"log/slog"
)

// operationType defines the allowed patch operations.
type operationType string

// operationType constants
const (
	opArrayAdd    operationType = "ArrayAdd"    // ArrayAdd operation
	opArrayRemove operationType = "ArrayRemove" // ArrayRemove operation
	opObjectAdd   operationType = "ObjectAdd"   // ObjectAdd operation
)

// patch represents a single operation in a patch request.
// Op must be one of "ArrayAdd", "ArrayRemove" or "ObjectAdd".
// Path should be a string jsonpointer and Value should be the JSON value to be added or removed.
type patch struct {
	Op    operationType   `json:"op"`    // The operation to perform
	Path  string          `json:"path"`  // The path to the element to be modified
	Value json.RawMessage `json:"value"` // The value to be added or removed
}

// Patcher is a struct that provides a method for applying JSON patches
type Patcher struct{}

// NewPatcher creates and returns a new instance of a Patcher.
func NewPatcher() Patcher {
	return Patcher{}
}

// Apply applies a series of JSON patch operations to a JSON document. It returns the updated
// document and boolean flags: patchFailed indicates a semantic failure (e.g., bad path/type);
// applyFailed indicates an input/processing failure (e.g., malformed JSON).
// Callers should only persist the returned document when both flags are false.
func (p Patcher) Apply(docBytes []byte, patchesBytes []byte) (marshaledDoc []byte, patchFailed bool, applyFailed bool, err error) {
	var docData jsondata.JSONValue
	err = json.Unmarshal(docBytes, &docData)
	if err != nil {
		err = fmt.Errorf("failed to unmarshal document: %w", err)
		slog.Error(err.Error())
		return nil, false, true, err
	}

	var patches []patch
	if err := json.Unmarshal(patchesBytes, &patches); err != nil {
		err = fmt.Errorf("failed to unmarshal patches: %w", err)
		slog.Error(err.Error())
		return nil, false, true, err
	}

	for i, patch := range patches {
		var patchVal jsondata.JSONValue
		if err = json.Unmarshal(patch.Value, &patchVal); err != nil {
			err = fmt.Errorf("operation %d failed: invalid value format: %w", i, err)
			slog.Error(err.Error())
			return nil, false, true, err
		}

		visitor, err := newPatchVisitor(patch, patchVal)
		if err != nil {
			err = fmt.Errorf("operation %d failed: %v", i, err)
			slog.Error(err.Error())
			return nil, false, true, err
		}

		newDoc, err := jsondata.Accept(docData, visitor)
		if err != nil {
			err = fmt.Errorf("operation %d (%s) failed: %v", i, patch.Op, err)
			slog.Error(err.Error())
			return nil, true, false, err
		}
		docData = newDoc
	}

	marshaledDoc, err = docData.MarshalJSON()
	if err != nil {
		err = fmt.Errorf("failed to marshal document: %w", err)
		slog.Error(err.Error())
		return nil, false, true, err
	}

	return marshaledDoc, false, false, nil
}
