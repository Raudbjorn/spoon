package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/svnbjrn/spoon/internal/export"
	"github.com/svnbjrn/spoon/internal/forge"
)

// Export types are defined in internal/export. Aliased here for backward
// compatibility with existing tui callers.
type (
	ExportData      = export.ExportData
	ExportParent    = export.ExportParent
	ExportFork      = export.ExportFork
	ExportLoneWolf  = export.ExportLoneWolf
	ExportHeat      = export.ExportHeat
	ExportComponent = export.ExportComponent
	ExportDiv       = export.ExportDiv
)

type exportDoneMsg struct {
	path string
	err  error
}

// defaultExportPath returns a default filename for the export.
func (m *Model) defaultExportPath() string {
	if m.parent == nil {
		return "spoon-export.json"
	}
	repoName := strings.ReplaceAll(m.parent.FullName, "/", "-")
	return fmt.Sprintf("spoon-export-%s-%s.json",
		repoName, time.Now().Format("2006-01-02"))
}

// promptExportMarked stages marked forks and shows the path prompt.
func (m *Model) promptExportMarked() tea.Cmd {
	if m.parent == nil {
		return nil
	}

	var toExport []ScoredFork
	for _, f := range m.forks {
		if f.Marked {
			toExport = append(toExport, f)
		}
	}
	if len(toExport) == 0 {
		m.errMsg = "No forks marked — use Space to mark, then e to export"
		m.errMsgTime = time.Now()
		return nil
	}

	m.exportForks = toExport
	m.exportPath = m.defaultExportPath()
	m.view = viewExportPath
	return nil
}

// promptExportAll stages all forks and shows the path prompt.
func (m *Model) promptExportAll() tea.Cmd {
	if m.parent == nil || len(m.forks) == 0 {
		return nil
	}

	toExport := make([]ScoredFork, len(m.forks))
	copy(toExport, m.forks)
	m.exportForks = toExport
	m.exportPath = m.defaultExportPath()
	m.view = viewExportPath
	return nil
}

// handleExportPathKey handles input in the export path prompt.
func (m *Model) handleExportPathKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter":
		path := strings.TrimSpace(m.exportPath)
		if path == "" {
			m.view = viewTable
			return m, nil
		}
		cmd := m.doExport(m.exportForks, path)
		m.exportForks = nil
		m.view = viewTable
		return m, cmd
	case "esc":
		m.exportForks = nil
		m.view = viewTable
	case "backspace":
		if len(m.exportPath) > 0 {
			m.exportPath = m.exportPath[:len(m.exportPath)-1]
		}
	case "ctrl+u":
		m.exportPath = ""
	default:
		if len(key) == 1 {
			m.exportPath += key
		}
	}
	return m, nil
}

// viewExportPath renders the export path prompt.
func (m Model) viewExportPath() string {
	var b strings.Builder
	b.WriteString("\n")
	count := len(m.exportForks)
	b.WriteString(fmt.Sprintf("  Exporting %d fork(s) to JSON\n\n", count))
	b.WriteString("  Save to: " + m.exportPath + "█\n\n")
	b.WriteString("  " + helpStyle.Render("Enter confirm  Esc cancel  Ctrl+U clear") + "\n")
	return b.String()
}

func (m *Model) doExport(toExport []ScoredFork, filename string) tea.Cmd {
	parent := m.parent
	auth := m.auth
	return func() tea.Msg {
		data := ExportData{
			Parent: ExportParent{
				FullName:      parent.FullName,
				URL:           parent.URL,
				Stars:         parent.Stars,
				DefaultBranch: parent.DefaultBranch,
			},
			ExportedAt: time.Now().UTC().Format(time.RFC3339),
		}

		for _, sf := range toExport {
			compareURL := forge.CompareURL(auth.Provider, auth.Host,
				parent.FullName, parent.DefaultBranch, sf.Fork.Owner, sf.Fork.DefaultBranch)
			ef := export.BuildExportFork(sf.Fork, sf.T2, sf.Heat, sf.Enriched, compareURL, parent)
			if sf.Enriched {
				data.EnrichedCount++
			}
			data.Forks = append(data.Forks, ef)
		}

		data.TotalCount = len(data.Forks)
		data.Degraded = data.EnrichedCount < data.TotalCount

		jsonData, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return exportDoneMsg{err: err}
		}

		err = os.WriteFile(filename, jsonData, 0644)
		return exportDoneMsg{path: filename, err: err}
	}
}
