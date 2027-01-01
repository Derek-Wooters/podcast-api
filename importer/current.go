package importer

import (
	"os"

	"podcast_api/format"
)

// Current reports whether the database at dbPath has the format this code needs and was built
// after the archive last changed.
func Current(dbPath, archivePath string) bool {
	db, err := os.Stat(dbPath)
	if err != nil {
		return false
	}
	archive, err := os.Stat(archivePath)
	return err == nil && db.ModTime().After(archive.ModTime()) && format.CheckFile(dbPath) == nil
}
