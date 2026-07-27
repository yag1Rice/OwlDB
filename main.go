// This file is a skeleton for your project. You should replace this
// comment with true documentation.

package main

import (
	"fmt"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/sse"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/RICE-COMP318-FALL25/owldb-p1group19/auth"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/cli_reader"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/patcher"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/requests"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/skiplist"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/storage"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/validator"
)

// The main function sets up an HTTP server with CLI parsing, token handling, request handling, and
// graceful shutdown functionality.
func main() {
	var server http.Server
	var port int
	var err error

	// CLI Parsing
	port, schemaFileName, tokenFileName, err := cli_reader.ReadCLI()

	if err != nil {
		slog.Error("Error parsing command line", "Error", err)
		return
	}

	// Token Handling
	tokenMap := cli_reader.ParseTokenFile(tokenFileName)

	slog.Info("Schema File Name", "schemaFile", schemaFileName)
	slog.Info("Token Mapping", "tokenMap", tokenMap)

	schemaValidator, err := validator.NewValidator(schemaFileName)
	if err != nil {
		slog.Error("failed to create schema validator", "error", err)
		return
	}

	const skipListLevels = 19
	collectionFactory := func() storage.DBIndex[string, storage.Collection] {
		return skiplist.NewStringSkipList[storage.Collection](skipListLevels)
	}
	documentFactory := func() storage.DBIndex[string, storage.Document] {
		return skiplist.NewStringSkipList[storage.Document](skipListLevels)
	}

	pubSubManager := sse.NewPubSubManager()

	// Initialize storage registry
	docPatcher := patcher.NewPatcher()
	registry := storage.NewRegistry(collectionFactory, documentFactory, schemaValidator, docPatcher, pubSubManager)

	// Initialize auth manager and install static tokens with 24h expiry if provided
	authMgr := auth.NewDefaultManager()
	if len(tokenMap) > 0 {
		authMgr.InstallStaticTokens(tokenMap)
	}

	requestHandler := requests.NewRequestHandler(registry, authMgr, schemaValidator, pubSubManager)

	server = http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: requests.New(requestHandler),
	}

	// DO NOT IGNORE THIS COMMENT!
	// The following code should go last and remain unchanged. Note that you
	// must actually initialize 'server' and 'port' before this.  Also note that
	// the server is started below by calling 'server.ListenAndServe()'.  You
	// must not start the server before this.

	// signal.Notify requires the channel to be buffered
	ctrlc := make(chan os.Signal, 1)
	signal.Notify(ctrlc, os.Interrupt, syscall.SIGTERM)
	go func() {
		// Wait for Ctrl-C signal
		<-ctrlc
		err := server.Close()
		if err != nil {
			slog.Error("Error closing server", "error", err)
		} else {
			slog.Info("No error closing server")
		}

	}()

	// Start server
	slog.Info("Listening", "port", port)
	err = server.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		slog.Error("Server closed", "error", err)
	} else {
		slog.Info("Server closed", "error", err)
	}
}
