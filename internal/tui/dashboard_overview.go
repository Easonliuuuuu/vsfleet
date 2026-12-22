package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/easonliuuuuu/vsfleet/internal/humanize"
	"github.com/easonliuuuuu/vsfleet/internal/perf"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

type dashboardPage int

const (
	overviewPage dashboardPage = iota
	performancePage
)

// overviewRange is the window behind the Overview's charts, whatever range
// the Performance page is on.
const overviewRange = 1

// overviewList is a full list the Overview only summarizes. Its heading opens
// it, the way a problem row opens its objects.
type overviewList string

const (
	alarmsList  overviewList = "All alarms"
	healthList  overviewList = "Health"
	trendsList  overviewList = "Trends"
	changesList overviewList = "Changes"
)

func (l overviewList) stop() problem { return problem{key: "list\x00" + string(l), opens: l} }

// overviewState is the Overview's cursor. It follows a row by key, so a
// refresh that reorders the list cannot move the cursor onto another problem.
type overviewState struct {
	key    string
	listed bool // the full alarm list is open
	cursor int  // within the full list
	shown  int  // rows of the full list on screen
}

func (m *Model) dashboardPages() []dashboardPage {
	if _, ok := m.backend.(hostHistoryBackend); ok {
		return []dashboardPage{overviewPage, performancePage}
	}
	return []dashboardPage{overviewPage}
}

func (m *Model) cycleDashboardPage(delta int) {
	pages := m.dashboardPages()
	at := 0
	for i, p := range pages {
		if p == m.dashboardPage {
			at = i
		}
	}
	m.dashboardPage = pages[(at+delta+len(pages))%len(pages)]
	m.overview.listed = false
}

func (m *Model) showsOverview() bool {
	return m.mode == modeDashboard && !m.allScope && m.current() != nil && !m.dashboardCharts()
}

// overviewPlan is what fits: how many problem rows each section shows and how
// tall the charts are.
type overviewPlan struct {
	alarms, checks []problem
	alarmRows      int
	checkRows      int
	chart          int // chart rows, 0 for none
	axis           bool
	gaps           int
	resources      bool
	changes        bool
}

// planOverview shares the body between the sections. Alarms come first, but
// checks always keep a row, and the charts take what is left.
func (m *Model) planOverview(st *contextState) overviewPlan {
	p := overviewPlan{alarms: alarmProblems([]*contextState{st})}
	if m.hasDashboardHistory() && m.insights.name == st.cc.Name && m.insights.cancel == nil {
		p.checks = checkProblems(st, m.insights.summary.critical)
	}
	h := m.bodyHeight() - 1 // the page tabs
	need := max(1, len(p.alarms)) + max(1, len(p.checks))
	room := h - 2 // both section headers
	if p.resources = room-4 >= 2; p.resources {
		room -= 4
	}
	if p.changes = room-1 >= 2 && m.hasDashboardHistory(); p.changes {
		room--
	}
	charts := m.overviewCharts(st) && room-3 >= min(need, 7)
	if charts {
		room -= 3
	}
	p.checkRows = min(max(1, len(p.checks)), max(1, room/3))
	p.alarmRows = min(max(1, len(p.alarms)), max(1, room-p.checkRows))
	p.checkRows = min(max(1, len(p.checks)), max(1, room-p.alarmRows))
	room -= p.alarmRows + p.checkRows
	if charts {
		p.chart = 1
	}
	p.gaps = clamp(room, 0, 4)
	room -= p.gaps
	if charts && room > 0 {
		p.axis = true
		p.chart = min(8, p.chart+room-1)
	}
	return p
}

// visible is the rows a section draws: all of them, or one fewer with the
// last line saying what was left out.
func visibleProblems(rows []problem, lines int) []problem {
	if len(rows) > lines {
		return rows[:max(0, lines-1)]
	}
	return rows
}

