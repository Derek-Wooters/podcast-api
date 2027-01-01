package importer

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
)

const (
	// DumpURL is Podcast Index's public database download.
	DumpURL = "https://public.podcastindex.org/podcastindex_feeds.db.tgz"

	// Podcast Index refuses default and library user agents.
	userAgent = "podcast-api/0.1"
	dumpName  = "podcastindex_feeds.db"
)

// Download saves url to dest, skipping the transfer if the server says dest is still current.
func Download(ctx context.Context, client *http.Client, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	etagPath := dest + ".etag"
	if _, err := os.Stat(dest); err == nil {
		if etag, err := os.ReadFile(etagPath); err == nil {
			req.Header.Set("If-None-Match", string(etag))
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		return nil
	case http.StatusOK:
	default:
		return fmt.Errorf("download: server returned %s", resp.Status)
	}

	// Drop the old tag first so a crash cannot pair it with a new file.
	if err := os.Remove(etagPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove old etag: %w", err)
	}
	if err := writeFile(dest, resp.Body); err != nil {
		return fmt.Errorf("save download: %w", err)
	}
	if etag := resp.Header.Get("ETag"); etag != "" {
		if err := os.WriteFile(etagPath, []byte(etag), 0o644); err != nil {
			return fmt.Errorf("save etag: %w", err)
		}
	}
	return nil
}

// Extract unpacks the database from the gzipped tar at src into dest.
func Extract(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("read archive: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("archive has no %s", dumpName)
		}
		if err != nil {
			return fmt.Errorf("read archive: %w", err)
		}
		if h.Typeflag != tar.TypeReg || path.Base(h.Name) != dumpName {
			continue
		}
		// gzip only verifies its checksum at the end of the stream, so read all of it
		// before the file is moved into place.
		if err := writeFile(dest, &verified{entry: tr, stream: gz}); err != nil {
			return fmt.Errorf("unpack: %w", err)
		}
		return nil
	}
}

type verified struct {
	entry, stream io.Reader
}

func (v *verified) Read(p []byte) (int, error) {
	n, err := v.entry.Read(p)
	if errors.Is(err, io.EOF) {
		if _, drainErr := io.Copy(io.Discard, v.stream); drainErr != nil {
			return n, fmt.Errorf("verify archive: %w", drainErr)
		}
	}
	return n, err
}

// writeFile writes r to dest through a temporary file, so dest is never left half written.
func writeFile(dest string, r io.Reader) error {
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp) // no-op once renamed
	defer f.Close()

	if _, err := io.Copy(f, r); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}
