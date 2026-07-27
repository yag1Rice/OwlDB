package skiplist

import (
	"context"
	"sync"
	"testing"
)

func TestConcurrentFindAndRemove(t *testing.T) {
	N := 10000
	idx := NewSkipList[int, int](16, 0, N+1)

	for i := 1; i <= N; i++ {
		idx.Upsert(i, func(key int, currValue int, exists bool) (newValue int, err error) {
			return i, nil
		})
	}

	var wg sync.WaitGroup
	var resChan = make(chan int, N)

	wg.Add(N * 2)
	for i := 1; i <= N; i++ {
		go func(key int) {
			defer wg.Done()
			onRemove := func(k, v int) error { return nil }
			_, removed, _ := idx.Remove(key, onRemove)
			if removed {
				resChan <- key
			}
		}(i)

		go func(key int) {
			defer wg.Done()
			idx.Find(key)
		}(i)
	}

	go func() {
		wg.Wait()
		close(resChan)
	}()

	results := make(map[int]struct{})
	for key := range resChan {
		results[key] = struct{}{}
	}

	if len(results) != N {
		t.Fatalf("expected %d successful removes, but got %d", N, len(results))
	}

	for i := 1; i <= N; i++ {
		if _, ok := results[i]; !ok {
			t.Fatalf("expected to find %d among the removed keys", i)
		}
	}
}

func TestConcurrentUpsertAndRemove(t *testing.T) {
	idx := NewStringSkipList[int](16)

	const key = "k"
	const numWorkers = 10000
	const opsPerWorker = 100

	var wg sync.WaitGroup
	wg.Add(numWorkers)

	for i := 0; i < numWorkers; i++ {
		id := i
		go func() {
			defer wg.Done()

			for j := 0; j < opsPerWorker; j++ {
				if id%2 == 0 {
					onUpsert := func(k string, currentVal int, exists bool) (newValue int, err error) {
						return currentVal + 1, nil
					}
					if _, err := idx.Upsert(key, onUpsert); err != nil {
						t.Errorf("Upsert returned an unexpected error: %v", err)
					}
				} else {
					onRemove := func(k string, currentVal int) (err error) {
						return nil
					}
					if _, _, err := idx.Remove(key, onRemove); err != nil {
						// pass, expected to get errors for key not found
					}
				}
			}
		}()
	}

	wg.Wait()

	finalValue, found := idx.Find(key)
	if found {
		if finalValue <= 0 {
			t.Fatalf("key '%s' was found, but its value is %d; expected a positive integer", key, finalValue)
		}
		t.Logf("success: key '%s' exists with final value: %d", key, finalValue)
	} else {
		t.Logf("success: key '%s' was removed.", key)
	}
}

func TestConcurrentAdjacentOperations(t *testing.T) {
	idx := NewSkipList[int, int](16, 0, 100)

	const key1 = 6
	const key2 = 7

	const numWorkers = 503
	const opsPerWorker = 101

	var wg sync.WaitGroup
	wg.Add(numWorkers)

	for i := 0; i < numWorkers; i++ {
		workerID := i
		go func() {
			defer wg.Done()

			for j := 0; j < opsPerWorker; j++ {
				switch (workerID + j) % 6 {
				case 0:
					// Upsert key1
					onUpsert := func(k, currentVal int, exists bool) (newValue int, err error) {
						return currentVal + 1, nil
					}
					if _, err := idx.Upsert(key1, onUpsert); err != nil {
						t.Errorf("Upsert(key1) returned an unexpected error: %v", err)
					}
				case 1:
					// Remove key1
					onRemove := func(k, currentVal int) error { return nil }
					idx.Remove(key1, onRemove) // errors are expected if key doesn't exist
				case 2:
					// Upsert key2
					onUpsert := func(k, currentVal int, exists bool) (newValue int, err error) {
						return currentVal + 1, nil
					}
					if _, err := idx.Upsert(key2, onUpsert); err != nil {
						t.Errorf("Upsert(key2) returned an unexpected error: %v", err)
					}
				case 3:
					// Remove key2
					onRemove := func(k, currentVal int) error { return nil }
					idx.Remove(key2, onRemove) // errors are expected if key doesn't exist
				}
			}
		}()
	}

	wg.Wait()

	iter, err := idx.Query(context.Background(), 0, 99)
	if err != nil {
		t.Fatalf("Query returned an error after contention: %v", err)
	}

	var finalOrdering []int
	finalState := make(map[int]int)
	iter(func(k int, v int) bool {
		finalState[k] = v
		finalOrdering = append(finalOrdering, k)
		return true
	})

	for i := 1; i < len(finalOrdering); i++ {
		if finalOrdering[i-1] >= finalOrdering[i] {
			t.Errorf("ordering of list was disrupted: %v", finalOrdering)
		}
	}
	if val, ok := finalState[key1]; ok && val <= 0 {
		t.Errorf("key %d exists but has an invalid value: %d", key1, val)
	}
	if val, ok := finalState[key2]; ok && val <= 0 {
		t.Errorf("key %d exists but has an invalid value: %d", key2, val)
	}

	t.Logf("success: final state of adjacent keys: %v", finalState)
}