// stops is every line the cursor visits, top to bottom. A heading stays a
// stop while its section reloads, so Enter never lands on another line.
func (m *Model) stops(p overviewPlan) []problem {
	var out []problem
	if _, ok := m.backend.(alarmBackend); ok {
		out = append(out, alarmsList.stop())
	}
	out = append(out, visibleProblems(p.alarms, p.alarmRows)...)
	if m.hasDashboardHistory() {
		out = append(out, healthList.stop())
	}
	out = append(out, visibleProblems(p.checks, p.checkRows)...)
	if p.resources && m.hasDashboardHistory() {
		out = append(out, trendsList.stop())
	}
	if p.changes {
		out = append(out, changesList.stop())
	}
	return out
}

func (m *Model) overviewCursor(rows []problem) int {
	for i := range rows {
		if rows[i].key == m.overview.key {
			return i
		}
	}
	// Start on the first problem rather than on the heading above it.
	for i := range rows {
		if rows[i].opens == "" {
			return i
		}
	}
	return 0
}

func (m *Model) openOverviewList(l overviewList) tea.Cmd {
	switch l {
	case alarmsList:
		m.overview.listed, m.overview.cursor = true, 0
	case healthList:
		return m.openHistoryPane(historyPaneHealth)
	case trendsList:
		return m.openHistoryPane(historyPaneTrends)
	case changesList:
		return m.openHistoryPane(historyPaneChanges)
	}
	return nil
}

func (m *Model) openHistoryPane(pane int) tea.Cmd {
	cmd := m.enterChanges()
	m.switchHistoryPane(pane)
	return cmd
}

func (m *Model) handleOverviewKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k, o := m.keys, &m.overview
	if o.listed {
		alarms := m.listedAlarms()
		switch {
		case key.Matches(msg, k.Back), key.Matches(msg, k.AllAlarms):
			o.listed = false
		case key.Matches(msg, k.Up):
			o.cursor--
		case key.Matches(msg, k.Down):
			o.cursor++
		case key.Matches(msg, k.PageUp):
			o.cursor -= max(1, o.shown)
		case key.Matches(msg, k.PageDown):
			o.cursor += max(1, o.shown)
		case key.Matches(msg, k.Home):
			o.cursor = 0
		case key.Matches(msg, k.End):
			o.cursor = len(alarms) - 1
		case key.Matches(msg, k.Open):
			if o.cursor < len(alarms) {
				a, st := alarms[o.cursor], m.current()
				m.openProblem(problem{name: a.Name, kind: alarmKind(st, a), objects: []problemObject{{id: a.EntityID, name: a.Entity}}})
			}
		default:
			return nil, false
		}
		o.cursor = clamp(o.cursor, 0, max(0, len(alarms)-1))
		return nil, true
	}
	rows := m.stops(m.planOverview(m.current()))
	at := m.overviewCursor(rows)
	switch {
	case key.Matches(msg, k.Up), key.Matches(msg, k.Down):
		if key.Matches(msg, k.Up) {
			at--
		} else {
			at++
		}
		if len(rows) > 0 {
			o.key = rows[clamp(at, 0, len(rows)-1)].key
		}
	case key.Matches(msg, k.Open):
		if at >= len(rows) {
			return nil, true
		}
		if l := rows[at].opens; l != "" {
			return m.openOverviewList(l), true
		}
		m.openProblem(rows[at])
	case key.Matches(msg, k.AllAlarms):
		return m.openOverviewList(alarmsList), true
	case key.Matches(msg, k.Capture) && m.offersFirstCapture():
		return m.captureCommand(), true
	case key.Matches(msg, k.Reload):
		return tea.Batch(m.handleBrowseKey(msg), m.ensureDashboardPerf(true), m.ensureDashboardInsights(true)), true
	default:
		return nil, false
	}
	return nil, true
}

