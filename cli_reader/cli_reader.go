// Package cli_reader parses OwlDB CLI flags and optional token files. It supports:
// - -p <port> (default 3318)
// - -s <schema file> (required)
// - -t <token file> (optional JSON: {"username":"token", ...})
// ReadCLI returns (port, schemaFilePath, tokenFilePath, error). Use ParseTokenFile
// to load tokens when -t is provided.
package cli_reader

import (
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
)

// ReadCLI parses -p (port), -s (schema file), and -t (token file).
// It requires -s and returns (port, schemaFilePath, tokenFilePath, error).
func ReadCLI() (int, string, string, error) {

	var port int
	var schemaFileName string
	var tokenFileName string

	flag.IntVar(&port, "p", 3318, "Port to listen on")
	flag.StringVar(&schemaFileName, "s", "", "Path to schema file")
	flag.StringVar(&tokenFileName, "t", "", "Path to token file")

	flag.Parse()

	// Ensure that a schema file was specified on the command line.
	if schemaFileName == "" {
		slog.Error("no schema file specified")
		return 0, "", "", fmt.Errorf("no schema file specified")
	}

	schemaFile, err := openSchemaFile(schemaFileName)
	if err != nil {
		slog.Error(fmt.Sprintf("failed to open schema file: %v", schemaFileName))
		return 0, "", "", err // return zero values and the error
	}

	return port, schemaFile, tokenFileName, nil
}

// The function `openSchemaFile` opens a file with the given file name and returns the file
// name or an error.
func openSchemaFile(schemaFileName string) (string, error) {
	// open file using os.Open
	file, err := os.Open(schemaFileName)
	if err != nil {
		slog.Error(fmt.Sprintf("failed to open schema file: %v", schemaFileName))
		return "", fmt.Errorf("failed to open schema file: %v", schemaFileName)
	}

	defer func() {
		if err := file.Close(); err != nil {
			slog.Error("Error closing schema file", "Error", err)
		}
	}()

	return schemaFileName, nil
}

// ParseTokenFile reads a JSON token file and parses it into a map[string]string (username->token).
func ParseTokenFile(tokenFileName string) map[string]string {
	tokenMap := make(map[string]string)

	if tokenFileName != "" {
		// read file
		tokenFile, err := os.ReadFile(tokenFileName)
		if err != nil {
			slog.Error(fmt.Sprintf("failed to read token file: %v", tokenFileName))
			return tokenMap
		}
		// parse json file into map
		err = json.Unmarshal(tokenFile, &tokenMap)
		if err != nil {
			slog.Error(fmt.Sprintf("failed to parse token file: %v", tokenFileName))
			return tokenMap
		}
	}
	return tokenMap
}
