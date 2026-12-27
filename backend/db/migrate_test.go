package db_test

import (
	"testing"

	"nestiq/backend/db"
	"nestiq/backend/internal/testdb"
)

// testdb has already migrated this database, as an earlier deploy would have.
func TestMigrateAgainDoesNothing(t *testing.T) {
	applied, err := db.Migrate(t.Context(), testdb.New(t))
	if err != nil || applied != 0 {
		t.Errorf("applied %d, %v", applied, err)
	}
}