// openProblem shows a problem's objects in their own tab, where every action
// on them already lives. Esc comes back.
func (m *Model) openProblem(p problem) {
	if p.kind == "" {
		m.setMessage(p.name+": no resource tab lists "+p.objects[0].name, false)
		return
	}
	ids := make([]string, 0, len(p.objects))
	for _, o := range p.objects {
		ids = append(ids, o.id)
	}
	label := p.name
	if len(p.objects) == 1 {
		label = p.objects[0].name + " · " + p.name
	}
	m.kind = p.kind
	m.filter.SetValue("")
	m.jump = &jumpConstraint{kind: p.kind, matcher: "morefs", values: ids, label: label, dashboard: true}
	m.cursor, m.offset = 0, 0
	m.mode = modeBrowse
}

func (m *Model) offersFirstCapture() bool {
	return m.canCapture() && !m.capturing && m.insights.cancel == nil && m.insights.summary.uncaptured
}

func (m *Model) viewOverview(st *contextState) []string {
	t := m.theme
	status := dashboardStatus(st)
	if st.inv == nil {
		return []string{m.dashboardTabs(), "", t.dim.Render("  " + status + " · r reload")}
	}
	right := t.dim.Render(m.overviewTimes(st))
	if status != "" {
		// Old numbers have to say how old, wherever there is room.
		right = t.warn.Render(status)
		if times := m.overviewTimes(st); times != "" && ansi.StringWidth(m.dashboardTabs())+ansi.StringWidth(status+" · "+times)+2 <= m.width {
			right += t.dim.Render(" · " + times)
		}
	}
	lines := []string{joinEnds(m.dashboardTabs(), right, m.width)}
	if m.overview.listed {
		return append(lines, m.viewAlarmList(st, m.bodyHeight()-1)...)
	}
	p := m.planOverview(st)
	rows := m.stops(p)
	selected := ""
	if len(rows) > 0 {
		selected = rows[m.overviewCursor(rows)].key
	}
	gap := func() {
		if p.gaps > 0 {
			p.gaps--
			lines = append(lines, "")
		}
	}
	section := func(problems []problem, count int) {
		visible := visibleProblems(problems, count)
		for i := range visible {
			lines = append(lines, m.problemLine(visible[i], visible[i].key == selected, false))
		}
		if hidden := problems[len(visible):]; len(hidden) > 0 {
			lines = append(lines, t.dim.Render("  "+hiddenProblems(hidden, len(visible) > 0)))
		}
	}

	heading := func(l overviewList, text func(int) string) {
		lines = append(lines, m.overviewHeading(l, rows, selected, text))
	}
	heading(alarmsList, func(w int) string { return m.alarmHeader([]*contextState{st}, w) })
	if len(p.alarms) == 0 {
		lines = append(lines, m.noAlarms(st))
	}
	section(p.alarms, p.alarmRows)
	gap()
	heading(healthList, func(w int) string { return m.checksHeader(p.checks, w) })
	if len(p.checks) == 0 {
		lines = append(lines, m.noChecks())
	}
	section(p.checks, p.checkRows)
	if p.resources {
		gap()
		capacity := m.overviewCapacity(st)
		heading(trendsList, func(int) string { return capacity[0] })
		lines = append(lines, capacity[1:]...)
	}
	if p.chart > 0 {
		gap()
		lines = append(lines, m.overviewUsage(p.chart, p.axis)...)
	}
	if p.changes {
		gap()
		heading(changesList, m.changesLine)
	}
	for i := range lines {
		lines[i] = truncate(lines[i], m.width)
	}
	return scrollLines(lines, 0, m.bodyHeight())
}

// overviewHeading draws a section heading, with where Enter leads when the
// heading is a stop. text gets the width it has to fit.
func (m *Model) overviewHeading(l overviewList, rows []problem, selected string, text func(int) string) string {
	t, key, tail := m.theme, l.stop().key, ""
	for i := range rows {
		if rows[i].key == key && m.width >= 60 {
			tail = "  → " + string(l)
		}
	}
	w := m.width - 2 - ansi.StringWidth(tail)
	line := padStyled(text(w), w)
	if key == selected {
		return t.focused.Render(glyphCursor + " " + ansi.Strip(line) + tail)
	}
	return "  " + line + t.accent.Render(tail)
}

