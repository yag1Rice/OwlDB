package skiplist

// Find takes a key of type K and queries the SkipList
// the method returns a bool found that represents if the key exists
// and the foundValue of type V if the key exists, but unspecified otherwise
func (s *SkipList[K, V]) Find(key K) (foundValue V, found bool) {
	levelFound, _, succs := s.find(key)

	if levelFound == -1 {
		var zeroVal V
		return zeroVal, false
	}

	foundNode := succs[levelFound]
	isValid := foundNode.fullyLinked.Load() && !foundNode.marked.Load()
	if !isValid {
		var zeroVal V
		return zeroVal, false
	}

	return foundNode.value, true
}

// find locates a key of type K from the SkipList
// if the key is not located, foundLevel will be -1 and preds and succs should be ignored
// otherwise, a slice of predecessor and successor nodes of the queried key will be provided
func (s *SkipList[K, V]) find(key K) (foundLevel int32, preds []*node[K, V], succs []*node[K, V]) {
	preds = make([]*node[K, V], s.maxLevel+1) // levels are 0-indexed
	succs = make([]*node[K, V], s.maxLevel+1)
	foundLevel = -1

	// traverse top-down
	pred := s.head
	level := s.maxLevel
	for level >= 0 {
		curr := pred.next[level].Load()

		for key > curr.key {
			pred = curr
			curr = pred.next[level].Load()
		}

		if foundLevel == -1 && key == curr.key {
			foundLevel = level
		}

		preds[level] = pred
		succs[level] = curr
		level--
	}

	return foundLevel, preds, succs
}
