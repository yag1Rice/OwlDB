package storage

// patcherInterf is an interface for applying JSON patches
type patcherInterf interface {
	Apply(docBytes []byte, patchesBytes []byte) (marshaledDoc []byte, patchFailed bool, applyFailed bool, err error) // Apply applies JSON patches to a document and returns whether the patching succeeded or failed, the apply succeeded or failed, the updated document bytes, and any error encountered
}