// overviewTimes says when the live figures were read.
func (m *Model) overviewTimes(st *contextState) string {
	inventory := st.kind(vsphere.KindHost).loadedAt
	if inventory.IsZero() {
		return ""
	}
	stamp := func(at time.Time) string {
		at = at.Local()
		if at.Format(time.DateOnly) != m.now().Local().Format(time.DateOnly) {
			return at.Format("2 Jan 15:04")
		}
		return at.Format("15:04")
	}
	out := "inventory " + stamp(inventory)
	if a := &st.alarms; a.read() {
		if at := stamp(a.at); a.err != nil || at != stamp(inventory) {
			return out + " · alarms " + at
		}
		return "alarms and " + out
	}
	return out
}

func (m *Model) alarmHeader(states []*contextState, width int) string {
	t := m.theme
	title := t.title.Render("VCENTER ALARMS")
	var notes []string
	unread, failed, hidden, scoped := 0, 0, false, ""
	for _, st := range states {
		a := &st.alarms
		if !a.read() {
			unread++
			continue
		}
		if a.err != nil {
			failed++
		}
		hidden = hidden || a.list.HostsHidden
		scoped = st.cc.Datacenter
	}
	if unread == len(states) {
		return title
	}
	n := tallyAlarms(states)
	count := func(n int, word string, ink func(...string) string) string {
		if n == 0 {
			return t.dim.Render("0 " + word)
		}
		return ink(fmt.Sprintf("%d %s", n, word))
	}
	parts := []string{count(n.red, "red", t.bad.Render), count(n.yellow, "yellow", t.warn.Render)}
	if n.acknowledged > 0 {
		parts = append(parts, t.dim.Render(fmt.Sprintf("%d acknowledged", n.acknowledged)))
	}
	if len(states) > 1 && unread > 0 {
		notes = append(notes, countWord(unread, "vCenter", "vCenters")+" not read")
	}
	if failed > 0 {
		notes = append(notes, "refresh failed")
	}
	if hidden {
		notes = append(notes, "some hosts hidden from this account")
	}
	if len(states) == 1 && scoped != "" {
		notes = append(notes, scoped+" only, not vCenter itself")
	}
	right := strings.Join(parts, t.dim.Render(" · "))
	if len(notes) > 0 {
		room := width - ansi.StringWidth(title) - ansi.StringWidth(right) - 4
		if room >= 12 {
			title += "  " + t.warn.Render(truncate(strings.Join(notes, " · "), room))
		}
	}
	return joinEnds(title, right, width)
}

// noAlarms words an empty list. Only a read that could see every host may say
// that nothing is wrong.
func (m *Model) noAlarms(st *contextState) string {
	t, a := m.theme, &st.alarms
	if _, ok := m.backend.(alarmBackend); !ok {
		return t.dim.Render("  Alarms are not available in this session")
	}
	switch {
	case a.err != nil && !a.read():
		return t.warn.Render("  Alarms not read: " + a.err.Error())
	case !a.read() && (a.loading || st.loading):
		return t.dim.Render("  Reading alarms…")
	case !a.read():
		return t.warn.Render("  Alarms not read · r reload")
	case len(a.list.Alarms) > 0:
		return t.dim.Render("  Every triggered alarm is acknowledged")
	case a.list.HostsHidden:
		return t.dim.Render("  No alarms on the objects this account can see")
	default:
		return t.ok.Render("  No triggered alarms")
	}
}

