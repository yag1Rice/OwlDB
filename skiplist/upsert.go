package skiplist

import (
	"fmt"
	"log/slog"
)

// Upsert updates or inserts a node with the given key from the SkipList.
// onUpsert is called when the method is about to commit to inserting or updating the key
func (s *SkipList[K, V]) Upsert(key K, onUpsert func(key K, currValue V, exists bool) (newValue V, err error)) (updated bool, err error) {
	topLevel := s.chooseInsertLevel()

	for {
		levelFound, preds, succs := s.find(key)
		if levelFound != -1 {
			foundNode := succs[levelFound]
			if foundNode.marked.Load() {
				// node is in the process of removal
				continue
			}

			for !foundNode.fullyLinked.Load() {
				// wait for (other) insert to complete
			}

			foundNode.mtx.Lock()
			newVal, err := onUpsert(key, foundNode.value, true)
			if err != nil {
				foundNode.mtx.Unlock()

				slog.Error("encountered error on onUpsert", slog.String("err", err.Error()))
				return false, fmt.Errorf("encountered error on onUpsert: %v", err)
			}

			foundNode.value = newVal
			s.timestamp.Add(1)
			foundNode.mtx.Unlock()

			return true, nil
		}

		// try to lock predecessors, bottom-up
		var highestLocked int32 = -1
		valid := true
		var level int32 = 0
		for valid && level <= topLevel {
			pred := preds[level]
			if level == 0 || pred != preds[level-1] {
				pred.mtx.Lock()
			}
			highestLocked = level

			unmarked := !pred.marked.Load() && !succs[level].marked.Load()
			connected := pred.next[level].Load() == succs[level]
			valid = unmarked && connected

			level++
		}

		// if there are changes in predecessors/successors, unlock and retry
		if !valid {
			for l := highestLocked; l >= 0; l-- {
				pred := preds[l]
				if l == 0 || pred != preds[l-1] {
					pred.mtx.Unlock()
				}
			}
			continue
		}

		var zeroVal V
		newValue, err := onUpsert(key, zeroVal, false)
		if err != nil {
			for l := highestLocked; l >= 0; l-- {
				pred := preds[l]
				if l == 0 || pred != preds[l-1] {
					pred.mtx.Unlock()
				}
			}

			slog.Error("encountered error on onUpsert", slog.String("err", err.Error()))
			return false, fmt.Errorf("encountered error on onUpsert: %v", err)
		}
		newNode := newNode(key, newValue, topLevel)

		// link to successors
		for l := 0; l <= int(topLevel); l++ {
			newNode.next[l].Store(succs[l])
		}

		// add to skiplist, bottom-up
		for l := 0; l <= int(topLevel); l++ {
			preds[l].next[l].Store(newNode)
		}
		newNode.fullyLinked.Store(true)

		s.timestamp.Add(1)

		// release locks
		for l := highestLocked; l >= 0; l-- {
			pred := preds[l]
			if l == 0 || pred != preds[l-1] {
				pred.mtx.Unlock()
			}
		}

		return false, nil
	}
}

// chooseInsertLevel determines the highest level a new node will be inserted into
// the level is chosen probabilistically, from the range [0, s.maxLevel] so that the SkipList remains balanced
func (s *SkipList[K, V]) chooseInsertLevel() (level int32) {
	// the probability that a node appears in level k is p^k
	const p = 0.5

	s.randMtx.Lock()
	defer s.randMtx.Unlock()

	level = 0
	for level < s.maxLevel && s.randSource.Float64() < p {
		level++
	}
	return level
}
