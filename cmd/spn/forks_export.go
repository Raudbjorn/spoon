package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	"github.com/svnbjrn/spoon/internal/tui"
)

type forkExport struct {
	format, path string
	file         *os.File
	parent       forge.ParentData
	rows         []tui.ScoredFork
}

// Stage beside the destination so an interrupted run preserves an earlier export.
func (e *forkExport) open() error {
	if info, err := os.Lstat(e.path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("export destination is not a regular file: %s", e.path)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(e.path), ".spoon-export-*")
	e.file = f
	return err
}

func (e *forkExport) cleanup() {
	if e.file != nil {
		e.file.Close()
		os.Remove(e.file.Name())
	}
}

func (e *forkExport) add(out io.Writer, auth forge.AuthInfo, r forksops.Result) error {
	sf := tui.ScoredFork{Fork: r.Fork, Heat: r.Heat, Rank: r.Rank,
		ComparisonUnavailable: r.ComparisonUnavailable, RelationshipInvalidated: r.RelationshipInvalidated}
	if r.Touching != nil {
		sf.Touching = touchingToJSON(*r.Touching)
	}
	if r.T2 != nil && r.T2.Performed {
		sf.T2 = r.T2
		sf.T2FilesUnfetched = r.T2FilesUnfetched
		sf.Enriched = !r.T2FilesUnfetched
	}
	if e.format == "ndjson" {
		return writeDataNDJSON(out, tui.BuildExportFork(&e.parent, auth, sf))
	}
	e.rows = append(e.rows, sf)
	return nil
}

func (e *forkExport) finish(ctx context.Context, out io.Writer, auth forge.AuthInfo, opts forksops.Options, total int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.format == "json" {
		data := tui.ScanExport(&e.parent, auth, e.rows, opts.Report, opts.RankReport, total)
		if err := writeDataJSON(out, data); err != nil {
			return err
		}
	}
	if e.file == nil {
		return nil
	}
	if err := e.file.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(e.file.Name(), e.path); err != nil {
		return err
	}
	e.file = nil
	return nil
}
