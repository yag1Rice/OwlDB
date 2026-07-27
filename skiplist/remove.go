package skiplist

import (
	"fmt"
	"log/slog"
)

// Remove removes a node with the given key from the SkipList.
// onRemove is called when the method is about to commit to removing the key
func (s *SkipList[K, V]) Remove(key K, onRemove func(key K, currValue V) (err error)) (removedValue V, removed bool, err error) {
	var zeroVal V

	var victim *node[K, V] = nil
	isMarked := false
	var topLevel int32 = -1

	for {
		levelFound, preds, succs := s.find(key)

		if levelFound != -1 {
			victim = succs[levelFound]
		}

		if !isMarked {
			if levelFound == -1 {
				// no matching node found
				slog.Error("no matching victim node found")
				return zeroVal, false, fmt.Errorf("no matching node found")
			}
			if !victim.fullyLinked.Load() {
				// victim not yet inserted
				slog.Error("victim node not yet inserted")
				return zeroVal, false, fmt.Errorf("victim node not yet inserted")
			}
			if victim.marked.Load() {
				// victim already being removed.
				slog.Error("victim already being removed")
				return zeroVal, false, fmt.Errorf("victim already being removed")
			}
			if victim.topLevel.Load() != levelFound {
				slog.Error(
					"victim not fully linked when found",
					slog.Int("victim.topLevel", int(victim.topLevel.Load())),
					slog.Int("levelFound", int(levelFound)),
				)
				return zeroVal, false, fmt.Errorf("not fully linked when found")
			}

			topLevel = victim.topLevel.Load()
			victim.mtx.Lock()

			if victim.marked.Load() {
				// victim marked by another remove call between mark check and locking
				victim.mtx.Unlock()
				slog.Error("victim marked by another remove call between mark check and locking")
				return zeroVal, false, fmt.Errorf("victim already being removed")
			}

			err := onRemove(key, victim.value)
			if err != nil {
				victim.mtx.Unlock()
				slog.Error("encountered error on onRemove", slog.String("err", err.Error()))
				return zeroVal, false, fmt.Errorf("encountered error on onRemove: %v", err)
			}

			victim.marked.Store(true)
			isMarked = true
			removedValue = victim.value // the value that is going to be removed
			s.timestamp.Add(1)
		}

		highestLocked := -1
		valid := true
		for l := 0; valid && l <= int(topLevel); l++ {
			pred := preds[l]
			if l == 0 || pred != preds[l-1] {
				pred.mtx.Lock()
			}
			highestLocked = l

			successor := pred.next[l].Load() == victim
			valid = !pred.marked.Load() && successor
		}

		if !valid {
			for l := highestLocked; l >= 0; l-- {
				pred := preds[l]
				if l == 0 || pred != preds[l-1] {
					pred.mtx.Unlock()
				}
			}
			continue
		}

		for l := topLevel; l >= 0; l-- {
			preds[l].next[l].Store(victim.next[l].Load())
		}

		victim.mtx.Unlock()
		for l := highestLocked; l >= 0; l-- {
			pred := preds[l]
			if l == 0 || pred != preds[l-1] {
				pred.mtx.Unlock()
			}
		}

		return removedValue, true, nil
	}
}