func (m *Model) checksHeader(checks []problem, width int) string {
	t, s := m.theme, &m.insights.summary
	const title = "VSFLEET CHECKS"
	if m.insights.cancel != nil || s.healthAt.IsZero() {
		return t.title.Render(title)
	}
	id, _, _ := strings.Cut(s.healthSource, " · ")
	age := captureAge(s.healthAt, m.now())
	n := 0
	for i := range checks {
		n += len(checks[i].objects)
	}
	counts := fmt.Sprintf("%d critical · %s", n, countWord(s.warnings, "warning", "warnings"))
	short := compactDashboardCounts.Replace(counts)
	// The age goes last: an old capture must not pass for a current one.
	for _, v := range [][2]string{
		{"not covered by an alarm · capture " + id + " " + age, counts},
		{"capture " + id + " " + age, counts},
		{age, counts},
		{age, short},
	} {
		if len(title)+2+ansi.StringWidth(v[0])+2+ansi.StringWidth(v[1]) <= width {
			return joinEnds(t.title.Render(title)+"  "+t.dim.Render(v[0]), t.dim.Render(v[1]), width)
		}
	}
	return t.title.Render(title) + "  " + t.dim.Render(age)
}

func (m *Model) noChecks() string {
	t, s := m.theme, &m.insights.summary
	switch {
	case !m.hasDashboardHistory():
		return t.dim.Render("  Stored captures are not available in this session")
	case m.insights.cancel != nil || m.insights.name != m.current().cc.Name:
		return t.dim.Render("  Reading stored captures…")
	case m.capturing:
		return t.dim.Render("  Capturing…")
	case s.uncaptured:
		line := t.dim.Render("  Snapshot, orphaned VM and change checks need a stored capture")
		if m.offersFirstCapture() {
			line = joinEnds(line, t.accent.Render("n capture now"), m.width)
		}
		return line
	case s.healthAt.IsZero(), s.incomplete:
		return t.warn.Render("  " + s.findings)
	default:
		return t.dim.Render("  That capture had nothing critical beyond the alarms above")
	}
}

// hiddenProblems says what a cut list leaves out, so a hidden red alarm is
// still counted on screen.
func hiddenProblems(rows []problem, more bool) string {
	n := map[string]int{}
	for i := range rows {
		n[rows[i].status] += len(rows[i].objects)
	}
	word := countWord(len(rows), "problem", "problems")
	if more {
		word = countWord(len(rows), "more problem", "more problems")
	}
	var parts []string
	for _, status := range []string{"red", "yellow"} {
		if n[status] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[status], status))
		}
	}
	if len(parts) == 0 {
		parts = append(parts, countWord(n[""], "object", "objects"))
	}
	return "+ " + word + ", " + strings.Join(parts, ", ")
}

func (m *Model) statusInk(status string) (string, func(...string) string) {
	switch status {
	case "red":
		return glyphFail, m.theme.bad.Render
	case "yellow":
		return "▲", m.theme.warn.Render
	default:
		return "!", m.theme.text.Render
	}
}

func (m *Model) problemLine(p problem, selected, contexts bool) string {
	t := m.theme
	glyph, ink := m.statusInk(p.status)
	nameWidth := clamp(m.width*3/8, 14, 46)
	tail := ""
	if m.width >= 60 && p.kind != "" && !contexts {
		tail = "→ " + tabTitle(p.kind)
	}
	count := fmt.Sprint(len(p.objects))
	head := pad(p.name, nameWidth, false) + pad(count, 5, true) + "  "
	room := m.width - 4 - ansi.StringWidth(head) - ansi.StringWidth(tail) - 2
	objects := p.objectList(room, contexts)
	if selected {
		return t.focused.Render(pad(glyphCursor+" "+glyph+" "+joinEnds(head+objects, tail, m.width-4), m.width, false))
	}
	return "  " + ink(glyph) + " " + joinEnds(head+t.dim.Render(objects), t.accent.Render(tail), m.width-4)
}

