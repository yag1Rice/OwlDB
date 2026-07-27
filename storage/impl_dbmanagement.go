package storage

import (
	"fmt"
	"log/slog"
	"net/http"
)

// The `PutDatabase` function in the `Registry` type is used to create a new database entry in the
// storage system. Returns 201 if created; 400 if upsert fails.
func (r *Registry) PutDatabase(dbName string) (int, error) {
	// There may be a case where there is an error when trying to create a new database that isn't just "already exists"
	_, err := r.databases.Upsert(dbName, func(key string, currValue Collection, exists bool) (newValue Collection, err error) {
		if exists {
			slog.Error("Expected an error when creating a database that already exists", "dbName", dbName)
			return Collection{}, fmt.Errorf("unable to create %s: exists", key)
		}
		return NewCollection(dbName, r.documentFactory), nil
	})
	if err != nil {
		slog.Error("PutDatabase: Upsert failed", "dbName", dbName, "error", err)
		return http.StatusBadRequest, err
	}

	return http.StatusCreated, nil
}

// The `DeleteDatabase` function in the `Registry` type is used to delete a database entry from the
// storage system. Returns 204 if deleted; 404 if not found.
func (r *Registry) DeleteDatabase(name string) (int, error) {
	_, removed, err := r.databases.Remove(name, func(key string, currValue Collection) (err error) {
		r.sendDeleteEvent(name, []string{})
		return
	})
	if err != nil || !removed {
		// err may be non-nil if key is not in DBIndex or the onRemove call failed
		slog.Error(fmt.Sprintf("DeleteDatabase: deletion failed (likely because database %v not found)", name))
		return http.StatusNotFound, fmt.Errorf("not found")
	}

	return http.StatusNoContent, nil
}
