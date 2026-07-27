package patcher

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestApply(t *testing.T) {
	testCases := []struct {
		name            string
		doc             string
		patches         string
		wantDoc         string
		wantApplyFailed bool
		wantPatchFailed bool
		wantMessage     string
	}{
		{
			name:    "ObjectAdd to existing object",
			doc:     `{"a":{"b":1}}`,
			patches: `[{"op":"ObjectAdd", "path":"/a/c", "value":"hello"}]`,
			wantDoc: `{"a":{"b":1, "c":"hello"}}`,
		},
		{
			name:    "ObjectAdd to root",
			doc:     `{"a":1}`,
			patches: `[{"op":"ObjectAdd", "path":"/b", "value":{"c":true}}]`,
			wantDoc: `{"a":1, "b":{"c":true}}`,
		},
		{
			name:    "ObjectAdd to empty key",
			doc:     `{"a":1}`,
			patches: `[{"op":"ObjectAdd", "path":"/", "value":"v"}]`,
			wantDoc: `{"a":1, "":"v"}`,
		},
		{
			name:    "ObjectAdd to existing key",
			doc:     `{"a":{"b":1}}`,
			patches: `[{"op":"ObjectAdd", "path":"/a/b", "value":"hello"}]`,
			wantDoc: `{"a":{"b":1}}`,
		},
		{
			name:    "ObjectAdd with indexed path",
			doc:     `{"a":["x", {"b":1}]}`,
			patches: `[{"op":"ObjectAdd", "path":"/a/2/c", "value":"hello"}]`,
			wantDoc: `{"a":["x",{"b":1,"c":"hello"}]}`,
		},
		{
			name:    "ObjectAdd with array doc",
			doc:     `["x", {"b":1}]`,
			patches: `[{"op":"ObjectAdd", "path":"/2/c", "value":"hello"}]`,
			wantDoc: `["x",{"b":1,"c":"hello"}]`,
		},
		{
			name:            "ObjectAdd with invalid target",
			doc:             `{"a":["x", ["y"]]}`,
			patches:         `[{"op":"ObjectAdd", "path":"/a/2", "value":"hello"}]`,
			wantDoc:         `{"a":["x",{"b":1,"c":"hello"}]}`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ObjectAdd) failed: applySliceOperation failed: operation ObjectAdd cannot be applied to an array target",
		},
		{
			name:    "ArrayAdd to existing array",
			doc:     `{"tags":["a","b"]}`,
			patches: `[{"op":"ArrayAdd", "path":"/tags", "value":"c"}]`,
			wantDoc: `{"tags":["a","b","c"]}`,
		},
		{
			name:            "ArrayAdd to non-existing array",
			doc:             `{"a": ["b", {"c": {"k": "v"}}]}`,
			patches:         `[{"op":"ArrayAdd", "path":"/a/2/d", "value":{"k1": "v1"}}]`,
			wantMessage:     "operation 0 (ArrayAdd) failed: path not found: /a/2/d",
			wantPatchFailed: true,
		},
		{
			name:    "ArrayAdd using array index",
			doc:     `{"tags":["a", []]}`,
			patches: `[{"op":"ArrayAdd", "path":"/tags/2", "value":"c"}]`,
			wantDoc: `{"tags":["a",["c"]]}`,
		},
		{
			name:    "ArrayAdd for existing value",
			doc:     `{"tags":["a","b"]}`,
			patches: `[{"op":"ArrayAdd", "path":"/tags", "value":"a"}]`,
			wantDoc: `{"tags":["a","b"]}`,
		},
		{
			name:    "ArrayAdd for duplicate-containing array",
			doc:     `{"tags":[1, 1, 1, 2]}`,
			patches: `[{"op":"ArrayAdd", "path":"/tags", "value":1}]`,
			wantDoc: `{"tags":[1,1,1,2]}`,
		},
		{
			name:    "ArrayAdd to array with empty path",
			doc:     `[1, 2]`,
			patches: `[{"op":"ArrayAdd", "path":"", "value":3}]`,
			wantDoc: `[1, 2, 3]`,
		},
		{
			name:    "ArrayAdd to array",
			doc:     `[1, [2]]`,
			patches: `[{"op":"ArrayAdd", "path":"/2", "value":3}]`,
			wantDoc: `[1, [2, 3]]`,
		},
		{
			name:            "ArrayAdd to bad body",
			doc:             `3`,
			patches:         `[{"op":"ArrayAdd", "path":"/2", "value":3}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ArrayAdd) failed: operation cannot be applied to a terminal value",
		},
		{
			name:            "ArrayAdd using invalid array index",
			doc:             `{"tags":["a", []]}`,
			patches:         `[{"op":"ArrayAdd", "path":"/tags/2/c", "value":"c"}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ArrayAdd) failed: invalid array index 'c' in path",
		},
		{
			name:            "ArrayAdd using out-of-bounds (lower) array index",
			doc:             `{"tags":["a", []]}`,
			patches:         `[{"op":"ArrayAdd", "path":"/tags/0", "value":"c"}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ArrayAdd) failed: array index 0 out of bounds",
		},
		{
			name:            "ArrayAdd using out-of-bounds (upper) array index",
			doc:             `{"tags":["a", []]}`,
			patches:         `[{"op":"ArrayAdd", "path":"/tags/3", "value":"c"}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ArrayAdd) failed: array index 3 out of bounds",
		},
		{
			name:            "Type mismatch for ArrayAdd (object)",
			doc:             `{"a":{"k": "v"}}`,
			patches:         `[{"op":"ArrayAdd", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayAdd) failed: applyMapOperation failed: operation ArrayAdd cannot be applied to an object`,
		},
		{
			name:            "Type mismatch for ArrayAdd (bool)",
			doc:             `{"a":true}`,
			patches:         `[{"op":"ArrayAdd", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayAdd) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name:            "Type mismatch for ArrayAdd (number)",
			doc:             `{"a":3.1415}`,
			patches:         `[{"op":"ArrayAdd", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayAdd) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name:            "Type mismatch for ArrayAdd (string)",
			doc:             `{"a":"not-an-array"}`,
			patches:         `[{"op":"ArrayAdd", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayAdd) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name:            "Type mismatch for ArrayAdd (null)",
			doc:             `{"a":null}`,
			patches:         `[{"op":"ArrayAdd", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayAdd) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name:    "ArrayRemove from existing array",
			doc:     `{"tags":["a","b","c"]}`,
			patches: `[{"op":"ArrayRemove", "path":"/tags", "value":"b"}]`,
			wantDoc: `{"tags":["a","c"]}`,
		},
		{
			name:    "ArrayRemove for non-existent value",
			doc:     `{"tags":["a","b"]}`,
			patches: `[{"op":"ArrayRemove", "path":"/tags", "value":"c"}]`,
			wantDoc: `{"tags":["a","b"]}`,
		},
		{
			name:    "ArrayRemove using array index",
			doc:     `{"tags":["a", ["c"]]}`,
			patches: `[{"op":"ArrayRemove", "path":"/tags/2", "value":"c"}]`,
			wantDoc: `{"tags":["a",[]]}`,
		},
		{
			name:    "ArrayRemove an object",
			doc:     `{"tags":["a", ["c", {"k": "v"}]]}`,
			patches: `[{"op":"ArrayRemove", "path":"/tags/2", "value":{"k": "v"}}]`,
			wantDoc: `{"tags":["a",["c"]]}`,
		},
		{
			name:    "ArrayRemove from duplicates",
			doc:     `{"tags":[1, 1, 1, 2]}`,
			patches: `[{"op":"ArrayRemove", "path":"/tags", "value":1}]`,
			wantDoc: `{"tags":[1,1,2]}`,
		},
		{
			name:    "ArrayRemove from array with empty path",
			doc:     `[1, 2]`,
			patches: `[{"op":"ArrayRemove", "path":"", "value":2}]`,
			wantDoc: `[1]`,
		},
		{
			name:    "ArrayRemove from array",
			doc:     `[1, [2]]`,
			patches: `[{"op":"ArrayRemove", "path":"/2", "value":2}]`,
			wantDoc: `[1, []]`,
		},
		{
			name:            "ArrayRemove using invalid array index",
			doc:             `{"tags":["a", ["c"]]}`,
			patches:         `[{"op":"ArrayRemove", "path":"/tags/2/c", "value":"c"}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ArrayRemove) failed: invalid array index 'c' in path",
		},
		{
			name:            "ArrayRemove using out-of-bounds (lower) array index",
			doc:             `{"tags":["a", ["c"]]}`,
			patches:         `[{"op":"ArrayRemove", "path":"/tags/0", "value":"c"}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ArrayRemove) failed: array index 0 out of bounds",
		},
		{
			name:            "ArrayRemove using out-of-bounds (upper) array index",
			doc:             `{"tags":["a", ["c"]]}`,
			patches:         `[{"op":"ArrayRemove", "path":"/tags/3", "value":"c"}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ArrayRemove) failed: array index 3 out of bounds",
		},
		{
			name:            "Type mismatch for ArrayRemove (object)",
			doc:             `{"a":{"k": "v"}}`,
			patches:         `[{"op":"ArrayRemove", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayRemove) failed: applyMapOperation failed: operation ArrayRemove cannot be applied to an object`,
		},
		{
			name:            "Type mismatch for ArrayRemove (bool)",
			doc:             `{"a":true}`,
			patches:         `[{"op":"ArrayRemove", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayRemove) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name:            "Type mismatch for ArrayRemove (number)",
			doc:             `{"a":3.1415}`,
			patches:         `[{"op":"ArrayRemove", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayRemove) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name:            "Type mismatch for ArrayRemove (string)",
			doc:             `{"a":"not-an-array"}`,
			patches:         `[{"op":"ArrayRemove", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayRemove) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name:            "Type mismatch for ArrayRemove (null)",
			doc:             `{"a":null}`,
			patches:         `[{"op":"ArrayRemove", "path":"/a", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayRemove) failed: applyMapOperation failed: operation cannot be applied to a terminal value`,
		},
		{
			name: "Chained operations",
			doc:  `{"a":[]}`,
			patches: `[
				{"op":"ArrayAdd", "path":"/a", "value":1},
				{"op":"ArrayAdd", "path":"/a", "value":2},
				{"op":"ArrayRemove", "path":"/a", "value":1}
			]`,
			wantDoc: `{"a":[2]}`,
		},
		{
			name: "Chained operations fail",
			doc:  `{"a":[1], "b":{}}`,
			patches: `[
				{"op":"ArrayAdd", "path":"/a", "value":2},
				{"op":"ObjectAdd", "path":"/c/d", "value":3}
			]`,
			wantPatchFailed: true,
			wantMessage:     `operation 1 (ObjectAdd) failed: path not found: /c`,
		},
		{
			name: "Chained operations all fail",
			doc:  `{"a":[1], "b":{}}`,
			patches: `[
				{"op":"ArrayAdd", "path":"/e", "value":2},
				{"op":"ObjectAdd", "path":"/c/d", "value":3}
			]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ArrayAdd) failed: path not found: /e`,
		},
		{
			name:            "Path not found",
			doc:             `{"a":{"b":1}}`,
			patches:         `[{"op":"ObjectAdd", "path":"/a/x/y", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ObjectAdd) failed: path not found: /a/x`,
		},
		{
			name:    "Path is root",
			doc:     `{"a":{"b":1}}`,
			patches: `[{"op":"ObjectAdd", "path":"/", "value":1}]`,
			wantDoc: `{"a":{"b":1}, "": 1}`,
		},
		{
			name: "JSON pointer escaped characters",
			doc:  `{"a":[1], "b":{}}`,
			patches: `[
				{"op":"ArrayAdd", "path":"/a", "value":2},
				{"op":"ObjectAdd", "path":"/b", "value":3},
				{"op":"ObjectAdd", "path":"/c~0d", "value":4},
				{"op":"ObjectAdd", "path":"/b/e~1f", "value":[]},
				{"op":"ArrayAdd", "path":"/b/e~1f", "value":5}
			]`,
			wantDoc: `{"a":[1, 2], "b":{"e/f" : [5]}, "c~d": 4}`,
		},
		{
			name:            "Path empty",
			doc:             `{"a":{"b":1}}`,
			patches:         `[{"op":"ObjectAdd", "path":"", "value":1}]`,
			wantApplyFailed: true,
			wantMessage:     `operation 0 failed: error while parsing path: invalid JSON Pointer for this operation: ""`,
		},
		{
			name:            "Type mismatch traversing primitive",
			doc:             `{"a":"hello"}`,
			patches:         `[{"op":"ObjectAdd", "path":"/a/b", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ObjectAdd) failed: operation cannot be applied to a terminal value`,
		},
		{
			name:            "Type mismatch traversing primitive",
			doc:             `{"a":"hello"}`,
			patches:         `[{"op":"ObjectAdd", "path":"/a/b/c", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     `operation 0 (ObjectAdd) failed: path traverses a non-container value`,
		},
		{
			name:            "Malformed document JSON",
			doc:             `{"a":1,}`,
			patches:         `[]`,
			wantApplyFailed: true,
			wantMessage:     `failed to unmarshal document: invalid character '}' looking for beginning of object key string`,
		},
		{
			name:            "Malformed patches JSON",
			doc:             `{}`,
			patches:         `[{"op":"add"}]`,
			wantApplyFailed: true,
			wantMessage:     `operation 0 failed: invalid value format: unexpected end of JSON input`,
		},
		{
			name:    "Empty patch array",
			doc:     `{"a":1}`,
			patches: `[]`,
			wantDoc: `{"a":1}`,
		},
		{
			name:            "Unsupported operation",
			doc:             `{"a":1}`,
			patches:         `[{"op":"ObjectAdd2", "path":"/a/b", "value":1}]`,
			wantApplyFailed: true,
			wantMessage:     "operation 0 failed: unsupported op type for path parsing: ObjectAdd2",
		},
		{
			name:            "Invalid path",
			doc:             `{"a":1}`,
			patches:         `[{"op":"ObjectAdd", "path": 3, "value":1}]`,
			wantApplyFailed: true,
			wantMessage:     "failed to unmarshal patches: json: cannot unmarshal number into Go struct field patch.path of type string",
		},
		{
			name:            "Null object",
			doc:             `null`,
			patches:         `[{"op":"ObjectAdd", "path": "/", "value":1}]`,
			wantPatchFailed: true,
			wantMessage:     "operation 0 (ObjectAdd) failed: operation cannot be applied to a terminal value",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewPatcher()
			finalDoc, patchFailed, applyFailed, err := p.Apply([]byte(tc.doc), []byte(tc.patches))

			if tc.wantApplyFailed || tc.wantPatchFailed {
				if err == nil {
					t.Fatalf("Expected a processing error, but got nil")
				}

				if err.Error() != tc.wantMessage {
					t.Fatalf("Expected error %v but got error %v", tc.wantMessage, err.Error())
				}

				if applyFailed != tc.wantApplyFailed {
					t.Errorf("Expected applyFailed to be %v, but got %v", tc.wantApplyFailed, applyFailed)
				}
				if patchFailed != tc.wantPatchFailed {
					t.Errorf("Expected patchFailed to be %v, but got %v", tc.wantPatchFailed, patchFailed)
				}
				return
			}

			if err != nil {
				t.Fatalf("Apply() returned an unexpected error: %v", err)
			}

			var finalData any
			if err := json.Unmarshal(finalDoc, &finalData); err != nil {
				t.Fatalf("Failed to unmarshal final document: %v", err)
			}

			var wantData any
			if err := json.Unmarshal([]byte(tc.wantDoc), &wantData); err != nil {
				t.Fatalf("Failed to unmarshal wanted document: %v", err)
			}

			if !reflect.DeepEqual(finalData, wantData) {
				gotJSON, err := json.Marshal(finalData)
				if err != nil {
					t.Fatalf("failed to unmarshal finalData")
				}
				t.Errorf("Final document does not match expected document.\n got: %s\nwant: %s", gotJSON, tc.wantDoc)
			}
		})
	}
}
