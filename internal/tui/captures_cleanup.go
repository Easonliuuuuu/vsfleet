package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/humanize"
)

// cleanupKeepLast is how many of the newest complete captures cleanup leaves,
// the default of "capture prune".
const cleanupKeepLast = 2

// cleanupAges are the ages cleanup offers, and cleanupDefaultAge the one it
// opens on.
var cleanupAges = []struct {
	label string
	days  int
}{{"30 days", 30}, {"90 days", 90}, {"180 days", 180}, {"1 year", 365}}

const cleanupDefaultAge = 1

// cleanupState is the cleanup preview: what would go, what would stay and
// why. Only the plan on screen can be carried out.
type cleanupState struct {
	age        int
	generation int
	plan       *assessment.PruneResult
	err        error
	deleting   bool
	offset     int
}

type cleanupPlanMsg struct {
	generation int
	plan       assessment.PruneResult
	err        error
}

type cleanupDoneMsg struct {
	result assessment.PruneResult
	err    error
}

func (m *Model) openCaptureCleanup() tea.Cmd {
	if m.assessment == nil || len(m.runs) == 0 {
		return nil
	}
	m.mode = modeCaptureCleanup
	m.captures.cleanup.age = cleanupDefaultAge
	return m.planCleanup()
}

func (m *Model) planCleanup() tea.Cmd {
	c := &m.captures.cleanup
	c.generation++
	c.plan, c.err, c.offset = nil, nil, 0
	ctx, store, generation := m.ctx, m.assessment.Store, c.generation
	cutoff := m.now().UTC().AddDate(0, 0, -cleanupAges[c.age].days)
	return func() tea.Msg {
		plan, err := store.PlanPrune(ctx, cutoff, cleanupKeepLast)
		return cleanupPlanMsg{generation: generation, plan: plan, err: err}
	}
}

func (m *Model) applyCleanupPlan(msg cleanupPlanMsg) {
	c := &m.captures.cleanup
	if msg.generation != c.generation {
		return
	}
	if c.err = msg.err; msg.err == nil {
		c.plan = &msg.plan
	}
}

func applyCleanupCmd(ctx context.Context, store *assessment.Store, plan assessment.PruneResult) tea.Cmd {
	return func() tea.Msg {
		result, err := store.ApplyPrune(ctx, plan)
		return cleanupDoneMsg{result: result, err: err}
	}
}

func (m *Model) applyCleanupDone(msg cleanupDoneMsg) tea.Cmd {
	c := &m.captures.cleanup
	c.deleting = false
	if msg.err != nil {
		c.plan, c.err = nil, msg.err
		return nil
	}
	c.plan = nil
	m.mode = modeChanges
	r := msg.result
	done := "removed " + cleanupCount(r.Deleted, r.PerfDeleted)
	if r.FreedBytes > 0 {
		done += " · " + humanize.Bytes(r.FreedBytes) + " freed"
	}
	if r.ReclaimError != "" {
		done += " · disk space not freed, later captures will reuse it"
	}
	m.runCursor = 0
	cmd := tea.Batch(m.ensureDashboardInsights(true), m.loadHistory())
	m.setMessage(done, r.ReclaimError != "")
	return cmd
}

// cleanupRemoves is whether the plan on screen has anything to delete.
func (m *Model) cleanupRemoves() bool {
	p := m.captures.cleanup.plan
	return p != nil && len(p.Candidates)+p.PerfWindows > 0
}

func (m *Model) handleCleanupKey(msg tea.KeyMsg) tea.Cmd {
	c := &m.captures.cleanup
	if c.deleting {
		return nil
	}
	m.setMessage("", false)
	step := 0
	switch {
	case key.Matches(msg, m.keys.Back), msg.String() == "n":
		m.mode = modeChanges
		// A plan still being read belongs to a preview that is closed.
		c.generation++
		return nil
	case msg.String() == "y":
		if !m.cleanupRemoves() {
			return nil
		}
		if m.demo {
			m.setMessage(demoReadOnlyReason+" · captures cannot be removed", true)
			return nil
		}
		c.deleting = true
		return applyCleanupCmd(m.ctx, m.assessment.Store, *c.plan)
	case key.Matches(msg, m.keys.ShorterRange):
		step = -1
	case key.Matches(msg, m.keys.LongerRange):
		step = 1
	case key.Matches(msg, m.keys.Up):
		c.offset--
	case key.Matches(msg, m.keys.Down):
		c.offset++
	case key.Matches(msg, m.keys.PageUp):
		c.offset -= m.cleanupListHeight()
	case key.Matches(msg, m.keys.PageDown):
		c.offset += m.cleanupListHeight()
	}
	if age := clamp(c.age+step, 0, len(cleanupAges)-1); age != c.age {
		c.age = age
		return m.planCleanup()
	}
	c.offset = clamp(c.offset, 0, max(0, len(m.cleanupList())-m.cleanupListHeight()))
	return nil
}

