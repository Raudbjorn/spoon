package embed

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tarEntry struct {
	name     string
	body     string
	typeflag byte
	linkname string
}

func buildTarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		flag := e.typeflag
		if flag == 0 {
			flag = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.name, Mode: 0o600, Size: int64(len(e.body)), Typeflag: flag, Linkname: e.linkname}
		if flag != tar.TypeReg {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if flag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A path-traversing entry must be refused outright, not written outside the
// destination.
func TestSafeExtractRejectsTraversalEntry(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "model")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	archive := buildTarGz(t, []tarEntry{{name: "../escaped.txt", body: "pwned"}})

	err := safeExtractTarGz(bytes.NewReader(archive), dest, 1<<20)
	if err == nil {
		t.Fatal("extraction of a traversing entry must fail")
	}
	if !strings.Contains(err.Error(), "escapes") {
		t.Errorf("error should name the containment failure, got: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "escaped.txt")); statErr == nil {
		t.Fatal("entry was written outside the destination directory")
	}
}

// An absolute path must be refused the same way.
func TestSafeExtractRejectsAbsoluteEntry(t *testing.T) {
	dest := t.TempDir()
	archive := buildTarGz(t, []tarEntry{{name: "/etc/spoon-probe", body: "x"}})

	if err := safeExtractTarGz(bytes.NewReader(archive), dest, 1<<20); err == nil {
		t.Fatal("extraction of an absolute-path entry must fail")
	}
}

// Symlinks can redirect later writes out of the tree, so refuse them.
func TestSafeExtractRejectsSymlinkEntry(t *testing.T) {
	dest := t.TempDir()
	archive := buildTarGz(t, []tarEntry{{name: "link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"}})

	if err := safeExtractTarGz(bytes.NewReader(archive), dest, 1<<20); err == nil {
		t.Fatal("extraction of a symlink entry must fail")
	}
}

// A decompression bomb must be stopped by the byte cap.
func TestSafeExtractEnforcesSizeCap(t *testing.T) {
	dest := t.TempDir()
	archive := buildTarGz(t, []tarEntry{{name: "big.bin", body: strings.Repeat("a", 4096)}})

	if err := safeExtractTarGz(bytes.NewReader(archive), dest, 1024); err == nil {
		t.Fatal("extraction past the byte cap must fail")
	}
}

// The ordinary case still works.
func TestSafeExtractWritesNestedFiles(t *testing.T) {
	dest := t.TempDir()
	archive := buildTarGz(t, []tarEntry{
		{name: "sub", typeflag: tar.TypeDir},
		{name: "sub/model.onnx", body: "weights"},
	})

	if err := safeExtractTarGz(bytes.NewReader(archive), dest, 1<<20); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "sub", "model.onnx"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "weights" {
		t.Fatalf("content = %q", got)
	}
}
