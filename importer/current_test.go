package importer

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"podcast_api/format"
)

func setVersion(t *testing.T, path string, version int) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		t.Fatal(err)
	}
}

func TestCurrent(t *testing.T) {
	dir := t.TempDir()
	archive, db := filepath.Join(dir, "a.tgz"), filepath.Join(dir, "shows.db")
	old, recent := time.Now().Add(-time.Hour), time.Now()
	touch := func(path string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if path == db {
			setVersion(t, db, format.Version)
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
	setVersion(t, db, format.Version-1)
	if err := os.Chtimes(db, recent, recent); err != nil {
		t.Fatal(err)
	}
	if Current(db, archive) {
		t.Error("a database in an older format is not current")
	}
	touch(db, recent)
	touch(archive, recent.Add(time.Minute))
	if Current(db, archive) {
		t.Error("a database older than the archive is not current")
	}
}
