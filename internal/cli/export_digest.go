package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/health"
	"github.com/easonliuuuuu/vsfleet/internal/report"
)

func newExportDigestCommand(a *App) *cobra.Command {
	var run, base, file string
	var force, complete bool
	var fail []string
	cmd := &cobra.Command{
		Use: "digest", Short: "Write active health findings and capture changes as Markdown",
		Long: `Read a stored capture offline and compare it with the newest earlier
capture that shares a context. Without a baseline the digest shows current
health only. No notification is sent. Treat inventory names as sensitive.
A requested comparison policy exits 2 after writing the digest if it fails
or there is no baseline.`,
		Example: `  vsfleet export digest
  vsfleet export digest --base 41 --run 42 -n prod --file daily.md
  vsfleet export digest --require-complete --fail-on vanished`,
		Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			if a.json() {
				return fmt.Errorf("export digest writes Markdown and does not support -o json")
			}
			for _, rule := range fail {
				if !validPolicyRule(rule) {
					return fmt.Errorf("unknown --fail-on rule %q", rule)
				}
			}
			ctx, names := cmd.Context(), a.StoredContextNames()
			data, err := loadStoredRun(a, cmd, run)
			if err != nil {
				return err
			}
			s, err := a.History()
			if err != nil {
				return err
			}
			var baseID int64
			if cmd.Flags().Changed("base") {
				baseID, err = s.ResolveRunForContexts(ctx, base, names)
				if err != nil {
					return err
				}
				if baseID == data.Run.ID {
					return fmt.Errorf("--base and --run must select different captures")
				}
			} else {
				previous, ok, err := s.ComparableBase(ctx, data.Run, names)
				if err != nil {
					return err
				}
				if ok {
					baseID = previous.ID
				}
			}
			var diff assessment.Diff
			if baseID != 0 {
				diff, err = s.DiffForContexts(ctx, baseID, data.Run.ID, false, names)
				if err != nil {
					return err
				}
				if !diff.Base.StartedAt.Before(data.Run.StartedAt) {
					return fmt.Errorf("--base must precede --run")
				}
			}
			if complete || len(fail) > 0 {
				policy := assessment.EvaluatePolicy(diff, assessment.PolicyOptions{FailOn: fail, RequireComplete: complete})
				if baseID == 0 {
					policy = assessment.PolicyResult{Violations: []assessment.PolicyViolation{{Rule: "baseline", Message: "no earlier comparable capture"}}}
				}
				diff.Policy = &policy
			}
			h := health.Evaluate(data, health.Options{Thresholds: health.DefaultThresholds()})
			if err := writeOutput(a.out(), file, report.MarkdownDigest(data, h, diff), force); err != nil {
				return err
			}
			if diff.Policy != nil && !diff.Policy.Passed {
				return &policyExitError{violations: diff.Policy.Violations}
			}
			return nil
		}}
	addExportRunFlag(cmd, &run)
	f := cmd.Flags()
	f.StringVar(&base, "base", "", "earlier capture to compare by ID, label, previous or date")
	f.StringVar(&file, "file", "", "write Markdown to this file instead of stdout")
	f.BoolVar(&force, "force", false, "replace an existing --file")
	f.StringSliceVar(&fail, "fail-on", nil, "exit 2 on these capture diff change categories")
	f.BoolVar(&complete, "require-complete", false, "exit 2 unless both captures are complete and comparable")
	return cmd
}
