// Package storage manages OwlDB databases, documents, and collections in memory.
// It composes indices (via DBIndex factories) and services (schema validator
// and patcher) behind a Registry that implements the database/document/
// collection operations required by the API.
package storage

import (
	"cmp"
)

type DBIndexFactory[K cmp.Ordered, V any] func() DBIndex[K, V]

// Registry holds all databases. It is configured with factory functions to create
// the underlying data structures, making it independent of a specific implementation.
type Registry struct {
	databases          DBIndex[string, Collection]        // top-level databases
	documentFactory    DBIndexFactory[string, Document]   // factory for document indexes
	collectionFactory  DBIndexFactory[string, Collection] // factory for collection indexes
	docSchemaValidator validatorInterf                    // document schema validator
	docPatcher         patcherInterf                      // document patcher
	eventPublisher     eventPublisher                     // event publisher for document events
}

// NewRegistry creates a new Registry. It requires factory functions for creating
// the indexes for collections and documents.
func NewRegistry(
	collectionIndexFactory DBIndexFactory[string, Collection],
	documentIndexFactory DBIndexFactory[string, Document],
	docSchemaValidator validatorInterf,
	docPatcher patcherInterf,
	eventPublisher eventPublisher,
) *Registry {
	return &Registry{
		// Use the factory to create the root 'databases' index
		databases:          collectionIndexFactory(),
		documentFactory:    documentIndexFactory,
		collectionFactory:  collectionIndexFactory,
		docSchemaValidator: docSchemaValidator,
		docPatcher:         docPatcher,
		eventPublisher:     eventPublisher,
	}
}
