package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
)

// capturesState is what the Captures page shows beside the list of runs.
type capturesState struct {
	vcenters map[string]assessment.ContextCaptures
	size     int64
	cleanup  cleanupState
}

func readCaptures(ctx context.Context, service *assessment.Service) historyRunsMsg {
	var msg historyRunsMsg
	if msg.runs, msg.err = service.Runs(ctx); msg.err != nil {
		return msg
	}
	if msg.vcenters, msg.err = service.Store.ContextCaptures(ctx); msg.err != nil {
		return msg
	}
	msg.size, msg.err = service.Store.Size(ctx)
	return msg
}

// vcenterCaptures is one row of the page's vCenter table.
type vcenterCaptures struct {
	assessment.ContextCaptures
	configured bool
}

// needsAttention is whether a configured vCenter's latest state is not in the
// store: nothing ever read it, or the last attempt failed.
func (v vcenterCaptures) needsAttention() bool {
	return v.configured && (v.LastSuccess.IsZero() || v.LastFailed)
}

// note says what the row's figures leave out, in full and in short.
func (v vcenterCaptures) note() (string, string) {
	switch {
	case !v.configured:
		return "not in your config", "not in config"
	case v.LastFailed:
		return "! last attempt failed", "! failed"
	case v.LastSuccess.IsZero():
		return "! no captures", "! none"
	}
	return "", ""
}

// vcenterCaptureRows is every configured vCenter, the ones needing attention
// first, then the vCenters only the store still has captures of.
func (m *Model) vcenterCaptureRows() []vcenterCaptures {
	if m.captures.vcenters == nil {
		return nil
	}
	var rows []vcenterCaptures
	known := map[string]bool{}
	for _, st := range m.states {
		c := m.captures.vcenters[st.cc.Name]
		c.Name = st.cc.Name
		known[c.Name] = true
		rows = append(rows, vcenterCaptures{c, true})
	}
	slices.SortStableFunc(rows, func(a, b vcenterCaptures) int {
		switch {
		case a.needsAttention() == b.needsAttention():
			return 0
		case a.needsAttention():
			return -1
		}
		return 1
	})
	var others []vcenterCaptures
	for name, c := range m.captures.vcenters {
		if !known[name] && c.Kept > 0 {
			others = append(others, vcenterCaptures{c, false})
		}
	}
	slices.SortFunc(others, func(a, b vcenterCaptures) int { return strings.Compare(a.Name, b.Name) })
	return append(rows, others...)
}

// captureVCenters is when each vCenter was last captured, in at most h rows,
// and in one line where h has no room for a table.
func (m *Model) captureVCenters(h int) []string {
	t := m.theme
	rows := m.vcenterCaptureRows()
	if len(rows) == 0 {
		return nil
	}
	now := m.now()
	// The heading and the gap under the table take two rows.
	h -= 2
	if h < min(len(rows), 3) {
		parts := make([]string, 0, len(rows))
		for _, v := range rows {
			if !v.configured {
				continue
			}
			part := v.Name + " " + captureWhen(v.LastSuccess, now, false)
			if v.LastFailed && !v.LastSuccess.IsZero() {
				part += " ! failed"
			}
			parts = append(parts, part)
		}
		return []string{truncate("  "+t.header.Render("LAST SUCCESS")+"  "+t.text.Render(strings.Join(parts, " · ")), m.width)}
	}
	hidden := 0
	if len(rows) > h {
		hidden = len(rows) - h + 1
		rows = rows[:h-1]
	}
	nameW := len("VCENTER")
	for _, v := range rows {
		nameW = max(nameW, min(len([]rune(v.Name)), 24))
	}
	whenW := 16
	full := m.width >= runsDetailMinWidth
	if full {
		whenW = 28
	}
	lines := []string{t.header.Render(truncate("  "+pad("VCENTER", nameW, false)+"  "+pad("LAST SUCCESS", whenW, false)+"  CAPTURES", m.width))}
	for _, v := range rows {
		line := "  " + t.text.Render(pad(v.Name, nameW, false)+"  "+pad(captureWhen(v.LastSuccess, now, full), whenW, false)+"  "+pad(fmt.Sprint(v.Kept), len("CAPTURES"), true))
		style := t.dim
		if v.needsAttention() {
			style = t.warn
		}
		note, short := v.note()
		if nameW+whenW+16+len(note) > m.width {
			note = short
		}
		lines = append(lines, truncate(line+"  "+style.Render(note), m.width))
	}
	if hidden > 0 {
		lines = append(lines, t.dim.Render(fmt.Sprintf("  +%d more", hidden)))
	}
	return append(lines, "")
}

// captureWhen is a capture's local start time, by day while that is easier to
// read than a date, and with its age after that where age is set.
func captureWhen(at, now time.Time, age bool) string {
	if at.IsZero() {
		return "never"
	}
	at, now = at.Local(), now.Local()
	switch at.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return "today " + at.Format("15:04")
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return "yesterday " + at.Format("15:04")
	}
	when := at.Format("2006-01-02 15:04")
	if days := int(now.Sub(at).Hours() / 24); age && days > 0 {
		when += fmt.Sprintf(" (%dd ago)", days)
	}
	return when
}
