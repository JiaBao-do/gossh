package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

const (
	maxRecent   = 4 // one row of cards
	maxForwards = 5 // saved port forwards per host
)

// hostState is gossh's own memory of hosts, kept out of ~/.ssh/config.
type hostState struct {
	Pinned []string `json:"pinned"`
	Recent []string `json:"recent"` // most recent first
	// Forwards maps a host alias to the forward specs used through it, most recent first.
	Forwards map[string][]string `json:"forwards,omitempty"`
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

// rememberForward moves spec to the front of alias's saved forwards.
func (s *hostState) rememberForward(alias, spec string) {
	if s.Forwards == nil {
		s.Forwards = map[string][]string{}
	}
	l := slices.DeleteFunc(s.Forwards[alias], func(x string) bool { return x == spec })
	l = append([]string{spec}, l...)
	if len(l) > maxForwards {
		l = l[:maxForwards]
	}
	s.Forwards[alias] = l
}

func (s *hostState) rename(old, new string) {
	if f, ok := s.Forwards[old]; ok {
		delete(s.Forwards, old)
		s.Forwards[new] = f
	}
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

// --- sections ---

type hostItem struct {
	SSHEntry
	pinned bool
}

type section struct {
	title string
	empty string // shown when the section has no hosts
	hosts []hostItem
}

// buildSections lays the hosts out as Pinned (always shown), Recent (if any), then all hosts.
func buildSections(entries []SSHEntry, s hostState) []section {
	visible := hosts(entries)
	byAlias := map[string]SSHEntry{}
	for _, e := range visible {
		byAlias[e.Alias] = e
	}
	isPinned := map[string]bool{}
	var pinned, recent, all []hostItem
	for _, a := range s.Pinned {
		if e, ok := byAlias[a]; ok && !isPinned[a] {
			pinned = append(pinned, hostItem{e, true})
			isPinned[a] = true
		}
	}
	for _, a := range s.Recent {
		if e, ok := byAlias[a]; ok && !isPinned[a] && len(recent) < maxRecent {
			recent = append(recent, hostItem{e, false})
		}
	}
	for _, e := range visible {
		all = append(all, hostItem{e, isPinned[e.Alias]})
	}

	secs := []section{{"★ Pinned", "No pinned servers. Select one and press p to pin it.", pinned}}
	if len(recent) > 0 {
		secs = append(secs, section{"◷ Recent", "", recent})
	}
	return append(secs, section{"All servers", "No hosts yet. Press a to add one.", all})
}
