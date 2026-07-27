// Package skiplist provides a concurrent, generic skip list that implements
// OwlDB's DBIndex interface. It uses lazy synchronization with per-node mutexes
// and atomic timestamps to support atomic Upsert/Remove and consistent range
// Query snapshots. Keys are any cmp.Ordered type and values are generic.
package skiplist

import (
	"cmp"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// SkipList represents a generic skip list for a concurrent-safe implementation of DBIndex.
// randSource and randMtx are used for Upsert to probabilistically choose a level
// timestamp is necessary to keep track of Upsert / Remove state for Query
type SkipList[K cmp.Ordered, V any] struct {
	head     *node[K, V] // head is the sentinel node for the SkipList
	maxLevel int32       // maxLevel is the highest level of the SkipList

	randSource *rand.Rand // randSource is the source of random numbers for the SkipList
	randMtx    sync.Mutex // randMtx is the mutex for the random number generator

	timestamp atomic.Uint64 // timestamp is the timestamp of the SkipList
}

// node represents a single generic element within SkipList.
// mtx locks the node and next is a slice of pointers to the successor nodes
type node[K cmp.Ordered, V any] struct {
	mtx   sync.Mutex // mtx locks the node
	key   K          // key is the key of the node
	value V          // value is the value of the node

	topLevel    atomic.Int32 // topLevel is the highest level containing this node
	marked      atomic.Bool  // marked is whether this node is marked for removal
	fullyLinked atomic.Bool  // fullyLinked is whether this node has been fully added to the SkipList

	next []atomic.Pointer[node[K, V]] // next is a slice of pointers to the successor nodes
}

// NewStringSkipList is a convenience method that initializes and returns a new SkipList with the given maxLevel and string keys
// maxLevel must be a positive integer
func NewStringSkipList[V any](maxLevel int32) *SkipList[string, V] {
	return NewSkipList[string, V](maxLevel, "", string([]rune{unicode.MaxRune, unicode.MaxRune}))
}

// NewSkipList initializes and returns a new SkipList with the given maxLevel
// maxLevel must be a positive integer, and headKey must be less than tailKey
func NewSkipList[K cmp.Ordered, V any](maxLevel int32, headKey, tailKey K) *SkipList[K, V] {
	var zeroVal V
	head := newNode(
		headKey,
		zeroVal,
		maxLevel,
	)
	head.fullyLinked.Store(true)

	tail := newNode(
		tailKey,
		zeroVal,
		maxLevel,
	)
	for i := 0; i <= int(maxLevel); i++ {
		head.next[i].Store(tail)
	}
	tail.fullyLinked.Store(true)

	return &SkipList[K, V]{
		head:       head,
		maxLevel:   maxLevel,
		randSource: rand.New(rand.NewSource(time.Now().UnixNano())),
		randMtx:    sync.Mutex{},
	}
}

// newNode creates a new node with the given key, value, and topLevel
func newNode[K cmp.Ordered, V any](key K, value V, topLevel int32) *node[K, V] {
	n := node[K, V]{
		mtx:   sync.Mutex{},
		key:   key,
		value: value,

		topLevel:    atomic.Int32{},
		marked:      atomic.Bool{},
		fullyLinked: atomic.Bool{},

		// next slice is of size (topLevel + 1) because levels are 0-indexed
		next: make([]atomic.Pointer[node[K, V]], topLevel+1),
	}
	n.topLevel.Store(topLevel)

	return &n
}
