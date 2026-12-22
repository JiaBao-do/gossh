package main

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// --- Bubble Tea TUI (The Main Menu): hosts as a grid of cards ---

const (
	cardMinWidth = 28
	maxCols      = 4
)

var (
	docStyle       = lipgloss.NewStyle().Margin(0, 1)
	menuOKStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#87D787"))
	menuErrorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5F5F"))
	titleStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFF")).Background(lipgloss.Color("#7D56F4")).Padding(0, 1)
	sectionStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#AF87FF")).Bold(true)
	cardDimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#777777"))
	cardStyle      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#555555")).Padding(0, 1)
	cardSelStyle   = lipgloss.NewStyle().Border(lipgloss.ThickBorder()).BorderForeground(lipgloss.Color("#7D56F4")).Padding(0, 1)
	cardNameStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF"))
	cardAddrStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#DDDDDD"))
	pinMarkStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD75F"))
)

// menuActions maps keys to actions; the bool says whether a host must be selected.
var menuActions = map[string]struct {
	action    string
	needsHost bool
}{
	"enter": {"connect", true},
	"t":     {"files", true},
	"s":     {"files-sudo", true},
	"f":     {"forward", true},
	"e":     {"edit", true},
	"d":     {"delete", true},
	"a":     {"add", false},
	"k":     {"keys", false},
	"u":     {"upgrade", false},
}

type cardRef struct{ sec, i int }

type model struct {
	entries       []SSHEntry
	state         hostState
	width, height int
	row, col      int // col is the wanted column; short rows clamp it
	offset        int // first body line shown
	filter        string
	filtering     bool
	showHelp      bool

	selected  string // alias the action applies to
	action    string // "" means quit
	status    string
	statusErr bool
}

func (m model) sections() []section {
	secs := buildSections(m.entries, m.state)
	if m.filter == "" {
		return secs
	}
	q := strings.ToLower(m.filter)
	var found []hostItem
	for _, h := range secs[len(secs)-1].hosts {
		if strings.Contains(strings.ToLower(h.FilterValue()), q) {
			found = append(found, h)
		}
	}
	return []section{{fmt.Sprintf("Matching %q", m.filter), "No matching servers. esc clears the filter.", found}}
}

func (m model) cols() int {
	return max(1, min(maxCols, m.width/cardMinWidth))
}

// gridRows splits every section into rows of cards; the cursor moves over these rows.
func gridRows(secs []section, cols int) [][]cardRef {
	var rows [][]cardRef
	for s, sec := range secs {
		for i := 0; i < len(sec.hosts); i += cols {
			var r []cardRef
			for j := i; j < min(i+cols, len(sec.hosts)); j++ {
				r = append(r, cardRef{s, j})
			}
			rows = append(rows, r)
		}
	}
	return rows
}

// cursor returns the selected card, if there is any card.
func (m model) cursor(secs []section) (cardRef, bool) {
	rows := gridRows(secs, m.cols())
	if m.row >= len(rows) {
		return cardRef{}, false
	}
	r := rows[m.row]
	return r[min(m.col, len(r)-1)], true
}

func (m model) current() (hostItem, bool) {
	secs := m.sections()
	ref, ok := m.cursor(secs)
	if !ok {
		return hostItem{}, false
	}
	return secs[ref.sec].hosts[ref.i], true
}

func (m *model) move(key string) {
	rows := gridRows(m.sections(), m.cols())
	if len(rows) == 0 {
		return
	}
	c := min(m.col, len(rows[m.row])-1)
	switch key {
	case "up":
		m.row = max(0, m.row-1)
	case "down":
		m.row = min(len(rows)-1, m.row+1)
	case "left":
		if c > 0 {
			m.col = c - 1
		} else if m.row > 0 {
			m.row--
			m.col = len(rows[m.row]) - 1
		}
	case "right":
		if c < len(rows[m.row])-1 {
			m.col = c + 1
		} else if m.row < len(rows)-1 {
			m.row++
			m.col = 0
		}
	}
}

// selectAlias puts the cursor on alias, preferring its card in the section titled sec.
func (m *model) selectAlias(alias, sec string) {
	secs := m.sections()
	found := false
	for r, row := range gridRows(secs, m.cols()) {
		for c, ref := range row {
			if secs[ref.sec].hosts[ref.i].Alias != alias {
				continue
			}
			if !found || secs[ref.sec].title == sec {
				m.row, m.col, found = r, c, true
			}
		}
	}
}

func (m *model) togglePin() {
	h, ok := m.current()
	if !ok {
		return
	}
	sec := ""
	if ref, ok := m.cursor(m.sections()); ok {
		sec = m.sections()[ref.sec].title
	}
	m.state = loadState() // pick up recents saved since the menu opened
	pinned := m.state.togglePin(h.Alias)
	if err := saveState(m.state); err != nil {
		m.status, m.statusErr = "Saving pins: "+err.Error(), true
		return
	}
	m.status, m.statusErr = "Unpinned "+h.Alias, false
	if pinned {
		m.status = "Pinned " + h.Alias
	}
	m.selectAlias(h.Alias, sec)
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		h, _ := docStyle.GetFrameSize()
		m.width, m.height = msg.Width-h, msg.Height
	case tea.KeyMsg:
		k := msg.String()
		if k == "ctrl+c" {
			return m, tea.Quit
		}
		if m.filtering {
			before := m.filter
			switch msg.Type {
			case tea.KeyEnter:
				m.filtering = false
			case tea.KeyEsc:
				m.filtering, m.filter = false, ""
			case tea.KeyBackspace:
				if r := []rune(m.filter); len(r) > 0 {
					m.filter = string(r[:len(r)-1])
				}
			case tea.KeySpace:
				m.filter += " "
			case tea.KeyRunes:
				m.filter += string(msg.Runes)
			default:
				m.move(k)
			}
			if m.filter != before {
				m.row, m.col = 0, 0
			}
			break
		}
		switch k {
		case "q":
			return m, tea.Quit
		case "/":
			m.filtering = true
		case "esc":
			m.filter, m.row, m.col = "", 0, 0
		case "?":
			m.showHelp = !m.showHelp
		case "p":
			m.togglePin()
		case "up", "down", "left", "right":
			m.move(k)
		default:
			a, ok := menuActions[k]
			if !ok {
				break
			}
			if a.needsHost {
				h, ok := m.current()
				if !ok {
					m.status, m.statusErr = "No host selected. Press a to add one.", true
					break
				}
				m.selected = h.Alias
			}
			m.action = a.action
			return m, tea.Quit
		}
	}
	m.clamp()
	return m, nil
}

