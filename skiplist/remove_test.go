package skiplist

import (
	"errors"
	"fmt"
	"testing"
)

func TestRemove(t *testing.T) {
	t.Run("RemoveExistingKey", func(t *testing.T) {
		idx := NewStringSkipList[int](1000)

		// Pre-populate the index
		_, _ = idx.Upsert("a", func(k string, v int, e bool) (int, error) { return 123, nil })

		removedVal, removed, err := idx.Remove("a", func(key string, currValue int) (err error) {
			if currValue != 123 {
				t.Errorf("expected current value in callback to be 123, got %d", currValue)
			}
			return nil
		})

		if err != nil {
			t.Fatalf("unexpected error on remove: %v", err)
		}
		if !removed {
			t.Fatal("expected removed to be true")
		}
		if removedVal != 123 {
			t.Errorf("expected removed value to be 123, got %d", removedVal)
		}

		_, found := idx.Find("a")
		if found {
			t.Error("key 'a' should not be found after removal")
		}
	})

	t.Run("RemoveNonExistentKey", func(t *testing.T) {
		idx := NewStringSkipList[int](1000)

		expectedErr := fmt.Errorf("no matching node found")
		removedVal, removed, err := idx.Remove("a", func(key string, currValue int) (err error) {
			return nil // OnRemove will not be called since code should error out before this
		})

		if err == nil || err.Error() != expectedErr.Error() {
			t.Fatalf("expected error '%v', got '%v'", expectedErr, err)
		}
		if removed {
			t.Error("expected removed to be false")
		}
		if removedVal != 0 {
			t.Errorf("expected removed value to be zero value, got %d", removedVal)
		}

		_, found := idx.Find("a")
		if found {
			t.Error("key 'a' should not be found after removal")
		}
	})

	t.Run("OnRemoveReturnsError", func(t *testing.T) {
		idx := NewStringSkipList[int](1000)

		// Pre-populate the index
		_, _ = idx.Upsert("a", func(k string, v int, e bool) (int, error) { return 123, nil })

		expectedErr := errors.New("encountered error on onRemove: callback error")
		_, _, err := idx.Remove("a", func(key string, currValue int) (err error) {
			return errors.New("callback error")
		})

		if err.Error() != expectedErr.Error() {
			t.Fatalf("expected error '%v', got '%v'", expectedErr, err)
		}

		// Ensure key was not removed on error
		val, found := idx.Find("a")
		if !found {
			t.Fatal("key 'a' should still exist after a failed remove attempt")
		}
		if val != 123 {
			t.Errorf("value for key 'a' should still be 123, got %d", val) // Not sure about this one because maybe onRemove could have modified it before erroring out
		}

		// ensure locking on node was properly released by reattempting remove
		_, _, err = idx.Remove("a", func(_ string, currValue int) (err error) {
			if currValue != 123 {
				return fmt.Errorf("expected currValue %v but got %v", 123, currValue)
			}
			return nil
		})

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestConcurrentRemoves(t *testing.T) {
	idx := NewStringSkipList[int](18)

	iters := 100000
	const keyToRemove = "k"

	idx.Upsert(keyToRemove, func(key string, currValue int, exists bool) (newValue int, err error) {
		return 1, nil
	})

	var okChan = make(chan bool)
	for i := 0; i < iters; i++ {
		go func() {
			onRemove := func(key string, currValue int) (err error) {
				return nil
			}

			_, removed, err := idx.Remove(keyToRemove, onRemove)
			if err != nil {
				// pass, err will be caused by node not existing
			}
			okChan <- removed
		}()
	}

	numSuccesses := 0
	for i := 0; i < iters; i++ {
		ok := <-okChan
		if ok {
			numSuccesses++
		}
	}

	if numSuccesses != 1 {
		t.Fatalf("expected only one successful remove, but got %d", numSuccesses)
	}

	_, ok := idx.Find(keyToRemove)
	if ok {
		t.Fatalf("expected to not find key %v, but it was in the list", keyToRemove)
	}
}
