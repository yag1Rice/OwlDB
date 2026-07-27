package cli_reader

import (
	"io"
	"log/slog"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// Disable all slog output during tests
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))

	// Run tests and exit
	code := m.Run()
	os.Exit(code)
}
