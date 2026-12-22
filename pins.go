package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const maxRecent = 5

// hostState is gossh's own memory of hosts, kept out of ~/.ssh/config.
type hostState struct {
	Pinned []string `json:"pinned"`
	Recent []string `json:"recent"` // most recent first
}

func statePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gossh", "state.json"), nil
}

// loadState never fails: a missing or broken file just means nothing pinned yet.
func loadState() hostState {
	var s hostState
	path, err := statePath()
	if err != nil {
		return s
	}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func saveState(s hostState) error {
	path, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0600)
}

// togglePin pins or unpins alias and reports whether it is now pinned.
func (s *hostState) togglePin(alias string) bool {
	if i := slices.Index(s.Pinned, alias); i >= 0 {
		s.Pinned = slices.Delete(s.Pinned, i, i+1)
		return false
	}
	s.Pinned = append(s.Pinned, alias)
	return true
}

// touch moves alias to the front of the recent list.
func (s *hostState) touch(alias string) {
	s.Recent = slices.DeleteFunc(s.Recent, func(a string) bool { return a == alias })
	s.Recent = append([]string{alias}, s.Recent...)
	if len(s.Recent) > maxRecent*2 { // a few spare so pinned ones don't push others out
		s.Recent = s.Recent[:maxRecent*2]
	}
}

func (s *hostState) rename(old, new string) {
	for _, l := range [][]string{s.Pinned, s.Recent} {
		for i, a := range l {
			if a == old {
				l[i] = new
			}
		}
	}
}

// recordUse remembers alias as recently used; failing to save is not worth bothering the user.
func recordUse(alias string) {
	s := loadState()
	s.touch(alias)
	saveState(s)
}

// --- list items ---

type sectionItem string

func (sectionItem) FilterValue() string { return "" } // headers never match a filter

type hostItem struct {
	SSHEntry
	pinned bool
}

// buildItems lays the hosts out as Pinned, Recent, then every other host.
func buildItems(entries []SSHEntry, s hostState) []list.Item {
	visible := hosts(entries)
	byAlias := map[string]SSHEntry{}
	for _, e := range visible {
		byAlias[e.Alias] = e
	}
	used := map[string]bool{}
	var pinned, recent, rest []list.Item
	for _, a := range s.Pinned {
		if e, ok := byAlias[a]; ok && !used[a] {
			pinned = append(pinned, hostItem{e, true})
			used[a] = true
		}
	}
	for _, a := range s.Recent {
		if e, ok := byAlias[a]; ok && !used[a] && len(recent) < maxRecent {
			recent = append(recent, hostItem{e, false})
			used[a] = true
		}
	}
	for _, e := range visible {
		if !used[e.Alias] {
			rest = append(rest, hostItem{e, false})
		}
	}

	var items []list.Item
	add := func(title string, section []list.Item) {
		if len(section) > 0 {
			items = append(items, sectionItem(fmt.Sprintf("%s (%d)", title, len(section))))
			items = append(items, section...)
		}
	}
	add("★ Pinned", pinned)
	add("◷ Recent", recent)
	if len(items) == 0 {
		return rest // no sections yet: a plain list
	}
	add("All servers", rest)
	return items
}

// selectAlias moves the cursor to alias, or off a section header if alias is gone.
func selectAlias(l *list.Model, alias string) {
	for i, it := range l.VisibleItems() {
		if h, ok := it.(hostItem); ok && h.Alias == alias {
			l.Select(i)
			return
		}
	}
	skipHeader(l, false)
}

// skipHeader keeps the cursor off section headers, moving in the direction it was going.
func skipHeader(l *list.Model, up bool) {
	if _, ok := l.SelectedItem().(sectionItem); !ok {
		return
	}
	if up && l.Index() > 0 {
		l.CursorUp()
	} else {
		l.CursorDown()
	}
}

// --- one-line rows that use the whole terminal width ---

var (
	sectionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7D56F4")).Bold(true)
	rowStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#DDDDDD"))
	rowDimStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#777777"))
	rowSelStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#5A3FC0")).Bold(true)
	pinMarkStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD75F"))
)

type hostDelegate struct{ aliasWidth int }

func newHostDelegate(entries []SSHEntry) hostDelegate {
	w := 8
	for _, e := range hosts(entries) {
		w = max(w, ansi.StringWidth(e.Alias))
	}
	return hostDelegate{aliasWidth: min(w, 32)}
}

func (hostDelegate) Height() int                         { return 1 }
func (hostDelegate) Spacing() int                        { return 0 }
func (hostDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d hostDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	width := m.Width()
	switch it := item.(type) {
	case sectionItem:
		fmt.Fprint(w, sectionStyle.Render(ansi.Truncate(string(it), width, "…")))
	case hostItem:
		mark := "  "
		if it.pinned {
			mark = "★ "
		}
		addr := it.HostName
		if it.User != "" {
			addr = it.User + "@" + addr
		}
		if it.Port != "" && it.Port != "22" {
			addr += ":" + it.Port
		}
		alias := ansi.Truncate(it.Alias, d.aliasWidth, "…")
		alias += fmt.Sprintf("%*s", d.aliasWidth-ansi.StringWidth(alias), "")
		key := ""
		if it.IdentityFile != "" {
			key = "  " + filepath.Base(it.IdentityFile)
		}

		if index == m.Index() {
			line := ansi.Truncate("› "+mark+alias+"  "+addr+key, width, "…")
			fmt.Fprint(w, rowSelStyle.Width(width).Render(line))
			return
		}
		line := "  " + pinMarkStyle.Render(mark) + rowStyle.Render(alias) + "  " + rowDimStyle.Render(addr+key)
		fmt.Fprint(w, ansi.Truncate(line, width, "…"))
	}
}
