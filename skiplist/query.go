package skiplist

import (
	"context"
	"fmt"
	"iter"
	"log/slog"
)

// Query returns an iterator for a key range [start, end], providing a lock-free snapshot of the skiplist
// The operation is optimistic and may retry the entire scan if the list is modified concurrently during traversal
func (s *SkipList[K, V]) Query(ctx context.Context, start K, end K) (iter.Seq2[K, V], error) {
	// resultItem is a pair struct that holds keys and values together
	// while we iterate over the skiplist, but before we are able to return to the iterator.
	type resultItem struct {
		key K // This holds the key value for the result item
		val V // This holds the value for the result item
	}

	return func(yield func(K, V) bool) {
		for {
			select {
			case <-ctx.Done():
				slog.Info(fmt.Sprintf("query context cancelled for request Query(%v, %v)", start, end))
				return
			default:
			}

			initTimestamp := s.timestamp.Load()

			pred := s.head
			for l := s.maxLevel; l >= 0; l-- {
				curr := pred.next[l].Load()

				for curr.key < start {
					pred = curr
					curr = pred.next[l].Load()
				}
			}

			x := pred.next[0].Load()

			var results []resultItem
			for x != nil && x.key <= end {
				select {
				case <-ctx.Done():
					slog.Info(fmt.Sprintf("query context cancelled for request Query(%v, %v)", start, end))
					return
				default:
				}

				if x.fullyLinked.Load() && !x.marked.Load() {
					results = append(results, resultItem{key: x.key, val: x.value})
				}

				x = x.next[0].Load()
			}

			// we compare the final timestamp. if valid, we start the iteration over results.
			// otherwise, the loop continues and we try to traverse the list again.
			finalTimestamp := s.timestamp.Load()
			if initTimestamp == finalTimestamp {
				for _, item := range results {
					if !yield(item.key, item.val) {
						return
					}
				}
				return
			}
		}
	}, nil
}
