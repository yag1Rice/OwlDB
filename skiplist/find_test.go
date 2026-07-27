package skiplist

import (
	"testing"
)

func TestFind(t *testing.T) {
	idx := NewStringSkipList[string](1000)

	// Pre-populate the index
	_, _ = idx.Upsert("hello", func(k string, v string, e bool) (string, error) { return "world", nil })

	t.Run("FindExisting", func(t *testing.T) {
		val, found := idx.Find("hello")
		if !found {
			t.Fatal("expected to find key 'hello'")
		}
		if val != "world" {
			t.Errorf("expected value to be 'world', got '%s'", val)
		}
	})

	t.Run("FindNonExisting", func(t *testing.T) {
		_, found := idx.Find("goodbye")
		if found {
			t.Error("did not expect to find key 'goodbye'")
		}
	})
}
