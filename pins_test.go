package main

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/bubbles/list"
)

func TestBuildItemsSections(t *testing.T) {
	var entries []SSHEntry
	for _, a := range []string{"a", "b", "c", "d"} {
		entries = append(entries, SSHEntry{keyword: "host", Alias: a})
	}
	names := func(items []list.Item) []string {
		var out []string
		for _, it := range items {
			switch v := it.(type) {
			case sectionItem:
				out = append(out, "#"+string(v))
			case hostItem:
				out = append(out, v.Alias)
			}
		}
		return out
	}

	if got := names(buildItems(entries, hostState{})); !reflect.DeepEqual(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("no state: %v", got)
	}

	var s hostState
	s.togglePin("c")
	s.touch("b")
	s.touch("c")    // pinned: not repeated under Recent
	s.touch("gone") // deleted host: ignored
	got := names(buildItems(entries, s))
	want := []string{"#★ Pinned (1)", "c", "#◷ Recent (1)", "b", "#All servers (2)", "a", "d"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	s.rename("c", "z")
	if s.Pinned[0] != "z" || s.Recent[1] != "z" {
		t.Fatalf("rename: %+v", s)
	}
	if s.togglePin("z") || len(s.Pinned) != 0 {
		t.Fatalf("unpin: %+v", s)
	}
}