// objectList names as many objects as fit and counts the rest.
func (p problem) objectList(room int, contexts bool) string {
	out := ""
	for i, o := range p.objects {
		name := o.name
		if o.pct >= 0 {
			name += fmt.Sprintf(" %.0f%%", o.pct)
		}
		if contexts {
			name += " (" + o.context + ")"
		}
		next := name
		if i > 0 {
			next = out + ", " + name
		}
		rest := ""
		if left := len(p.objects) - i - 1; left > 0 {
			rest = fmt.Sprintf(", +%d", left)
		}
		if ansi.StringWidth(next+rest) > room {
			if i == 0 {
				return truncate(name, max(0, room-ansi.StringWidth(rest))) + rest
			}
			return out + fmt.Sprintf(", +%d", len(p.objects)-i)
		}
		out = next
	}
	return out
}

func (m *Model) listedAlarms() []vsphere.TriggeredAlarm {
	st := m.current()
	if st == nil {
		return nil
	}
	var open, acknowledged []vsphere.TriggeredAlarm
	for _, a := range st.alarms.list.Alarms {
		if a.Acknowledged {
			acknowledged = append(acknowledged, a)
		} else {
			open = append(open, a)
		}
	}
	return append(open, acknowledged...)
}

func (m *Model) viewAlarmList(st *contextState, height int) []string {
	t, o := m.theme, &m.overview
	lines := []string{m.alarmHeader([]*contextState{st}, m.width)}
	alarms := m.listedAlarms()
	if len(alarms) == 0 {
		return append(lines, m.noAlarms(st))
	}
	nameWidth := clamp(m.width*3/8, 14, 46)
	since := m.width >= 70
	head := "    " + pad("ALARM", nameWidth, false) + "  "
	if since {
		head += pad("SINCE", 14, false)
	}
	lines = append(lines, t.header.Render(head+"OBJECT"))
	o.shown = max(1, height-len(lines))
	o.cursor = clamp(o.cursor, 0, len(alarms)-1)
	start := clamp(o.cursor-o.shown/2, 0, max(0, len(alarms)-o.shown))
	for i := start; i < min(len(alarms), start+o.shown); i++ {
		a := alarms[i]
		glyph, ink := m.statusInk(a.Status)
		body := pad(a.Name, nameWidth, false) + "  "
		if since {
			body += pad(a.Since.Local().Format("02 Jan 15:04"), 14, false)
		}
		body += a.Entity
		tail := ""
		if a.Acknowledged {
			tail = "acknowledged"
		}
		body = joinEnds(body, tail, m.width-4)
		switch {
		case i == o.cursor:
			lines = append(lines, t.focused.Render(pad(glyphCursor+" "+glyph+" "+body, m.width, false)))
		case a.Acknowledged:
			lines = append(lines, t.dim.Render("  "+glyph+" "+body))
		default:
			lines = append(lines, "  "+ink(glyph)+" "+body)
		}
	}
	return lines
}

// fullest is the busiest object behind one capacity gauge, coloured only when
// vCenter has raised an alarm for it.
type fullest struct {
	name   string
	pct    float64
	status string
}

func (m *Model) fullestObjects(st *contextState) (cpu, memory, storage fullest) {
	status := func(alarm string, ids map[string]bool) string {
		worst := ""
		for _, a := range st.alarms.list.Alarms {
			if ids[a.EntityID] && strings.HasPrefix(a.Name, alarm) && worst != "red" {
				worst = a.Status
			}
		}
		return worst
	}
	if st.kind(vsphere.KindHost).loaded {
		type group struct {
			cpu, memory capacitySample
			ids         map[string]bool
		}
		groups := map[vsphere.ComputeGroup]*group{}
		var order []vsphere.ComputeGroup
		for i := range st.inv.Hosts {
			h := &st.inv.Hosts[i]
			key := computeGroup(h)
			g := groups[key]
			if g == nil {
				g = &group{ids: map[string]bool{}}
				groups[key] = g
				order = append(order, key)
			}
			ok := h.ConnectionState == "connected" && h.PowerState != "poweredOff"
			g.cpu.add(h.CPUUsageMHz, h.TotalCPU(), ok)
			g.memory.add(h.MemoryUsageMB, h.MemoryMB, ok)
			g.ids[h.ID] = true
		}
		consider := func(f *fullest, name, alarm string, s capacitySample, ids map[string]bool) {
			if s.total == 0 {
				return
			}
			if pct := 100 * float64(s.used) / float64(s.total); f.name == "" || pct > f.pct {
				*f = fullest{name: name, pct: pct, status: status(alarm, ids)}
			}
		}
		for _, key := range order {
			g := groups[key]
			consider(&cpu, key.Name, "Host CPU usage", g.cpu, g.ids)
			consider(&memory, key.Name, "Host memory usage", g.memory, g.ids)
		}
	}
	if st.kind(vsphere.KindDatastore).loaded {
		for i := range st.inv.Datastores {
			d := &st.inv.Datastores[i]
			var s capacitySample
			if s.add(d.CapacityBytes-d.FreeBytes, d.CapacityBytes, d.Accessible); s.total == 0 {
				continue
			}
			if pct := 100 * float64(s.used) / float64(s.total); storage.name == "" || pct > storage.pct {
				storage = fullest{name: d.Name, pct: pct, status: status("Datastore usage on disk", map[string]bool{d.ID: true})}
			}
		}
	}
	return cpu, memory, storage
}

