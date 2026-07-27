package cli_reader

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The TestReadCLI function contains test cases for a CLI reader function, including happy path
// scenarios, default port handling, and error cases.
func TestReadCLI(t *testing.T) {
	// Helper function to create a temporary file with content.
	// t.TempDir() creates a directory that is automatically cleaned up.
	createTempFile := func(t *testing.T, name, content string) string {
		t.Helper()
		dir := t.TempDir()
		filePath := filepath.Join(dir, name)
		err := os.WriteFile(filePath, []byte(content), 0644)
		if err != nil {
			slog.Error(fmt.Sprintf("Failed to create temp file: %v", err))
			t.Fatalf("Failed to create temp file: %v", err)
		}
		return filePath
	}

	// Subtest for the successful "happy path" case
	t.Run("successful parsing with all flags", func(t *testing.T) {
		// 1. Setup: Create mock files
		schemaFileName := createTempFile(t, "schema.json", "{}")
		tokenFileName := createTempFile(t, "token.json", "{}")

		// 2. Setup: Manipulate os.Args for this test case
		originalArgs := os.Args
		defer func() { os.Args = originalArgs }() // CRITICAL: Restore original args
		os.Args = []string{
			"cmd", // The first argument is always the program name
			"-p", "8080",
			"-s", schemaFileName,
			"-t", tokenFileName,
		}

		// This is necessary because the flag set might have state from other tests.
		flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

		// 3. Execution: Call the function we are testing
		port, schema, token, err := ReadCLI()

		// 4. Assertion: Check the results
		if err != nil {
			slog.Error(fmt.Sprintf("Expected no error, but got: %v", err))
			t.Fatalf("Expected no error, but got: %v", err)
		}
		if port != 8080 {
			slog.Error(fmt.Sprintf("Expected port 8080, but got %d", port))
			t.Errorf("Expected port 8080, but got %d", port)
		}
		if schema != schemaFileName {
			slog.Error(fmt.Sprintf("Expected schema content %q, but got %q", schemaFileName, schema))
			t.Errorf("Expected schema content %q, but got %q", schemaFileName, schema)
		}
		if token != tokenFileName {
			slog.Error(fmt.Sprintf("Expected token content %q, but got %q", tokenFileName, token))
			t.Errorf("Expected token content %q, but got %q", tokenFileName, token)
		}
	})

	t.Run("uses default port when not specified", func(t *testing.T) {
		schemaFileName := createTempFile(t, "schema.json", "{}")
		tokenFileName := createTempFile(t, "token.json", "{}")

		originalArgs := os.Args
		defer func() { os.Args = originalArgs }()
		os.Args = []string{"cmd", "-s", schemaFileName, "-t", tokenFileName}
		flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

		port, schema, token, err := ReadCLI()

		if err != nil {
			slog.Error(fmt.Sprintf("Expected no error, but got: %v", err))
			t.Fatalf("Expected no error, but got: %v", err)
		}

		if schema != schemaFileName {
			slog.Error(fmt.Sprintf("Expected schema content %q, but got %q", schemaFileName, schema))
			t.Errorf("Expected schema content %q, but got %q", schemaFileName, schema)
		}
		if token != tokenFileName {
			slog.Error(fmt.Sprintf("Expected token content %q, but got %q", tokenFileName, token))
			t.Errorf("Expected token content %q, but got %q", tokenFileName, token)
		}

		expectedDefaultPort := 3318
		if port != expectedDefaultPort {
			slog.Error(fmt.Sprintf("Expected default port %d, but got %d", expectedDefaultPort, port))
			t.Errorf("Expected default port %d, but got %d", expectedDefaultPort, port)
		}
	})

	t.Run("successful parsing without token file", func(t *testing.T) {
		schemaFileName := createTempFile(t, "schema.json", "{}")

		originalArgs := os.Args
		defer func() { os.Args = originalArgs }()
		os.Args = []string{"cmd", "-s", schemaFileName}
		flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

		port, schema, token, err := ReadCLI()

		if err != nil {
			slog.Error(fmt.Sprintf("Expected no error, but got: %v", err))
			t.Fatalf("Expected no error, but got: %v", err)
		}
		if port != 3318 {
			slog.Error(fmt.Sprintf("Expected port 3318, but got %d", port))
			t.Errorf("Expected port 3318, but got %d", port)
		}
		if schema != schemaFileName {
			slog.Error(fmt.Sprintf("Expected schema content %q, but got %q", schemaFileName, schema))
			t.Errorf("Expected schema content %q, but got %q", schemaFileName, schema)
		}
		if token != "" {
			slog.Error(fmt.Sprintf("Expected empty token content, but got %q", token))
			t.Errorf("Expected empty token content, but got %q", token)
		}
	})

	// Table-driven test for error cases
	errorTestCases := []struct {
		name          string
		args          []string
		expectedError string
	}{
		{
			name:          "missing schema file flag",
			args:          []string{"cmd", "-t", "some-token-file.json"},
			expectedError: "no schema file specified",
		},
		{
			name:          "schema file does not exist",
			args:          []string{"cmd", "-s", "non-existent-file.json", "-t", "token.json"},
			expectedError: "failed to open schema file",
		},
		// {
		// 	name:          "token file does not exist",
		// 	args:          []string{"cmd", "-s", "schema.json", "-t", "non-existent-file.txt"},
		// 	expectedError: "failed to open token file",
		// },
	}

	for _, tc := range errorTestCases {
		t.Run(tc.name, func(t *testing.T) {
			// For the "schema file does not exist" case, we need a valid token file.
			if strings.Contains(tc.name, "schema file does not exist") {
				tokenFile := createTempFile(t, "token.json", "{}")
				// Replace placeholder in args with real file path
				for i, arg := range tc.args {
					if arg == "token.json" {
						tc.args[i] = tokenFile
					}
				}
			}
			// For the "token file does not exist" case, we need a valid schema file.
			// if strings.Contains(tc.name, "token file does not exist") {
			// 	schemaFile := createTempFile(t, "schema.json", "{}")
			// 	// Replace placeholder in args with real file path
			// 	for i, arg := range tc.args {
			// 		if arg == "schema.json" {
			// 			tc.args[i] = schemaFile
			// 		}
			// 	}
			// }

			originalArgs := os.Args
			defer func() { os.Args = originalArgs }()
			os.Args = tc.args
			flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)

			_, _, _, err := ReadCLI()

			if err == nil {
				slog.Error("Expected an error, but got nil")
				t.Fatal("Expected an error, but got nil")
			}
			if !strings.Contains(err.Error(), tc.expectedError) {
				slog.Error(fmt.Sprintf("Expected error message to contain %q, but got %q", tc.expectedError, err.Error()))
				t.Errorf("Expected error message to contain %q, but got %q", tc.expectedError, err.Error())
			}
		})
	}
}

