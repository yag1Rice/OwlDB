package storage

import (
	"time"
)

// Document represents a document in the database, including its name, body, metadata, and any
// sub-collections it may contain.
type Document struct {
	name        string                      // name of the document
	body        []byte                      // body of the document
	meta        metadata                    // metadata of the document
	collections DBIndex[string, Collection] // sub-collections within the document
}

// metadata holds information about the creation and last modification of a document.
type metadata struct {
	CreatedBy      string `json:"createdBy"`      // username of the creator
	CreatedAt      int64  `json:"createdAt"`      // creation timestamp in milliseconds since epoch
	LastModifiedBy string `json:"lastModifiedBy"` // username of the last modifier
	LastModifiedAt int64  `json:"lastModifiedAt"` // last modification timestamp in milliseconds since epoch
}

// The NewDocument function creates a new document with the specified name, body, creator, and
// collection factory.
func newDocument(name string, body []byte, createdBy string, collectionFactory func() DBIndex[string, Collection]) Document {
	now := time.Now().UnixMilli() // current time in milliseconds since epoch
	return Document{
		name: name,
		body: body,
		meta: metadata{
			CreatedBy:      createdBy,
			CreatedAt:      now,
			LastModifiedBy: createdBy,
			LastModifiedAt: now,
		},
		collections: collectionFactory(),
	}
}

// The UpdateDocument function updates a document with new content and the username of the user making
// the update.
func updateDocument(doc Document, newBody []byte, updateUsername string) Document {
	return Document{
		name: doc.name,
		body: newBody,
		meta: metadata{
			CreatedBy:      doc.meta.CreatedBy,
			CreatedAt:      doc.meta.CreatedAt,
			LastModifiedBy: updateUsername,
			LastModifiedAt: time.Now().UnixMilli(),
		},
		collections: doc.collections,
	}
}
