package requests

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"cmp"
	"context"
	"fmt"
	"iter"
	"sort"
	"sync"

	"github.com/RICE-COMP318-FALL25/owldb-p1group19/auth"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/patcher"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/sse"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/storage"
	"github.com/RICE-COMP318-FALL25/owldb-p1group19/validator"
)

// mockIndex is a test-only implementation of the DBIndex interface.
type mockIndex[K cmp.Ordered, V any] struct {
	mtx   sync.RWMutex
	index map[K]V
}

// newMockIndex creates a new mockIndex for testing.
func newMockIndex[K cmp.Ordered, V any]() *mockIndex[K, V] {
	return &mockIndex[K, V]{
		index: make(map[K]V),
	}
}

func (m *mockIndex[K, V]) Upsert(key K, onUpsert func(key K, currValue V, exists bool) (newValue V, err error)) (updated bool, err error) {
	m.mtx.Lock()
	defer m.mtx.Unlock()

	currValue, exists := m.index[key]
	newValue, err := onUpsert(key, currValue, exists)
	if err != nil {
		return false, err
	}
	m.index[key] = newValue
	return exists, nil
}

func (m *mockIndex[K, V]) Remove(key K, onRemove func(key K, currValue V) error) (removedValue V, removed bool, err error) {
	m.mtx.Lock()
	defer m.mtx.Unlock()

	currValue, exists := m.index[key]
	if !exists {
		var zero V
		return zero, false, fmt.Errorf("key not found")
	}

	if err := onRemove(key, currValue); err != nil {
		var zero V
		return zero, false, err
	}

	delete(m.index, key)
	return currValue, true, nil
}

func (m *mockIndex[K, V]) Find(key K) (foundValue V, found bool) {
	m.mtx.RLock()
	defer m.mtx.RUnlock()
	val, ok := m.index[key]
	return val, ok
}

func (m *mockIndex[K, V]) Query(ctx context.Context, start K, end K) (iter.Seq2[K, V], error) {
	m.mtx.RLock()
	defer m.mtx.RUnlock()

	var results []struct {
		k K
		v V
	}
	for k, v := range m.index {
		if k >= start && k < end {
			results = append(results, struct {
				k K
				v V
			}{k, v})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].k < results[j].k
	})

	return func(yield func(K, V) bool) {
		for _, kv := range results {
			if !yield(kv.k, kv.v) {
				return
			}
		}
	}, nil
}

var testToken string

// MockValidator is a test-only implementation of requests.Validator that always succeeds
type MockValidator struct{}

// NewMockValidator creates a new MockValidator instance
func NewMockValidator() MockValidator {
	return MockValidator{}
}

// ValidateData always returns nil (no error)
func (m MockValidator) ValidateData(data []byte) error {
	return nil
}

func setUpRequestHandler() RequestHandler {
	collectionFactory := func() storage.DBIndex[string, storage.Collection] {
		return newMockIndex[string, storage.Collection]()
	}
	documentFactory := func() storage.DBIndex[string, storage.Document] {
		return newMockIndex[string, storage.Document]()
	}

	// Note: docPatcher and schVal are used for PATCH
	docPatcher := patcher.NewPatcher()
	pubSub := sse.NewPubSubManager()
	schVal, err := validator.NewValidator("../validator/test_schema.json")
	if err != nil {
		slog.Error("failed to create schema validator")
	}
	registry := storage.NewRegistry(collectionFactory, documentFactory, schVal, docPatcher, pubSub)
	authMgr := auth.NewDefaultManager()
	// generate a token usable by tests
	if tok, err := authMgr.GenerateToken("tester"); err == nil {
		testToken = tok
	}

	return NewRequestHandler(registry, authMgr, NewMockValidator(), pubSub)
}

func stringifyJSON(v any) string {
	serial, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}

	return string(serial)
}

// Unit tests for path helpers
func TestDecodeRequestPath(t *testing.T) {
	req := httptest.NewRequest("GET", "/v1/db%2Fdoc", nil)
	decodeRequestPath(req)
	if req.URL.Path != "/v1/db/doc" {
		t.Fatalf("decodeRequestPath failed: got %q", req.URL.Path)
	}

	req2 := httptest.NewRequest("GET", "/v1/%252Fdb/doc", nil)
	decodeRequestPath(req2)
	if req2.URL.Path != "/v1/%2Fdb/doc" {
		t.Fatalf("decodeRequestPath double-encoded failed: got %q", req2.URL.Path)
	}
}

func TestPathParityHelpers(t *testing.T) {
	if !isValidDocumentPath("doc") || isValidDocumentPath("doc/col") {
		t.Fatalf("document parity helper incorrect")
	}
	if !isValidCollectionPath("doc/col") || isValidCollectionPath("doc") {
		t.Fatalf("collection parity helper incorrect")
	}
}

// addAuth sets the Authorization header using a shared test token
func addAuth(r *http.Request) *http.Request {
	if testToken != "" {
		r.Header.Set("Authorization", "Bearer "+testToken)
	}
	return r
}