func (m *Model) cleanupHints() []key.Binding {
	k := m.keys
	if m.captures.cleanup.deleting {
		return nil
	}
	hints := []key.Binding{k.Up, k.Down, described(k.PerfRange, "</>", "age")}
	if m.cleanupRemoves() && !m.demo {
		hints = append([]key.Binding{described(k.Confirm, "y", "delete these")}, hints...)
	}
	return append(hints, k.CancelAction)
}

// cleanupCount names captures and performance collections, leaving out a kind
// there is none of.
func cleanupCount(runs, windows int) string {
	var parts []string
	if runs > 0 || windows == 0 {
		parts = append(parts, fmt.Sprintf("%d %s", runs, plural("capture", runs)))
	}
	if windows > 0 {
		parts = append(parts, fmt.Sprintf("%d performance %s", windows, plural("collection", windows)))
	}
	return strings.Join(parts, " and ")
}

func (m *Model) cleanupHeading() []string {
	t := m.theme
	c := &m.captures.cleanup
	age := cleanupAges[c.age].label
	lines := []string{t.title.Render("Clean up captures") + t.dim.Render(" · older than ") + t.accent.Render("< "+age+" >")}
	switch {
	case c.deleting:
		return append(lines, "  "+t.warn.Render("removing "+cleanupCount(len(c.plan.Candidates), c.plan.PerfWindows)+"…"), "")
	case c.err != nil:
		return append(lines, "  "+t.bad.Render("cleanup failed: "+c.err.Error()), "")
	case c.plan == nil:
		return append(lines, "  "+t.dim.Render("checking…"), "")
	case !m.cleanupRemoves():
		return append(lines, "  "+t.ok.Render("nothing to remove"), "")
	}
	would := "  " + t.warn.Render("would delete "+cleanupCount(len(c.plan.Candidates), c.plan.PerfWindows))
	if !m.demo {
		would = joinEnds(would, t.dim.Render("nothing is deleted until you press y"), m.width)
	}
	return append(lines, would, "")
}

func (m *Model) cleanupListHeight() int {
	return max(1, m.bodyHeight()-len(m.cleanupHeading()))
}

// cleanupList is the plan's captures: the ones to go, then the ones old enough
// to go that stay.
func (m *Model) cleanupList() []string {
	t := m.theme
	p := m.captures.cleanup.plan
	if p == nil {
		return nil
	}
	row := func(r assessment.Run, text string) string {
		return truncate(fmt.Sprintf("  %-5s %s  %s", historyRunLabel(r.ID), r.StartedAt.Local().Format(time.DateOnly), text), m.width)
	}
	var lines []string
	if len(p.Candidates) > 0 {
		lines = append(lines, t.header.Render("REMOVE"))
		for _, c := range p.Candidates {
			lines = append(lines, t.text.Render(row(c.Run, fmt.Sprintf("%-6s %-9s %s", humanize.FileBytes(c.Bytes), c.Run.Status, c.Run.Label))))
		}
	}
	if len(p.Kept) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, t.header.Render("KEEP, THOUGH OLDER"))
		reasonW := 0
		for _, k := range p.Kept {
			reasonW = max(reasonW, len([]rune(cleanupReason(k))))
		}
		for _, k := range p.Kept {
			lines = append(lines, t.dim.Render(row(k.Run, pad(cleanupReason(k), reasonW, false)+"  "+k.Run.Label)))
		}
	}
	return lines
}

func cleanupReason(k assessment.KeptCapture) string {
	switch k.Reason {
	case assessment.KeepPinned:
		return "pinned"
	case assessment.KeepReadings:
		return "newest readings for " + strings.Join(k.Contexts, ", ")
	}
	return fmt.Sprintf("among the %d newest complete", cleanupKeepLast)
}

func (m *Model) viewCaptureCleanup() []string {
	heading := m.cleanupHeading()
	for i := range heading {
		heading[i] = truncate(heading[i], m.width)
	}
	return append(heading, scrollLines(m.cleanupList(), m.captures.cleanup.offset, m.cleanupListHeight())...)
}
