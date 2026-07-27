package skiplist

import (
	"cmp"
	"context"
	"iter"
	"math/rand"
	"sync"
	"testing"
	"time"
	"unicode"
)

func TestQuery(t *testing.T) {
	idx := NewStringSkipList[string](1000)

	data := [][2]string{
		{"5", "five"},
		{"1", "one"},
		{"3", "three"},
		{"7", "seven"},
		{"2", "two"},
		{string(unicode.MaxRune), "last"},
	}

	for _, kv := range data {
		_, err := idx.Upsert(kv[0], func(key string, currValue string, exists bool) (string, error) {
			if exists {
				return currValue, nil
			}
			return kv[1], nil
		})
		if err != nil {
			t.Fatalf("Upsert failed for key %v: %v", kv[0], err)
		}
	}

	t.Run("TestQuery", func(t *testing.T) {
		ctx := context.Background()

		itr, err := idx.Query(ctx, "2", "5")
		if err != nil {
			t.Fatalf("Query returned error: %v", err)
		}

		expectedKeys := []string{"2", "3", "5"}
		expectedValues := []string{"two", "three", "five"}
		verifyQueryIterator[string, string](itr, expectedKeys, expectedValues, t)
	})

	t.Run("TestPointBoundsQuery", func(t *testing.T) {
		ctx := context.Background()

		itr, err := idx.Query(ctx, "3", "3")
		if err != nil {
			t.Fatalf("Query returned error: %v", err)
		}

		expectedKeys := []string{"3"}
		expectedValues := []string{"three"}
		verifyQueryIterator[string, string](itr, expectedKeys, expectedValues, t)
	})

	t.Run("TestNonexistentPointBoundQuery", func(t *testing.T) {
		ctx := context.Background()

		itr, err := idx.Query(ctx, "4", "4")
		if err != nil {
			t.Fatalf("Query returned error: %v", err)
		}

		verifyQueryIterator[string, string](itr, []string{}, []string{}, t)
	})

	t.Run("TestQueryBounds", func(t *testing.T) {
		ctx := context.Background()

		itr, err := idx.Query(ctx, "3", "3")
		if err != nil {
			t.Fatalf("Query returned error: %v", err)
		}

		expectedKeys := []string{"3"}
		expectedValues := []string{"three"}
		verifyQueryIterator[string, string](itr, expectedKeys, expectedValues, t)
	})

	t.Run("TestQueryBadBounds", func(t *testing.T) {
		ctx := context.Background()

		itr, err := idx.Query(ctx, "3", "2")
		if err != nil {
			t.Fatalf("Query returned error: %v", err)
		}
		verifyQueryIterator[string, string](itr, []string{}, []string{}, t)
	})

	t.Run("TestQueryExtremeBounds", func(t *testing.T) {
		ctx := context.Background()

		itr, err := idx.Query(ctx, "", string(unicode.MaxRune))
		if err != nil {
			t.Fatalf("Query returned error: %v", err)
		}

		expectedKeys := []string{"1", "2", "3", "5", "7", string(unicode.MaxRune)}
		expectedValues := []string{"one", "two", "three", "five", "seven", "last"}
		verifyQueryIterator[string, string](itr, expectedKeys, expectedValues, t)
	})

	t.Run("TestQueryCancelledImmediately", func(t *testing.T) {
		cancelCtx, cancel := context.WithCancel(context.Background())
		cancel()

		itr, err := idx.Query(cancelCtx, "0", "10")
		if err != nil {
			t.Fatalf("Unexpected error on Query with canceled context: %v", err)
		}

		var keys []string
		var values []string
		itr(func(k string, v string) bool {
			keys = append(keys, k)
			values = append(values, v)
			return true
		})

		if len(values) > 0 {
			t.Errorf("Cancelled Query immediately but found %v values", len(values))
		}
	})
}

func TestConcurrentQuery(t *testing.T) {
	N := 100
	idx := NewSkipList[int, int](16, 0, N+1)
	for i := 0; i < N; i++ {
		idx.Upsert(i, func(key int, currValue int, exists bool) (newValue int, err error) {
			return i, nil
		})
	}

	const queryRangeStart = 20
	const queryRangeEnd = 80
	const numRead = 500
	const numWrite = 500

	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	wg.Add(numRead)
	for i := 0; i < numRead; i++ {
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				default:
					itr, err := idx.Query(context.Background(), queryRangeStart, queryRangeEnd)
					if err != nil {
						t.Errorf("unexpected error: %v", err)
						return
					}

					lastKey := queryRangeStart - 1
					validSnapshot := true
					itr(func(k, v int) bool {
						if k < lastKey {
							t.Errorf("bad ordering: key %d appeared after %d", k, lastKey)
							validSnapshot = false
						}
						lastKey = k
						return validSnapshot
					})
				}
			}
		}()
	}

	wg.Add(numWrite)
	for i := 0; i < numWrite; i++ {
		go func() {
			defer wg.Done()
			r := rand.New(rand.NewSource(time.Now().UnixNano()))
			for {
				select {
				case <-ctx.Done():
					return
				default:
					keyToModify := r.Intn(queryRangeEnd-queryRangeStart+1) + queryRangeStart

					if r.Intn(2) == 0 {
						idx.Upsert(keyToModify, func(key int, currValue int, exists bool) (newValue int, err error) {
							return currValue + 1, nil
						})
					} else {
						idx.Remove(keyToModify, func(key int, currValue int) (err error) {
							return nil
						})
					}
				}
			}
		}()
	}

	wg.Wait()
}

func TestLargeQueryCancellation(t *testing.T) {
	const N = 1000000
	idx := NewSkipList[int, int](16, 0, N+1)
	for i := 0; i < N; i++ {
		idx.Upsert(i, func(key, currValue int, exists bool) (int, error) {
			return i, nil
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	itr, err := idx.Query(ctx, 0, N)
	if err != nil {
		t.Fatalf("unexpected error on cancelled context: %v", err)
	}

	var itemsFound int
	itr(func(k, v int) bool {
		itemsFound++
		return true
	})

	if itemsFound > 0 {
		t.Errorf("Query should have no items on a pre-cancelled context, but found %d", itemsFound)
	}
}

func verifyQueryIterator[K cmp.Ordered, V cmp.Ordered](iter iter.Seq2[K, V], expectedKeys []K, expectedVals []V, t *testing.T) {
	var keys []K
	var values []V
	iter(func(k K, v V) bool {
		keys = append(keys, k)
		values = append(values, v)
		return true
	})

	if len(keys) != len(expectedKeys) {
		t.Errorf("Expected %d results, got %d", len(expectedKeys), len(keys))
	}

	for i := range keys {
		if keys[i] != expectedKeys[i] || values[i] != expectedVals[i] {
			t.Errorf("At index %d: expected (%v, %v), got (%v, %v)",
				i, expectedKeys[i], expectedVals[i], keys[i], values[i])
		}
	}
}
