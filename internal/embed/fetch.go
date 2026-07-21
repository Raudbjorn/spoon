package embed

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// fastEmbedArchiveURL is the upstream location fastembed-go would fetch
	// from. We fetch it ourselves so the archive is extracted under our own
	// containment and size checks rather than the library's unchecked untar.
	fastEmbedArchiveURL = "https://storage.googleapis.com/qdrant-fastembed/%s.tar.gz"

	// fastEmbedMaxBytes caps the decompressed model. BGE-small is ~130 MB; the
	// cap exists to stop a decompression bomb, not to be a tight fit.
	fastEmbedMaxBytes = 512 << 20

	fastEmbedDownloadTimeout = 10 * time.Minute
)

// ErrFastEmbedModelMissing signals that the model is not provisioned. It is
// returned instead of downloading inline, so an ordinary `spn` run never
// fetches and unpacks a remote archive as a side effect.
var ErrFastEmbedModelMissing = errors.New("fastembed model is not downloaded; run 'spoon setup' to provision it")

// FastEmbedModelPresent reports whether the model directory fastembed-go looks
// for already exists, in which case the library takes its cache-hit path and
// never reaches its own download/extract code.
func FastEmbedModelPresent(cacheDir, model string) bool {
	info, err := os.Stat(filepath.Join(cacheDir, model))
	return err == nil && info.IsDir()
}

// EnsureFastEmbedModel downloads and extracts the model into cacheDir when it
// is not already present. Extraction is containment- and size-checked; see
// safeExtractTarGz.
func EnsureFastEmbedModel(ctx context.Context, cacheDir, model string) error {
	if FastEmbedModelPresent(cacheDir, model) {
		return nil
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return fmt.Errorf("create model cache %s: %w", cacheDir, err)
	}

	ctx, cancel := context.WithTimeout(ctx, fastEmbedDownloadTimeout)
	defer cancel()

	url := fmt.Sprintf(fastEmbedArchiveURL, model)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}

	// Extract into a staging directory and rename into place, so an
	// interrupted download cannot leave a half-populated model directory that
	// FastEmbedModelPresent would then treat as usable.
	staging, err := os.MkdirTemp(cacheDir, ".staging-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	if err := safeExtractTarGz(resp.Body, staging, fastEmbedMaxBytes); err != nil {
		return fmt.Errorf("extract %s: %w", url, err)
	}
	// The archive contains a single top-level directory named after the model.
	extracted := filepath.Join(staging, model)
	if _, err := os.Stat(extracted); err != nil {
		return fmt.Errorf("archive %s did not contain %q", url, model)
	}
	if err := os.Rename(extracted, filepath.Join(cacheDir, model)); err != nil {
		return fmt.Errorf("install model: %w", err)
	}
	return nil
}

// safeExtractTarGz extracts a gzipped tar from r into dir. Every entry must
// resolve inside dir, only regular files and directories are accepted, and no
// more than maxBytes are written in total.
//
// The vendored fastembed-go untar does none of this: it joins the entry name
// onto the destination with no containment check, which lets an archive write
// anywhere the process can (Zip Slip), and it copies without a size cap.
func safeExtractTarGz(r io.Reader, dir string, maxBytes int64) error {
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	var written int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}

		target, err := containedPath(root, header.Name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			remaining := maxBytes - written
			if remaining <= 0 {
				return fmt.Errorf("archive exceeds the %d byte limit", maxBytes)
			}
			n, err := copyFile(target, tr, remaining)
			written += n
			if err != nil {
				return err
			}
			if written >= maxBytes {
				return fmt.Errorf("archive exceeds the %d byte limit", maxBytes)
			}
		default:
			// Symlinks and hard links can redirect a later write out of the
			// tree, and devices/FIFOs have no business in a model archive.
			return fmt.Errorf("archive entry %q has unsupported type %d", header.Name, header.Typeflag)
		}
	}
}

// containedPath resolves name against root and fails if the result would land
// outside it.
func containedPath(root, name string) (string, error) {
	if filepath.IsAbs(name) || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("archive entry %q is an absolute path", name)
	}
	target := filepath.Join(root, name)
	// filepath.Join already cleans, so a contained entry keeps the root prefix
	// and a traversing one does not.
	if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("archive entry %q escapes the destination directory", name)
	}
	return target, nil
}

func copyFile(target string, src io.Reader, limit int64) (int64, error) {
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(src, limit))
	if err != nil {
		return n, err
	}
	return n, nil
}
