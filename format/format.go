// Package format marks which layout a search database has, so that new code is not run against a
// database built for older code.
package format

import (
	"database/sql"
	"fmt"
	"os"

	_ "modernc.org/sqlite"
)

// Version is the layout this code builds and reads. Raise it whenever the importer changes what
// it writes: the tables, the index, or which shows are kept and in what order. Databases from
// before versions were recorded read as 0.
const Version = 1

// Mark records Version in db.
func Mark(db *sql.DB) error {
	_, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", Version))
	return err
}

// Check returns an error unless db was built with this Version.
func Check(db *sql.DB) error {
	var got int
	if err := db.QueryRow("PRAGMA user_version").Scan(&got); err != nil {
		return fmt.Errorf("read database format: %w", err)
	}
	if got != Version {
		return fmt.Errorf("database has format %d but this version needs %d; run the importer to rebuild it", got, Version)
	}
	return nil
}

// CheckFile is Check for the database at path.
func CheckFile(path string) error {
	// Opening a missing file would create it.
	if _, err := os.Stat(path); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	return Check(db)
}
