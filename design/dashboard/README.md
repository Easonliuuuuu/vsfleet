# Pane 0 design study

Open [preview.html](preview.html) locally in a browser. Select Performance
or Capacity, a terminal size and a data scenario. Toggle monochrome to
check labels and focus. The controls change the mockup. Terminal shortcuts
describe proposed interactions.

This is a design artifact for [the dashboard work](https://github.com/Easonliuuuuu/vsfleet/issues/652).
All readings, histories and site names are synthetic. The preview runs
offline and has no access to VSFleet. See [the TUI guide](../../docs/tui.md)
for shipped behavior.

## Review checkpoints

- **80×24** — check 17 warnings, two changed resources, partial coverage
  and capture age. Compare the inventory time with the chart sample time.
- **120×34 and 160×45** — check the extra chart detail, matched axes,
  cluster rows and allocation markers. The allocation scale spans 0–3×.
  Production needs an overflow indicator above 3×.
- **Sparse** — the charts shrink. Missing intervals stay visible. Capacity
  keeps the 30-day window and suggests 90 days for the 44-day-old capture.
- **First connection** — current usage and individual stores remain useful
  without stored evidence. Offer capture creation only when supported.

## Next session

Resume the existing dashboard worktree if still active. The study started
from `fix/dashboard-review` at `6353d7b`. No production Go changes are
part of the mockup milestone.

First check the preview in a browser for font alignment, color contrast
and scrolling. The cell checks do not verify browser rendering.

1. Prototype focus in the offline testbed. Compare directional panel
   navigation with the existing arrow keys for resource tabs and cluster
   selection. Keep Tab for the two pages, Enter for inspection and Esc for
   restoring position. Decide how to enter and leave a table before
   changing global bindings. Preserve F, D, C and H and label fleet capture scope.
2. Implement reusable cell layouts in focused files under `internal/tui`.
   Separate page state from `dashboardPerf.capacity`. Keep the current
   host sample alignment, VM counts and stale-result protection. Store
   structured counts in `dashboard_insights.go` so compact layouts can
   prioritize nonzero values. Keep separate evidence dates when they differ.
3. Implement Capacity with the existing history and audit services. Avoid
   loading the full audit just to show ratios. Match datastore identity
   within the selected site before comparing a forecast to current use.
   Show unknown when identity or coverage is uncertain.
4. Add a dedicated dashboard journey to `scripts/testbed` with synthetic
   fixtures, monochrome checks, 60×20 and minimum-size fallbacks, partial
   failure, no counters and scope changes. Follow [testing](../../docs/testing.md)
   and verify on the read-only lab. Recheck return state from History,
   cluster Trends and audit before consolidating any History workflows.

Keep data collection, navigation prototypes and visual review independently
testable. The mockups do not settle the final keyboard model.
