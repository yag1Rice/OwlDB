package storage

// Collection represents a collection of documents in the database.
type Collection struct {
	name      string                    // name of the collection
	documents DBIndex[string, Document] // documents in the collection
}

// The NewCollection function creates a new collection with a specified name and document factory function.
func NewCollection(name string, documentFactory func() DBIndex[string, Document]) Collection {
	return Collection{
		name:      name,
		documents: documentFactory(),
	}
}