func (m *Model) overviewCapacity(st *contextState) []string {
	t := m.theme
	c := capacityForDashboard(st)
	cpu, memory, storage := m.fullestObjects(st)
	barWidth := clamp(m.width/4, 6, 30)
	const amountWidth = 24
	wide, showTop := m.width >= 110, m.width >= 70
	stores := "stores"
	if wide {
		stores = "datastores"
	}
	coverage := func(kind vsphere.Kind, s capacitySample, noun string) string {
		if !st.kind(kind).loaded {
			return "not loaded"
		}
		return fmt.Sprintf("%d/%d %s", s.included, s.seen, noun)
	}
	// Coverage always fits, and the object name gives way to it: a total
	// that left hosts out is only a part.
	topWidth := m.width - 13 - barWidth - 7 - 2 -
		max(ansi.StringWidth(coverage(vsphere.KindHost, c.cpu, "hosts")), ansi.StringWidth(coverage(vsphere.KindDatastore, c.storage, stores)))
	if wide {
		topWidth -= amountWidth
	}
	topWidth = clamp(topWidth, 12, 34)
	head := pad("IN USE", barWidth+7, false)
	if wide {
		head += pad("USED / TOTAL", amountWidth, false)
	}
	if showTop {
		head += "FULLEST"
	}
	lines := []string{t.title.Render(pad("CAPACITY", 11, false)) + t.header.Render(head)}
	for _, r := range []struct {
		family chartFamily
		sample capacitySample
		unit   func(int64) string
		kind   vsphere.Kind
		top    fullest
		noun   string
	}{
		{cpuChart, c.cpu, humanize.MHz, vsphere.KindHost, cpu, "hosts"},
		{memoryChart, c.memory, humanize.MBPrecise, vsphere.KindHost, memory, "hosts"},
		{storageChart, c.storage, humanize.Bytes, vsphere.KindDatastore, storage, stores},
	} {
		s := r.sample
		bar, amount := "—", "—"
		if s.total > 0 {
			bar = capacityBar(s.used, s.total, barWidth)
			used := "0"
			if s.used > 0 {
				used = r.unit(s.used)
			}
			amount = used + " / " + r.unit(s.total)
		}
		line := "  " + pad(string(r.family), 11, false) + t.metricInk(r.family).Render(pad(bar, barWidth+7, false))
		if wide {
			line += pad(amount, amountWidth, false)
		}
		if showTop && r.top.name != "" {
			top := pad(r.top.name, topWidth-7, false) + pad(fmt.Sprintf("%.0f%%", r.top.pct), 5, true) + "  "
			if r.top.status != "" {
				_, ink := m.statusInk(r.top.status)
				top = ink(top)
			}
			line += top
		}
		ink := t.dim
		if s.included < s.seen {
			ink = t.warn
		}
		lines = append(lines, joinEnds(line, ink.Render(coverage(r.kind, s, r.noun)), m.width))
	}
	return lines
}

