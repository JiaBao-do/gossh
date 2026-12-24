package main

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func testEntries(aliases ...string) []SSHEntry {
	var entries []SSHEntry
	for _, a := range aliases {
		entries = append(entries, SSHEntry{keyword: "host", Alias: a, HostName: a + ".example.com", User: "root"})
	}
	return entries
}

func sectionNames(secs []section) []string {
	var out []string
	for _, s := range secs {
		out = append(out, "#"+s.title)
		for _, h := range s.hosts {
			out = append(out, h.Alias)
		}
	}
	return out
}

func TestBuildSections(t *testing.T) {
	entries := testEntries("a", "b", "c", "d")

	got := sectionNames(buildSections(entries, hostState{}))
	if want := []string{"#★ Pinned", "#All servers", "a", "b", "c", "d"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("no state: got %v, want %v", got, want)
	}

	var s hostState
	s.togglePin("c")
	s.touch("b")
	s.touch("c")    // pinned: not repeated under Recent
	s.touch("gone") // deleted host: ignored
	got = sectionNames(buildSections(entries, s))
	want := []string{"#★ Pinned", "c", "#◷ Recent", "b", "#All servers", "a", "b", "c", "d"}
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

func TestGridNavigation(t *testing.T) {
	// 120 wide: 4 cards a row; Pinned is empty, All servers has 6 → rows of 4 and 2.
	m := model{entries: testEntries("a", "b", "c", "d", "e", "f"), width: 120, height: 40}
	sel := func() string { h, _ := m.current(); return h.Alias }
	steps := []struct{ key, want string }{
		{"right", "b"}, {"right", "c"}, {"right", "d"},
		{"down", "f"},  // column 3 clamps to the short row's last card
		{"up", "d"},    // and the wanted column is remembered
		{"right", "e"}, // end of row wraps to the next
		{"left", "d"},  // and back
	}
	for _, s := range steps {
		m.move(s.key)
		m.clamp()
		if got := sel(); got != s.want {
			t.Fatalf("after %s: got %s, want %s", s.key, got, s.want)
		}
	}

	m.filter = "f"
	m.row, m.col = 0, 0
	if got := sel(); got != "f" {
		t.Fatalf("filter: got %s", got)
	}
}

func TestCardWidth(t *testing.T) {
	h := hostItem{SSHEntry{Alias: "a-very-long-alias-that-does-not-fit", HostName: "10.0.0.1", Port: "2222", IdentityFile: "~/.ssh/keys/id"}, true}
	for _, sel := range []bool{false, true} {
		if w := lipgloss.Width(renderCard(h, 30, sel)); w != 30 {
			t.Fatalf("selected=%v: width %d, want 30", sel, w)
		}
	}
}

func TestRememberForward(t *testing.T) {
	var s hostState
	for _, spec := range []string{"1:db:1", "2:db:2", "3:db:3", "4:db:4", "5:db:5", "6:db:6", "2:db:2"} {
		s.rememberForward("prod", spec)
	}
	// most recent first, reused one moved up, oldest dropped past maxForwards
	want := []string{"2:db:2", "6:db:6", "5:db:5", "4:db:4", "3:db:3"}
	if got := s.Forwards["prod"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	s.rename("prod", "prod2")
	if _, ok := s.Forwards["prod"]; ok || len(s.Forwards["prod2"]) != 5 {
		t.Fatalf("rename: %v", s.Forwards)
	}
}
