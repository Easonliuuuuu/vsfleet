package assessment

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// TrendOptions controls historical windows. A zero limit means unlimited;
// callers generally leave it at 30 to match the CLI default.
type TrendOptions struct {
	FromID         int64
	ToID           int64
	Since          time.Time
	Limit          int
	IncludePartial bool
	Contexts       []string
	selectedRuns   []Run // Non-nil only for a frozen History window.
}

type ChurnPoint struct {
	Run      Run `json:"run"`
	VMCount  int `json:"vm_count"`
	Appeared int `json:"appeared"`
	Vanished int `json:"vanished"`
	Moved    int `json:"moved"`
	Modified int `json:"modified"`
}

type TrendWindow struct {
	FromRunID      int64 `json:"from_run_id,omitempty"`
	ToRunID        int64 `json:"to_run_id,omitempty"`
	Limit          int   `json:"limit"`
	IncludePartial bool  `json:"include_partial"`
}

type ChurnTrend struct {
	SchemaVersion int             `json:"schema_version"`
	Window        TrendWindow     `json:"window"`
	Coverage      []CoverageIssue `json:"coverage"`
	Points        []ChurnPoint    `json:"points"`
}

type SnapshotTrendPoint struct {
	Run       Run           `json:"run"`
	Total     int           `json:"total"`
	Stale     int           `json:"stale"`
	OldestAge time.Duration `json:"oldest_age"`
	MaxAge    time.Duration `json:"max_age"`
}

type SnapshotTrend struct {
	SchemaVersion int                  `json:"schema_version"`
	Window        TrendWindow          `json:"window"`
	OlderThan     time.Duration        `json:"older_than"`
	Coverage      []CoverageIssue      `json:"coverage"`
	Points        []SnapshotTrendPoint `json:"points"`
}

// CapacityValue is nullable in JSON when a source did not report a metric;
// zero is a real value and is never used as an unknown sentinel.
type CapacityValue struct {
	Value *float64 `json:"value"`
	Unit  string   `json:"unit"`
}

type CapacityPoint struct {
	Run                Run      `json:"run"`
	CPUCapacity        *float64 `json:"cpu_capacity"`
	CPUUsed            *float64 `json:"cpu_used"`
	CPUUtilization     *float64 `json:"cpu_utilization_percent"`
	MemoryCapacity     *float64 `json:"memory_capacity"`
	MemoryUsed         *float64 `json:"memory_used"`
	MemoryUtilization  *float64 `json:"memory_utilization_percent"`
	StorageCapacity    *float64 `json:"storage_capacity"`
	StorageUsed        *float64 `json:"storage_used"`
	StorageFree        *float64 `json:"storage_free"`
	StorageUtilization *float64 `json:"storage_utilization_percent"`
}

type CapacitySeries struct {
	Kind   string          `json:"kind"`
	Scope  string          `json:"scope"` // estate, context, or resource
	Name   string          `json:"name"`
	Points []CapacityPoint `json:"points"`
}

type CapacityTrend struct {
	SchemaVersion int               `json:"schema_version"`
	Window        TrendWindow       `json:"window"`
	Kinds         []string          `json:"kinds"`
	Units         map[string]string `json:"units"`
	Coverage      []CoverageIssue   `json:"coverage"`
	Series        []CapacitySeries  `json:"series"`
}

