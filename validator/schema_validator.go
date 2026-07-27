// Package validator compiles a JSON Schema and validates OwlDB documents
// using the provided jsondata.JSONValue.Validate API. It exposes a simple
// Validator that loads a schema from file and validates JSON bytes against it.
package validator

import (
	"encoding/json"
	"fmt"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/jsondata"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"log/slog"
)

// The `Validator` struct represents a JSON schema validator.
type Validator struct {
	schema *jsonschema.Schema // Compiled JSON schema
}

// The NewValidator function creates a new validator instance based
// on a JSON schema file.
func NewValidator(jsonSchemaFilename string) (Validator, error) {
	compiler := jsonschema.NewCompiler()

	// Compile JSON schema
	sch, err := compiler.Compile(jsonSchemaFilename)

	if err != nil {
		slog.Error("schema compilation error", "error", err)
		return Validator{}, err
	}

	return Validator{schema: sch}, nil
}

// The `Validate` method in the `Validator` struct is a function that takes a byte slice representing
// JSON data as input and returns an error.
func (v Validator) ValidateData(byteData []byte) error {

	// Unmarshal JSON data
	var jsonData jsondata.JSONValue
	err := json.Unmarshal(byteData, &jsonData)
	if err != nil {
		slog.Error("validation failed: invalid JSON", "error", err)
		return fmt.Errorf("schema validation failed: document is an invalid JSON object") // Not sure what this should be
	}

	// Validate the JSON data against the compiled schema
	if err := jsonData.Validate(v.schema); err != nil {
		msg := fmt.Sprintf("%#v", err)
		slog.Error("data does not conform to the schema", "error", msg)
		return fmt.Errorf("schema validation failed: document does not match schema") // Not sure what this should be
	}

	// Validation successful
	return nil
}
