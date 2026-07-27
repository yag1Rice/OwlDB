package validator

import (
	"log/slog"
	"os"
	"testing"
)

// writeTempFile creates a temporary file with the given content and returns its path.
func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "schema-*.json")
	if err != nil {
		slog.Error("failed to create temp file", slog.String("error", err.Error()))
		t.Fatalf("failed to create temp file: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		slog.Error("failed to write temp file", slog.String("error", err.Error()))
		t.Fatalf("failed to write temp file: %v", err)
	}
	if err := f.Close(); err != nil {
		slog.Error("failed to close temp file", slog.String("error", err.Error()))
		t.Fatalf("failed to close temp file: %v", err)
	}
	return f.Name()
}

// TestCompileFromFile_SuccessAndValidate tests that a valid schema JSON file
// can be compiled and used to validate JSON documents.
func TestCompileFromFile_SuccessAndValidate(t *testing.T) {
	schemaJSON := `{
        "type": "object",
        "properties": {
            "power_level": {"type": "integer"}
        },
        "required": ["power_level"],
        "additionalProperties": false
    }`
	path := writeTempFile(t, schemaJSON)

	schVal, err := NewValidator(path)
	if err != nil {
		slog.Error("failed to create validator", slog.String("error", err.Error()))
		t.Fatalf("unexpected compile error: %v", err)
	}

	j := []byte(`{"power_level": 9001}`)

	if err := schVal.ValidateData(j); err != nil {
		slog.Error("validation failed for valid document", slog.String("error", err.Error()))
		t.Fatalf("expected valid document, got error: %v", err)
	}

	// Invalid document (wrong type)
	j2 := []byte(`{"power_level": "over"}`)
	if err := schVal.ValidateData(j2); err == nil {
		slog.Error("expected validation error for invalid document, got nil")
		t.Fatalf("expected validation error for invalid document, got nil")
	}
}

// TestCompileFromFile_InvalidSchemaJSON tests that an invalid schema JSON file
// produces an error when attempting to compile it.
func TestCompileFromFile_InvalidSchemaJSON(t *testing.T) {
	path := writeTempFile(t, "{") // malformed JSON
	if _, err := NewValidator(path); err == nil {
		slog.Error("expected compile error for malformed schema JSON, got nil")
		t.Fatalf("expected compile error for malformed schema JSON, got nil")
	}
}

// This test ensures that the committed schema/test_schema.json file is valid
// and behaves as expected.
func TestCompileFromFile_UsesTestSchemaJSON(t *testing.T) {
	// Use the committed schema/test_schema.json file
	schVal, err := NewValidator("test_schema.json")
	if err != nil {
		slog.Error("failed to create validator for test_schema.json", slog.String("error", err.Error()))
		t.Fatalf("unexpected compile error for test_schema.json: %v", err)
	}

	good := []byte(`{"name":"alice","age":30}`)

	if err := schVal.ValidateData(good); err != nil {
		slog.Error("validation failed for valid doc for test_schema.json", slog.String("error", err.Error()))
		t.Fatalf("expected valid doc for test_schema.json, got %v", err)
	}

	// Invalid doc: missing required 'name'
	bad := []byte(`{"age":30}`)
	if err := schVal.ValidateData(bad); err == nil {
		slog.Error("expected validation error for missing required field 'name', got nil")
		t.Fatalf("expected validation error for missing required field 'name'")
	}
}

func TestInvalidJSON(t *testing.T) {
	schemaJSON := `{
		"type": "object",
		"properties": {
			"power_level": {"type": "integer"}
		},
		"required": ["power_level"],
		"additionalProperties": false
	}`
	path := writeTempFile(t, schemaJSON)

	schVal, err := NewValidator(path)
	if err != nil {
		slog.Error("failed to create validator", slog.String("error", err.Error()))
		t.Fatalf("unexpected compile error: %v", err)
	}

	j := []byte(`{power_level: "over"}`)
	if err := schVal.ValidateData(j); err == nil {
		slog.Error("expected validation error for invalid document, got nil")
		t.Fatalf("expected validation error for invalid document, got nil")
	}
}
