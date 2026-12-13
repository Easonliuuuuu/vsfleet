package cli

import (
	"bytes"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/easonliuuuuu/vsfleet/internal/assessment"
	"github.com/easonliuuuuu/vsfleet/internal/demo"
	"github.com/easonliuuuuu/vsfleet/internal/report"
)

func exportHTML(cmd *cobra.Command, a *App, run, file string, force, sample bool, share shareFlags) error {
	switch share.profile {
	case "", report.ProfileSizingSummary, report.ProfileFullInventory:
	default:
		return fmt.Errorf("unknown HTML sharing profile %q", share.profile)
	}
	if err := share.validate("html"); err != nil {
		return err
	}
	var key []byte
	var err error
	if share.pseudonymize {
		key, err = readShareKey(share.keyFile, a.in())
		if err != nil {
			return err
		}
	}
	var store *assessment.Store
	if sample {
		service, closeStore, err := demo.NewBackend().AssessmentService()
		if err != nil {
			return fmt.Errorf("prepare sample captures: %w", err)
		}
		defer closeStore()
		store = service.Store
	} else {
		store, err = a.History()
		if err != nil {
			return err
		}
	}
	ctx, names := cmd.Context(), a.StoredContextNames()
	id, err := store.ResolveRunForContexts(ctx, run, names)
	if err != nil {
		return err
	}
	summary, err := store.ReportForContexts(ctx, id, captureStaleAge, names)
	if err != nil {
		return err
	}
	data, err := store.LoadExportDataForContexts(ctx, id, names)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := report.WriteHTML(&buf, summary, data, share.options(key), sample); err != nil {
		return err
	}
	if err := writeOutput(a.out(), file, buf.Bytes(), force); err != nil {
		return err
	}
	if file != "" {
		fmt.Fprintf(a.errOut(), "capture %d report written to %s\n", id, file)
	}
	return nil
}