// clamp keeps the cursor on a card and the selected card on screen.
func (m *model) clamp() {
	rows := gridRows(m.sections(), m.cols())
	m.row = max(0, min(m.row, len(rows)-1))
	_, top, bottom := m.body()
	h := m.bodyHeight()
	if top < m.offset {
		m.offset = top
	}
	if bottom > m.offset+h {
		m.offset = bottom - h
	}
	m.offset = max(0, m.offset)
}

func renderCard(h hostItem, width int, selected bool) string {
	inner := width - 4 // border and padding
	fit := func(s string) string { return ansi.Truncate(s, inner, "…") }

	name := cardNameStyle.Render(fit(h.Alias))
	if h.pinned {
		name = pinMarkStyle.Render("★ ") + cardNameStyle.Render(ansi.Truncate(h.Alias, inner-2, "…"))
	}
	addr := h.HostName
	if h.User != "" {
		addr = h.User + "@" + addr
	}
	var meta []string
	if h.Port != "" && h.Port != "22" {
		meta = append(meta, "port "+h.Port)
	}
	if h.IdentityFile != "" {
		meta = append(meta, "key "+filepath.Base(h.IdentityFile))
	}

	style := cardStyle
	if selected {
		style = cardSelStyle
	}
	body := name + "\n" + cardAddrStyle.Render(fit(addr)) + "\n" + cardDimStyle.Render(fit(strings.Join(meta, " · ")))
	return style.Width(width - 2).Render(body)
}

// body renders all sections; top/bottom are the selected row's lines, its
// section title included when it is the first row.
func (m model) body() (lines []string, top, bottom int) {
	secs := m.sections()
	cols := m.cols()
	cardWidth := (m.width - (cols - 1)) / cols // one space between cards
	sel, hasSel := m.cursor(secs)
	row := 0
	for s, sec := range secs {
		if s > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, sectionStyle.Render(sec.title)+cardDimStyle.Render(fmt.Sprintf("  %d", len(sec.hosts))))
		if len(sec.hosts) == 0 {
			lines = append(lines, cardDimStyle.Render("  "+sec.empty))
			continue
		}
		for i := 0; i < len(sec.hosts); i += cols {
			var cards []string
			for j := i; j < min(i+cols, len(sec.hosts)); j++ {
				if j > i {
					cards = append(cards, " ")
				}
				cards = append(cards, renderCard(sec.hosts[j], cardWidth, hasSel && sel == cardRef{s, j}))
			}
			if row == m.row {
				top = len(lines)
				if i == 0 {
					top-- // the section title
				}
			}
			lines = append(lines, strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, cards...), "\n")...)
			if row == m.row {
				bottom = len(lines)
			}
			row++
		}
	}
	return lines, top, bottom
}

func (m model) help() []string {
	lines := []string{"←↑↓→ move · enter connect · t files · f forward · p pin · / filter · ? more · q quit"}
	if m.showHelp {
		lines = append(lines, "s files as root · a add · e edit · d delete · k keys · u upgrade gossh · esc clear filter")
	}
	for i, l := range lines {
		lines[i] = cardDimStyle.Render(ansi.Truncate(l, m.width, "…"))
	}
	return lines
}

// bodyHeight is what is left for cards after the header (2 lines), status and help.
func (m model) bodyHeight() int {
	return max(1, m.height-2-1-len(m.help()))
}

func (m model) View() string {
	if m.action != "" || m.width <= 0 {
		return ""
	}
	header := titleStyle.Render("gossh · SSH Servers") + cardDimStyle.Render(fmt.Sprintf("  %d hosts", len(hosts(m.entries))))
	if m.filtering {
		header += "   /" + m.filter + "█"
	} else if m.filter != "" {
		header += cardDimStyle.Render("   filter: " + m.filter)
	}

	lines, _, _ := m.body()
	h := m.bodyHeight()
	end := min(len(lines), m.offset+h)
	shown := append([]string{}, lines[min(m.offset, end):end]...)
	for len(shown) < h {
		shown = append(shown, "") // keep status and help at the bottom
	}

	status := menuOKStyle.Render(m.status)
	if m.statusErr {
		status = menuErrorStyle.Render(m.status)
	}
	out := []string{header, ""}
	out = append(out, shown...)
	out = append(out, status)
	out = append(out, m.help()...)
	return docStyle.Render(strings.Join(out, "\n"))
}

// pickHost shows the host cards until the user picks an action.
func pickHost(entries []SSHEntry, status string, statusErr bool) (action, alias string, err error) {
	m := model{entries: entries, state: loadState(), status: status, statusErr: statusErr}
	final, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return "", "", err
	}
	m = final.(model)
	return m.action, m.selected, nil
}
