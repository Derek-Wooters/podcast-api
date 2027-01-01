package importer

import "os"

// Current reports whether the database at dbPath was built after the archive last changed.
func Current(dbPath, archivePath string) bool {
	db, err := os.Stat(dbPath)
	if err != nil {
		return false
	}
	archive, err := os.Stat(archivePath)
	return err == nil && db.ModTime().After(archive.ModTime())
}