// The TestParseTokenFile function tests the parsing of token files in a Go program, including
// scenarios for valid, empty, non-existent, and malformed JSON files.
func TestParseTokenFile(t *testing.T) {
	// Helper function to create a temporary file with content.
	// t.TempDir() creates a directory that is automatically cleaned up.
	createTempFile := func(t *testing.T, name, content string) string {
		t.Helper()
		dir := t.TempDir()
		filePath := filepath.Join(dir, name)
		err := os.WriteFile(filePath, []byte(content), 0644)
		if err != nil {
			slog.Error(fmt.Sprintf("Failed to create temp file: %v", err))
			t.Fatalf("Failed to create temp file: %v", err)
		}
		return filePath
	}

	t.Run("successful parsing of valid token file", func(t *testing.T) {
		tokenContent := `{"token1": "value1", "token2": "value2"}`
		tokenFileName := createTempFile(t, "token.json", tokenContent)

		tokenMap := ParseTokenFile(tokenFileName)

		expectedMap := map[string]string{
			"token1": "value1",
			"token2": "value2",
		}

		if len(tokenMap) != len(expectedMap) {
			slog.Error(fmt.Sprintf("Expected map length %d, but got %d", len(expectedMap), len(tokenMap)))
			t.Fatalf("Expected map length %d, but got %d", len(expectedMap), len(tokenMap))
		}

		for k, v := range expectedMap {
			if tokenMap[k] != v {
				slog.Error(fmt.Sprintf("For key %q, expected value %q, but got %q", k, v, tokenMap[k]))
				t.Errorf("For key %q, expected value %q, but got %q", k, v, tokenMap[k])
			}
		}
	})

	t.Run("empty token file returns empty map", func(t *testing.T) {
		tokenFileName := createTempFile(t, "empty_token.json", "")

		tokenMap := ParseTokenFile(tokenFileName)
		if len(tokenMap) != 0 {
			slog.Error(fmt.Sprintf("Expected empty map, but got: %v", tokenMap))
			t.Fatal("Expected empty map, but got:", tokenMap)
		}
	})

	t.Run("non-existent token file returns empty map", func(t *testing.T) {
		tokenMap := ParseTokenFile("non_existent_file.json")
		if len(tokenMap) != 0 {
			slog.Error(fmt.Sprintf("Expected empty map, but got: %v", tokenMap))
			t.Fatal("Expected empty map, but got:", tokenMap)
		}
	})

	t.Run("malformed JSON in token file returns empty map", func(t *testing.T) {
		tokenContent := `{"token1": "value1", "token2": value2}` // value2 is not quoted
		tokenFileName := createTempFile(t, "malformed_token.json", tokenContent)

		tokenMap := ParseTokenFile(tokenFileName)
		if len(tokenMap) != 0 {
			slog.Error(fmt.Sprintf("Expected empty map, but got: %v", tokenMap))
			t.Errorf("Expected empty map, but got: %v", tokenMap)
		}
	})

	t.Run("no token file returns empty map", func(t *testing.T) {
		tokenMap := ParseTokenFile("")
		if len(tokenMap) != 0 {
			slog.Error(fmt.Sprintf("Expected empty map, but got: %v", tokenMap))
			t.Errorf("Expected empty map, but got: %v", tokenMap)
		}
	})
}
