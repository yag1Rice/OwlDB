package storage

import (
	"cmp"
	"context"
	"iter"
)

// DBIndex is the concurrent index interface required by the assignment. It
// supports atomic Upsert/Remove, point lookup via Find, and a consistent range
// Query that yields a snapshot between start and end (inclusive).
type DBIndex[K cmp.Ordered, V any] interface {
	Upsert(key K, onUpsert func(key K, currValue V, exists bool) (newValue V, err error)) (updated bool, err error) // Upsert inserts or updates a key-value pair
	Remove(key K, onRemove func(key K, currValue V) (err error)) (removedValue V, removed bool, err error)          // Remove deletes a key-value pair
	Find(key K) (foundValue V, found bool)                                                                          // Find looks up a value by key
	Query(ctx context.Context, start K, end K) (iter.Seq2[K, V], error)                                             // Query returns an iterator over key-value pairs in the specified range
}
