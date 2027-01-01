package importer

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCurrent(t *testing.T) {
	dir := t.TempDir()
	archive, db := filepath.Join(dir, "a.tgz"), filepath.Join(dir, "shows.db")
	old, recent := time.Now().Add(-time.Hour), time.Now()
	touch := func(path string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}

	touch(archive, old)
	if Current(db, archive) {
		t.Error("a missing database is not current")
	}
	touch(db, recent)
	if !Current(db, archive) {
		t.Error("a database newer than the archive is current")
	}
	touch(archive, recent.Add(time.Minute))
	if Current(db, archive) {
		t.Error("a database older than the archive is not current")
	}
}