type ReportCoverage struct {
	Context   string `json:"context"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	ItemCount int    `json:"item_count"`
	Error     string `json:"error,omitempty"`
}

type AssessmentReport struct {
	SchemaVersion     int               `json:"schema_version"`
	Run               Run               `json:"run"`
	Coverage          []ReportCoverage  `json:"coverage"`
	VMCount           int               `json:"vm_count"`
	HostCount         int               `json:"host_count"`
	ClusterCount      int               `json:"cluster_count"`
	DatastoreCount    int               `json:"datastore_count"`
	SnapshotTotal     int               `json:"snapshot_total"`
	SnapshotStale     int               `json:"snapshot_stale"`
	HostCapacity      CapacityPoint     `json:"host_capacity"`
	ClusterCapacity   CapacityPoint     `json:"cluster_capacity"`
	DatastoreCapacity CapacityPoint     `json:"datastore_capacity"`
	Units             map[string]string `json:"units"`
	Warnings          []string          `json:"warnings,omitempty"`
}

// eligibleTrendRuns returns runs matching status, --from, --to, and --since,
// sorted oldest-first. It deliberately does not apply --limit: the limit is
// applied after context presence is known so it counts assessments that
// actually contribute to the trend.
func (s *Store) eligibleTrendRuns(ctx context.Context, opts TrendOptions) ([]Run, error) {
	if opts.Limit < 0 {
		return nil, fmt.Errorf("trend limit cannot be negative")
	}
	if opts.FromID != 0 && opts.ToID != 0 && opts.FromID > opts.ToID {
		return nil, fmt.Errorf("trend window --from must not be after --to")
	}
	runs, err := s.Runs(ctx)
	if err != nil {
		return nil, err
	}
	filtered := make([]Run, 0, len(runs))
	for _, run := range runs {
		if !opts.IncludePartial && run.Status != RunComplete {
			continue
		}
		if opts.IncludePartial && run.Status != RunComplete && run.Status != RunPartial {
			continue
		}
		if opts.FromID != 0 && run.ID < opts.FromID {
			continue
		}
		if opts.ToID != 0 && run.ID > opts.ToID {
			continue
		}
		if !opts.Since.IsZero() && run.StartedAt.Before(opts.Since) {
			continue
		}
		filtered = append(filtered, run)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].StartedAt.Before(filtered[j].StartedAt) })
	return filtered, nil
}

func limitTrendRuns(runs []Run, limit int) []Run {
	if limit > 0 && len(runs) > limit {
		return runs[len(runs)-limit:]
	}
	return runs
}

// normalizeContexts trims surrounding whitespace, lower-cases for
// case-insensitive matching, and de-duplicates the requested context
// selectors. A blank selector is a usage error rather than a silent no-op.
func normalizeContexts(contexts []string) ([]string, error) {
	out := make([]string, 0, len(contexts))
	seen := make(map[string]bool, len(contexts))
	for _, raw := range contexts {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			return nil, fmt.Errorf("capture context selector must not be blank")
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out, nil
}

// contextPresent reports whether a run recorded usable evidence for a context.
// A successful or empty VM collection is present evidence; a failed collection
// counts only when partial runs are explicitly included, and then stays visible
// as a coverage warning downstream rather than a zero observation.
func contextPresent(c ContextRun, includePartial bool) bool {
	switch {
	case Successful(c.VMStatus):
		return true
	case includePartial && c.VMStatus != "" && c.VMStatus != "running":
		return true
	default:
		return false
	}
}

// contributingTrendRuns resolves the historical window for a scoped trend
// query. It applies the status/window/since filters, then, when one or more
// contexts are requested, validates every requested name against the contexts
// recorded anywhere in that eligible window (an unknown name is a hard error),
// drops runs that did not record any requested context, and only then applies
// --limit so the limit counts contributing assessments. With no context
// requested the behaviour is unchanged: the eligible window, limited.
func (s *Store) contributingTrendRuns(ctx context.Context, opts TrendOptions) ([]Run, error) {
	if opts.selectedRuns != nil {
		return opts.selectedRuns, nil
	}
	eligible, err := s.eligibleTrendRuns(ctx, opts)
	if err != nil {
		return nil, err
	}
	wanted, err := normalizeContexts(opts.Contexts)
	if err != nil {
		return nil, err
	}
	if len(wanted) == 0 {
		return limitTrendRuns(eligible, opts.Limit), nil
	}

	known := make(map[string]bool)
	presenceByRun := make([]map[string]bool, len(eligible))
	for i, run := range eligible {
		contexts, err := s.ContextRuns(ctx, run.ID)
		if err != nil {
			return nil, err
		}
		present := make(map[string]bool, len(contexts))
		for _, c := range contexts {
			name := strings.ToLower(strings.TrimSpace(c.Name))
			known[name] = true
			if contextPresent(c, opts.IncludePartial) {
				present[name] = true
			}
		}
		presenceByRun[i] = present
	}

	var unknown []string
	for _, name := range wanted {
		if !known[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("%w(s): %s", ErrUnknownStoredContext, strings.Join(unknown, ", "))
	}

	contributing := make([]Run, 0, len(eligible))
	for i, run := range eligible {
		for _, name := range wanted {
			if presenceByRun[i][name] {
				contributing = append(contributing, run)
				break
			}
		}
	}
	return limitTrendRuns(contributing, opts.Limit), nil
}

// filterCoverageContexts keeps only coverage issues attributable to one of the
// selected contexts. Unscoped queries keep every issue.
func filterCoverageContexts(issues []CoverageIssue, contexts []string) []CoverageIssue {
	if len(contexts) == 0 {
		return issues
	}
	out := make([]CoverageIssue, 0, len(issues))
	for _, issue := range issues {
		if trendContextAllowed(issue.Context, contexts) {
			out = append(out, issue)
		}
	}
	return out
}

// count adds up VM changes by what happened.
func (p *ChurnPoint) count(changes []VMChange) {
	for _, change := range changes {
		for _, kind := range change.Changes {
			switch kind {
			case "appeared":
				p.Appeared++
			case "vanished":
				p.Vanished++
			case "moved":
				p.Moved++
			case "modified":
				p.Modified++
			}
		}
	}
}

func (s *Store) ChurnTrend(ctx context.Context, opts TrendOptions) (ChurnTrend, error) {
	runs, err := s.contributingTrendRuns(ctx, opts)
	if err != nil {
		return ChurnTrend{}, err
	}
	trend := ChurnTrend{SchemaVersion: 1, Window: trendWindow(opts, runs), Coverage: make([]CoverageIssue, 0), Points: make([]ChurnPoint, 0, len(runs))}
	var previous int64
	for _, run := range runs {
		vms, contexts, err := s.loadVMs(ctx, run.ID)
		if err != nil {
			return ChurnTrend{}, err
		}
		count := 0
		for id, c := range contexts {
			if !Successful(c.VMStatus) || !trendContextAllowed(c.Name, opts.Contexts) {
				continue
			}
			count += len(vms[id])
		}
		point := ChurnPoint{Run: run, VMCount: count}
		if previous != 0 {
			d, err := s.Diff(ctx, previous, run.ID, false)
			if err != nil {
				return ChurnTrend{}, err
			}
			point.count(slices.DeleteFunc(d.VMs, func(change VMChange) bool {
				return !trendContextAllowed(change.Context, opts.Contexts)
			}))
			trend.Coverage = append(trend.Coverage, filterCoverageContexts(d.Coverage, opts.Contexts)...)
		}
		trend.Points = append(trend.Points, point)
		previous = run.ID
	}
	return trend, nil
}

func (s *Store) SnapshotTrend(ctx context.Context, opts TrendOptions, olderThan time.Duration) (SnapshotTrend, error) {
	if olderThan <= 0 {
		olderThan = 30 * 24 * time.Hour
	}
	runs, err := s.contributingTrendRuns(ctx, opts)
	if err != nil {
		return SnapshotTrend{}, err
	}
	trend := SnapshotTrend{SchemaVersion: 1, Window: trendWindow(opts, runs), OlderThan: olderThan, Coverage: make([]CoverageIssue, 0), Points: make([]SnapshotTrendPoint, 0, len(runs))}
	for _, run := range runs {
		contextRuns, err := s.ContextRuns(ctx, run.ID)
		if err != nil {
			return SnapshotTrend{}, err
		}
		for _, contextRun := range contextRuns {
			if !trendContextAllowed(contextRun.Name, opts.Contexts) {
				continue
			}
			if contextRun.VMStatus != "success" && contextRun.VMStatus != "empty" {
				trend.Coverage = append(trend.Coverage, CoverageIssue{Scope: "snapshot", Context: contextRun.Name, Message: "VM collection is not complete: " + cmp.Or(contextRun.Error, contextRun.VMStatus)})
			} else if !ContextComplete(contextRun, []string{"snapshot"}) {
				trend.Coverage = append(trend.Coverage, CoverageIssue{Scope: "snapshot", Context: contextRun.Name, Message: "snapshot evidence was not collected: " + CoverageReason([]ContextRun{contextRun}, contextRun.Name, []string{"snapshot"})})
			}
		}
		ages, err := s.snapshotAges(ctx, run.ID, 0)
		if err != nil {
			return SnapshotTrend{}, err
		}
		point := SnapshotTrendPoint{Run: run}
		for _, age := range ages {
			if !trendContextAllowed(age.Context, opts.Contexts) {
				continue
			}
			point.Total++
			if age.Age >= olderThan {
				point.Stale++
			}
			if age.Age > point.MaxAge {
				point.MaxAge = age.Age
			}
		}
		point.OldestAge = point.MaxAge
		trend.Points = append(trend.Points, point)
	}
	return trend, nil
}

func trendContextAllowed(name string, contexts []string) bool {
	if len(contexts) == 0 {
		return true
	}
	for _, allowed := range contexts {
		if strings.EqualFold(strings.TrimSpace(allowed), name) {
			return true
		}
	}
	return false
}

func (s *Store) CapacityTrend(ctx context.Context, opts TrendOptions, kinds []string) (CapacityTrend, error) {
	if len(kinds) == 0 {
		kinds = []string{"host", "cluster", "datastore"}
	}
	runs, err := s.contributingTrendRuns(ctx, opts)
	if err != nil {
		return CapacityTrend{}, err
	}
	trend := CapacityTrend{SchemaVersion: 1, Window: trendWindow(opts, runs), Kinds: append([]string(nil), kinds...), Units: map[string]string{"cpu_capacity": "MHz (host/cluster)", "cpu_used": "MHz", "cpu_utilization_percent": "%", "memory_capacity": "MB", "memory_used": "MB", "memory_utilization_percent": "%", "storage_capacity": "bytes", "storage_used": "bytes", "storage_free": "bytes", "storage_utilization_percent": "%"}, Coverage: make([]CoverageIssue, 0)}
	for _, kind := range kinds {
		kind = strings.ToLower(strings.TrimSpace(kind))
		if kind == "all" {
			continue
		}
		series := make(map[string]*CapacitySeries)
		perRun := make([][]storedResource, len(runs))
		recordedPerRun := make([]map[string]bool, len(runs))
		contextNames := make(map[string]bool)
		resourceNames := make(map[string]bool)
		for runIndex, run := range runs {
			data, err := s.loadResources(ctx, run.ID)
			if err != nil {
				return CapacityTrend{}, err
			}
			recorded := recordedResourceContexts(data.Coverage)
			recordedPerRun[runIndex] = recorded
			for _, key := range sortedCoverageKeys(data.Coverage) {
				collection := data.Coverage[key]
				contextName := strings.TrimSuffix(key, "\x00"+collection.Kind)
				if !trendContextAllowed(contextName, opts.Contexts) {
					continue
				}
				if collection.Kind == kind && collection.Status != "success" && collection.Status != "empty" {
					trend.Coverage = append(trend.Coverage, CoverageIssue{Scope: "trend", Context: contextName, Message: fmt.Sprintf("%s collection %s: %s", collection.Kind, collection.Status, cmp.Or(collection.Error, "incomplete"))})
				}
			}
			if len(opts.Contexts) == 0 {
				if !hasCoverageKind(data.Coverage, kind) {
					trend.Coverage = append(trend.Coverage, CoverageIssue{Scope: "trend", Context: "run " + fmt.Sprint(run.ID), Message: kind + " collection was not recorded"})
				}
			} else {
				for _, contextName := range missingKindContexts(recorded, data.Coverage, kind, opts.Contexts) {
					trend.Coverage = append(trend.Coverage, CoverageIssue{Scope: "trend", Context: contextName, Message: fmt.Sprintf("run %d %s collection was not recorded", run.ID, kind)})
				}
			}
			runResources := make([]storedResource, 0, len(data.ByKind[kind]))
			for _, resource := range data.ByKind[kind] {
				if trendContextAllowed(resource.observation.Context, opts.Contexts) {
					runResources = append(runResources, resource)
					contextNames[resource.observation.Context] = true
					resourceNames[resource.observation.Context+"/"+resource.observation.Name] = true
				}
			}
			perRun[runIndex] = runResources
		}
		for i, run := range runs {
			appendCapacityPoint(series, kind, "estate", "", run, capacityForResources(kind, perRun[i], "estate", ""))
		}
		contextsSorted := make([]string, 0, len(contextNames))
		for name := range contextNames {
			contextsSorted = append(contextsSorted, name)
		}
		sort.Strings(contextsSorted)
		for _, contextName := range contextsSorted {
			for i, run := range runs {
				if !recordedPerRun[i][contextName] {
					continue
				}
				appendCapacityPoint(series, kind, "context", contextName, run, capacityForResources(kind, filterResourcesContext(perRun[i], contextName), "context", contextName))
			}
		}
		resourcesSorted := make([]string, 0, len(resourceNames))
		for name := range resourceNames {
			resourcesSorted = append(resourcesSorted, name)
		}
		sort.Strings(resourcesSorted)
		for _, resourceName := range resourcesSorted {
			parts := strings.SplitN(resourceName, "/", 2)
			contextName, name := parts[0], parts[len(parts)-1]
			for i, run := range runs {
				if !recordedPerRun[i][contextName] {
					continue
				}
				appendCapacityPoint(series, kind, "resource", resourceName, run, capacityForResources(kind, filterResourcesName(perRun[i], contextName, name), "resource", name))
			}
		}
		keys := make([]string, 0, len(series))
		for key := range series {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			scope := func(key string) string { return strings.SplitN(key, "\x00", 2)[0] }
			rank := func(scope string) int {
				switch scope {
				case "estate":
					return 0
				case "context":
					return 1
				default:
					return 2
				}
			}
			li, lj := rank(scope(keys[i])), rank(scope(keys[j]))
			if li != lj {
				return li < lj
			}
			return keys[i] < keys[j]
		})
		for _, key := range keys {
			trend.Series = append(trend.Series, *series[key])
		}
	}
	return trend, nil
}

func filterResourcesContext(resources []storedResource, contextName string) []storedResource {
	var out []storedResource
	for _, resource := range resources {
		if resource.observation.Context == contextName {
			out = append(out, resource)
		}
	}
	return out
}

// recordedResourceContexts returns the set of context names that recorded at
// least one resource collection in a run. A context with only empty
// collections still counts as recorded: its zero values are real evidence.
func recordedResourceContexts(coverage map[string]CollectionRun) map[string]bool {
	out := make(map[string]bool)
	for key, collection := range coverage {
		out[strings.TrimSuffix(key, "\x00"+collection.Kind)] = true
	}
	return out
}

// missingKindContexts lists selected contexts that recorded a run but not the
// requested resource kind, so a scoped trend can flag the exact gap.
func missingKindContexts(recorded map[string]bool, coverage map[string]CollectionRun, kind string, contexts []string) []string {
	var out []string
	for contextName := range recorded {
		if !trendContextAllowed(contextName, contexts) {
			continue
		}
		if _, ok := coverage[contextName+"\x00"+kind]; !ok {
			out = append(out, contextName)
		}
	}
	sort.Strings(out)
	return out
}

func filterResourcesName(resources []storedResource, contextName, name string) []storedResource {
	var out []storedResource
	for _, resource := range resources {
		if resource.observation.Context == contextName && resource.observation.Name == name {
			out = append(out, resource)
		}
	}
	return out
}

func trendWindow(opts TrendOptions, runs []Run) TrendWindow {
	w := TrendWindow{Limit: opts.Limit, IncludePartial: opts.IncludePartial}
	if len(runs) > 0 {
		w.FromRunID, w.ToRunID = runs[0].ID, runs[len(runs)-1].ID
	}
	return w
}

func (s *Store) Report(ctx context.Context, runID int64, olderThan time.Duration) (AssessmentReport, error) {
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return AssessmentReport{}, err
	}
	if olderThan <= 0 {
		olderThan = 30 * 24 * time.Hour
	}
	report := AssessmentReport{SchemaVersion: 1, Run: run, Units: map[string]string{"cpu_capacity": "MHz", "cpu_used": "MHz", "cpu_utilization_percent": "%", "memory_capacity": "MB", "memory_used": "MB", "memory_utilization_percent": "%", "storage_capacity": "bytes", "storage_used": "bytes", "storage_free": "bytes", "storage_utilization_percent": "%"}}
	vms, contexts, err := s.loadVMs(ctx, runID)
	if err != nil {
		return report, err
	}
	for id, c := range contexts {
		if Successful(c.VMStatus) {
			report.VMCount += len(vms[id])
		}
	}
	resources, err := s.loadResources(ctx, runID)
	if err != nil {
		return report, err
	}
	for _, contextRun := range contexts {
		vmCoverageRecorded := false
		for _, collection := range contextRun.Collections {
			if collection.Kind == "vm" {
				vmCoverageRecorded = true
			}
			report.Coverage = append(report.Coverage, ReportCoverage{Context: contextRun.Name, Kind: collection.Kind, Status: collection.Status, ItemCount: collection.ItemCount, Error: collection.Error})
			if collection.Status != "success" && collection.Status != "empty" {
				report.Warnings = append(report.Warnings, fmt.Sprintf("%s %s collection: %s", contextRun.Name, collection.Kind, cmp.Or(collection.Error, collection.Status)))
			}
		}
		if !vmCoverageRecorded && !Successful(contextRun.VMStatus) {
			report.Coverage = append(report.Coverage, ReportCoverage{Context: contextRun.Name, Kind: "vm", Status: contextRun.VMStatus, Error: contextRun.Error})
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s VM collection: %s", contextRun.Name, cmp.Or(contextRun.Error, contextRun.VMStatus)))
		}
	}
	sort.Slice(report.Coverage, func(i, j int) bool {
		if report.Coverage[i].Context != report.Coverage[j].Context {
			return report.Coverage[i].Context < report.Coverage[j].Context
		}
		return report.Coverage[i].Kind < report.Coverage[j].Kind
	})
	for kind, values := range resources.ByKind {
		switch kind {
		case "host":
			report.HostCount = len(values)
			report.HostCapacity = capacityForResources(kind, values, "estate", "")
		case "cluster":
			report.ClusterCount = len(values)
			report.ClusterCapacity = capacityForResources(kind, values, "estate", "")
		case "datastore":
			report.DatastoreCount = len(values)
			report.DatastoreCapacity = capacityForResources(kind, values, "estate", "")
		}
	}
	ages, err := s.snapshotAges(ctx, runID, 0)
	if err != nil {
		return report, err
	}
	report.SnapshotTotal = len(ages)
	for _, age := range ages {
		if age.Age >= olderThan {
			report.SnapshotStale++
		}
	}
	infraCoverage := false
	for _, coverage := range report.Coverage {
		if coverage.Kind == "host" || coverage.Kind == "cluster" || coverage.Kind == "datastore" {
			infraCoverage = true
			break
		}
	}
	if !infraCoverage {
		report.Warnings = append(report.Warnings, "infrastructure collection coverage is unavailable for this run")
	}
	return report, nil
}

// ReportForContexts returns the point-in-time report restricted to selected
// contexts. The run metadata remains the original immutable run metadata.
func (s *Store) ReportForContexts(ctx context.Context, runID int64, olderThan time.Duration, selectors []string) (AssessmentReport, error) {
	report, err := s.Report(ctx, runID, olderThan)
	if err != nil {
		return AssessmentReport{}, err
	}
	contexts, err := s.ContextRuns(ctx, runID)
	if err != nil {
		return AssessmentReport{}, err
	}
	selected, err := ValidateStoredContexts(selectors, contexts)
	if err != nil {
		return AssessmentReport{}, err
	}
	if len(selected) == 0 {
		return report, nil
	}
	vms, contextRuns, err := s.loadVMs(ctx, runID)
	if err != nil {
		return AssessmentReport{}, err
	}
	report.VMCount = 0
	for id, contextRun := range contextRuns {
		if contextSelected(contextRun.Name, selected) && Successful(contextRun.VMStatus) {
			report.VMCount += len(vms[id])
		}
	}
	resources, err := s.loadResources(ctx, runID)
	if err != nil {
		return AssessmentReport{}, err
	}
	filterResourceRunData(resources, selected)
	report.HostCount, report.ClusterCount, report.DatastoreCount = 0, 0, 0
	for kind, values := range resources.ByKind {
		switch kind {
		case "host":
			report.HostCount = len(values)
			report.HostCapacity = capacityForResources(kind, values, "estate", "")
		case "cluster":
			report.ClusterCount = len(values)
			report.ClusterCapacity = capacityForResources(kind, values, "estate", "")
		case "datastore":
			report.DatastoreCount = len(values)
			report.DatastoreCapacity = capacityForResources(kind, values, "estate", "")
		}
	}
	report.Coverage = report.Coverage[:0]
	for _, contextRun := range contexts {
		if !contextSelected(contextRun.Name, selected) {
			continue
		}
		vmRecorded := false
		for _, collection := range contextRun.Collections {
			if collection.Kind == "vm" {
				vmRecorded = true
			}
			report.Coverage = append(report.Coverage, ReportCoverage{Context: contextRun.Name, Kind: collection.Kind, Status: collection.Status, ItemCount: collection.ItemCount, Error: collection.Error})
		}
		if !vmRecorded && !Successful(contextRun.VMStatus) {
			report.Coverage = append(report.Coverage, ReportCoverage{Context: contextRun.Name, Kind: "vm", Status: contextRun.VMStatus, Error: contextRun.Error})
		}
	}
	sort.Slice(report.Coverage, func(i, j int) bool {
		if report.Coverage[i].Context != report.Coverage[j].Context {
			return report.Coverage[i].Context < report.Coverage[j].Context
		}
		return report.Coverage[i].Kind < report.Coverage[j].Kind
	})
	ages, err := s.SnapshotAgesForContexts(ctx, runID, 0, selected)
	if err != nil {
		return AssessmentReport{}, err
	}
	if olderThan <= 0 {
		olderThan = 30 * 24 * time.Hour
	}
	report.SnapshotTotal, report.SnapshotStale = len(ages), 0
	for _, age := range ages {
		if age.Age >= olderThan {
			report.SnapshotStale++
		}
	}
	filteredWarnings := report.Warnings[:0]
	for _, warning := range report.Warnings {
		keep := true
		for _, contextRun := range contexts {
			if !contextSelected(contextRun.Name, selected) && strings.HasPrefix(warning, contextRun.Name+" ") {
				keep = false
				break
			}
		}
		if keep {
			filteredWarnings = append(filteredWarnings, warning)
		}
	}
	report.Warnings = filteredWarnings
	return report, nil
}

func appendCapacityPoint(series map[string]*CapacitySeries, kind, scope, name string, run Run, point CapacityPoint) {
	key := scope + "\x00" + name
	if series[key] == nil {
		series[key] = &CapacitySeries{Kind: kind, Scope: scope, Name: name}
	}
	point.Run = run
	series[key].Points = append(series[key].Points, point)
}

func capacityForResources(kind string, resources []storedResource, _ string, _ string) CapacityPoint {
	point := CapacityPoint{}
	var cpuCap, cpuUsed, memCap, memUsed, storageCap, storageFree float64
	var cpuCapOK, cpuUsedOK, memCapOK, memUsedOK, storageCapOK, storageFreeOK bool
	for _, resource := range resources {
		resCPUCapOK := false
		if resource.observation.CPUCapacity != nil {
			cpuCap += *resource.observation.CPUCapacity
			resCPUCapOK = true
			cpuCapOK = true
		}
		resCPUUsedOK := false
		if resource.observation.CPUUsed != nil {
			cpuUsed += *resource.observation.CPUUsed
			resCPUUsedOK = true
			cpuUsedOK = true
		}
		resMemCapOK := false
		if resource.observation.MemoryCapacity != nil {
			memCap += *resource.observation.MemoryCapacity
			resMemCapOK = true
			memCapOK = true
		}
		resMemUsedOK := false
		if resource.observation.MemoryUsed != nil {
			memUsed += *resource.observation.MemoryUsed
			resMemUsedOK = true
			memUsedOK = true
		}
		resStorageCapOK := false
		if resource.observation.StorageCapacity != nil {
			storageCap += *resource.observation.StorageCapacity
			resStorageCapOK = true
			storageCapOK = true
		}
		resStorageFreeOK := false
		if resource.observation.StorageFree != nil {
			storageFree += *resource.observation.StorageFree
			resStorageFreeOK = true
			storageFreeOK = true
		}
		var m map[string]any
		if json.Unmarshal(resource.observation.Payload, &m) != nil {
			continue
		}
		if kind == "host" || kind == "cluster" {
			if !resCPUCapOK {
				if kind == "host" {
					if n, ok := hostCPUCapacity(m); ok {
						cpuCap += n
						cpuCapOK = true
					}
				} else {
					if n, ok := numberField(m, "total_cpu_mhz"); ok {
						cpuCap += n
						cpuCapOK = true
					}
				}
			}
			if !resCPUUsedOK {
				if n, ok := numberField(m, "cpu_usage_mhz"); ok {
					cpuUsed += n
					cpuUsedOK = true
				}
			}
			memKey := "memory_mb"
			if kind == "cluster" {
				memKey = "total_memory_mb"
			}
			if !resMemCapOK {
				if n, ok := numberField(m, memKey); ok {
					memCap += n
					memCapOK = true
				}
			}
			if !resMemUsedOK {
				if n, ok := numberField(m, "memory_usage_mb"); ok {
					memUsed += n
					memUsedOK = true
				}
			}
		}
		if kind == "datastore" {
			if !resStorageCapOK {
				if n, ok := numberField(m, "capacity_bytes"); ok {
					storageCap += n
					storageCapOK = true
				}
			}
			if !resStorageFreeOK {
				if n, ok := numberField(m, "free_bytes"); ok {
					storageFree += n
					storageFreeOK = true
				}
			}
		}
	}
	if cpuCapOK {
		point.CPUCapacity = floatPtr(cpuCap)
	}
	if cpuUsedOK {
		point.CPUUsed = floatPtr(cpuUsed)
	}
	if memCapOK {
		point.MemoryCapacity = floatPtr(memCap)
	}
	if memUsedOK {
		point.MemoryUsed = floatPtr(memUsed)
	}
	if storageCapOK {
		point.StorageCapacity = floatPtr(storageCap)
	}
	if storageFreeOK {
		point.StorageFree = floatPtr(storageFree)
	}
	if storageCapOK && storageFreeOK {
		used := storageCap - storageFree
		point.StorageUsed = floatPtr(used)
	}
	if cpuCapOK && cpuUsedOK && cpuCap > 0 {
		point.CPUUtilization = floatPtr(cpuUsed / cpuCap * 100)
	}
	if memCapOK && memUsedOK && memCap > 0 {
		point.MemoryUtilization = floatPtr(memUsed / memCap * 100)
	}
	if storageCapOK && storageFreeOK && storageCap > 0 {
		point.StorageUtilization = floatPtr((storageCap - storageFree) / storageCap * 100)
	}
	return point
}

func hostCPUCapacity(m map[string]any) (float64, bool) {
	if total, ok := numberField(m, "total_cpu_mhz"); ok && total > 0 {
		return total, true
	}
	cores, okCores := numberField(m, "cpu_cores")
	mhz, okMhz := numberField(m, "cpu_mhz")
	if okCores && okMhz && cores > 0 && mhz > 0 {
		return cores * mhz, true
	}
	if okMhz && mhz > 0 {
		return mhz, true
	}
	return 0, false
}

func resourceMetrics(kind string, payload json.RawMessage) [6]any {
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil {
		return [6]any{}
	}
	var metrics [6]any
	if kind == "host" {
		if cap, ok := hostCPUCapacity(m); ok {
			metrics[0] = cap
		}
		metrics[1] = m["cpu_usage_mhz"]
		metrics[2], metrics[3] = m["memory_mb"], m["memory_usage_mb"]
	} else if kind == "cluster" {
		metrics[0], metrics[2] = m["total_cpu_mhz"], m["total_memory_mb"]
	} else if kind == "datastore" {
		metrics[4], metrics[5] = m["capacity_bytes"], m["free_bytes"]
	}
	return metrics
}

func numberField(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	n, ok2 := v.(float64)
	return n, ok && ok2
}

func floatPtr(v float64) *float64 { return &v }
