package skiplist

import (
	"errors"
	"testing"
)

func TestUpsert(t *testing.T) {
	t.Run("InsertNewValue", func(t *testing.T) {
		idx := NewStringSkipList[int](1000)

		updated, err := idx.Upsert("a", func(key string, currValue int, exists bool) (newValue int, err error) {
			if exists {
				t.Error("expected key to not exist")
			}
			if currValue != 0 {
				t.Errorf("expected current value to be zero value, got %d", currValue)
			}
			return 100, nil
		})

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated {
			t.Error("expected updated to be false for a new insert")
		}

		val, found := idx.Find("a")
		if !found {
			t.Fatal("expected to find key 'a'")
		}
		if val != 100 {
			t.Errorf("expected value to be 100, got %d", val)
		}
	})

	t.Run("UpdateExistingValue", func(t *testing.T) {
		idx := NewStringSkipList[int](1000)

		// Pre-populate the index
		_, _ = idx.Upsert("a", func(k string, v int, e bool) (int, error) { return 50, nil })

		updated, err := idx.Upsert("a", func(key string, currValue int, exists bool) (newValue int, err error) {
			if !exists {
				t.Error("expected key to exist")
			}
			if currValue != 50 {
				t.Errorf("expected current value to be 50, got %d", currValue)
			}
			return currValue + 1, nil
		})

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !updated {
			t.Error("expected updated to be true for an existing key")
		}

		val, found := idx.Find("a")
		if !found {
			t.Fatal("expected to find key 'a'")
		}
		if val != 51 {
			t.Errorf("expected value to be 51, got %d", val)
		}
	})

	t.Run("OnUpsertReturnsError_NonExistentKey", func(t *testing.T) {
		idx := NewStringSkipList[int](1000)

		_, err := idx.Upsert("a", func(key string, currValue int, exists bool) (newValue int, err error) {
			return 0, errors.New("callback error")
		})

		expectedErr := "encountered error on onUpsert: callback error"
		if err.Error() != expectedErr {
			t.Fatalf("expected error '%v', got '%v'", expectedErr, err)
		}

		// Ensure value was not inserted
		_, found := idx.Find("a")
		if found {
			t.Error("key 'a' should not have been inserted on error")
		}

		// ensure locking on node was properly released by reattempting upsert
		updated, err := idx.Upsert("a", func(key string, currValue int, exists bool) (newValue int, err error) {
			return 1, nil
		})

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated {
			t.Fatalf("expected to insert, not update")
		}
	})

	t.Run("OnUpsertReturnsError_ExistingKey", func(t *testing.T) {
		idx := NewStringSkipList[int](1000)

		_, err := idx.Upsert("a", func(key string, currValue int, exists bool) (newValue int, err error) {
			return 1, nil
		})

		_, err = idx.Upsert("a", func(key string, currValue int, exists bool) (newValue int, err error) {
			return 2, errors.New("callback error")
		})

		expectedErr := "encountered error on onUpsert: callback error"
		if err.Error() != expectedErr {
			t.Fatalf("expected error '%v', got '%v'", expectedErr, err)
		}

		// verify old value
		foundVal, found := idx.Find("a")
		if !found {
			t.Error("expected to find originally inserted key")
		}
		if foundVal != 1 {
			t.Fatalf("expected to find originally inserted value %v but got %v", 1, foundVal)
		}

		// ensure locking on node was properly released by reattempting upsert
		updated, err := idx.Upsert("a", func(key string, currValue int, exists bool) (newValue int, err error) {
			return 3, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !updated {
			t.Fatalf("expected to update, not insert")
		}

		foundVal, found = idx.Find("a")
		if !found {
			t.Error("expected to find originally inserted key")
		}
		if foundVal != 3 {
			t.Fatalf("expected to find updated value %v but got %v", 3, foundVal)
		}
	})
}

func TestConcurrentUpserts(t *testing.T) {
	idx := NewStringSkipList[int](16)
	iters := 100000
	const keyToUpsert = "k"

	var updatedChan = make(chan bool)

	for i := 0; i < iters; i++ {
		go func() {
			onUpsert := func(key string, currValue int, exists bool) (newValue int, err error) {
				if exists {
					return currValue + 1, nil
				}
				return 1, nil
			}

			updated, err := idx.Upsert(keyToUpsert, onUpsert)
			if err != nil {
				t.Errorf("Upsert returned an unexpected error: %v", err)
			}
			updatedChan <- updated
		}()
	}

	numInserts := 0
	numUpdates := 0
	for i := 0; i < iters; i++ {
		wasUpdate := <-updatedChan
		if wasUpdate {
			numUpdates++
		} else {
			numInserts++
		}
	}

	if numInserts != 1 {
		t.Fatalf("expected exactly one insert, but got %v", numInserts)
	}
	if numUpdates != iters-1 {
		t.Fatalf("expected %v updates, but got %v", iters-1, numUpdates)
	}

	if int(idx.timestamp.Load()) != iters {
		t.Fatalf("expected %v updates, but got %v", iters, int(idx.timestamp.Load()))
	}

	finalValue, ok := idx.Find(keyToUpsert)
	if !ok {
		t.Fatalf("expected to find key %v, but it was not in the list", keyToUpsert)
	}
	if finalValue != iters {
		t.Fatalf("expected final value to be %v, but got %v", iters, finalValue)
	}
}