func (m *Model) overviewCharts(st *contextState) bool {
	_, ok := m.backend.(hostHistoryBackend)
	return ok && m.width >= 60 && m.canReadDashboardPerf(st)
}

func (m *Model) overviewUsage(height int, axis bool) []string {
	p, t := &m.dashboard, m.theme
	rng := perfRanges[overviewRange]
	title := "  " + t.title.Render("LAST 24 HOURS")
	total := 1 + 1 + height
	if axis {
		total++
	}
	// Every state fills the same lines, so the page does not jump when the
	// charts land.
	fill := func(lines ...string) []string {
		for len(lines) < total {
			lines = append(lines, "")
		}
		return lines
	}
	if p.rng != rng || p.asOf.IsZero() {
		if p.err != nil {
			return fill(title, t.warn.Render("  "+p.err.Error()))
		}
		return fill(title, t.dim.Render("  Reading host performance…"))
	}
	right := "0–100% · " + rng.source + " · read " + p.asOf.Local().Format("15:04")
	if p.err != nil {
		right = t.warn.Render("refresh failed · read " + p.asOf.Local().Format("15:04"))
	} else {
		right = t.dim.Render(right)
	}
	d := dash{m: m, rng: rng, w: (m.width - 5) / 2, set: perf.SeriesSet{WindowStart: p.asOf.Add(-rng.window), WindowEnd: p.asOf}}
	series := func(family chartFamily, u vsphere.HostUsage) []string {
		text := "no samples"
		s, ok := statsOf(u.Values)
		switch {
		case u.CounterMissing:
			text = "counter unavailable"
		case ok:
			text = "peak " + fmtPct(s.peak)
			if d.w >= 32 {
				text = "avg " + fmtPct(s.avg) + "  " + text
			}
		case latestReading(u.Values) >= 0:
			text = "insufficient samples"
		}
		if u.LatestHosts > 0 && u.LatestHosts < p.data.Hosts {
			text += fmt.Sprintf("  %d/%d hosts", u.LatestHosts, p.data.Hosts)
		}
		out := []string{t.title.Render(string(family)) + "  " + t.dim.Render(text)}
		if latestReading(u.Values) >= 0 {
			out = append(out, t.styledChart(u.Values, d.w, height, 100, math.Inf(1), t.metricInk(family))...)
			if axis {
				out = append(out, d.axis(len(u.Values)))
			}
		}
		return out
	}
	left, other := series(cpuChart, p.data.CPU), series(memoryChart, p.data.Memory)
	lines := []string{joinEnds(title, right, m.width)}
	for i := 0; i < total-1; i++ {
		var a, b string
		if i < len(left) {
			a = left[i]
		}
		if i < len(other) {
			b = other[i]
		}
		lines = append(lines, "  "+padStyled(a, d.w)+"   "+b)
	}
	return lines
}

// padStyled pads a line that may carry colour.
func padStyled(s string, w int) string {
	s = truncate(s, w)
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func (m *Model) changesLine(width int) string {
	t, s := m.theme, &m.insights.summary
	if m.insights.cancel != nil || m.insights.name != m.current().cc.Name {
		return t.title.Render("CHANGES") + "  " + t.dim.Render("Comparing captures…")
	}
	if s.baseAt.IsZero() {
		return t.title.Render("CHANGES") + "  " + t.dim.Render(s.changes)
	}
	left := t.title.Render("CHANGED SINCE "+strings.ToUpper(s.baseAt.Local().Format("2 Jan"))) + "  " + s.changes
	ids, _, _ := strings.Cut(s.diffSource, " · ")
	if full := left + "  " + t.dim.Render("captures "+ids); ansi.StringWidth(full) <= width {
		return full
	}
	if ansi.StringWidth(left) > width {
		left = compactDashboardCounts.Replace(left)
	}
	return left
}
