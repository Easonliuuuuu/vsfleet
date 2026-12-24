# Assessments and history

Assessments are explicit, read-only captures of VM, host, cluster, datastore,
and snapshot state. They are stored locally in SQLite and never sent back to
vCenter.

## Capture and inspect

```sh
vsfleet capture run --all-contexts
vsfleet capture run --all-contexts --browse-datastores
vsfleet capture run --all-contexts \
  --label nightly --note "pre-change baseline" --pin
vsfleet capture list
vsfleet describe capture latest
vsfleet describe vm billing --history --all-observations
```

Label recurring baselines and pin those you want to keep. Retention cleanup
preserves pinned runs; use `capture update <run> --unpin` before removing one.

## Compare runs

```sh
vsfleet capture diff previous latest
vsfleet capture diff nightly latest \
  --fail-on moved,vanished \
  --max-snapshot-age 30d \
  --require-complete
```

Diffs compare vCenters collected successfully in both runs, so an outage does
not appear as VM deletion. Exit code `2` means a requested drift-policy
violation; execution and selector errors return `1`.

Policy flags are command-line only. A scheduled job records its policy in the
invocation:

```sh
vsfleet capture run --all-contexts --label nightly
vsfleet capture diff nightly latest \
  --fail-on appeared,vanished,moved \
  --fail-on snapshot-created,snapshot-removed \
  --max-snapshot-age 30d --require-complete -o json > drift.json
```

Use `--include-runtime` when volatile power, guest, IP, VMware Tools, storage,
VM state (configuration status, last power-on, change version, the guest OS
VMware Tools reports, the guest operation states, the Tools version the host
bundles, whether HA protects the VM), host state (configuration status, quarantine, boot
time, a standard switch's free ports), datastore state (configuration status,
the VMs on it, its datastore cluster's free space) or the number of VMs on a
distributed switch should participate in a diff. A storage path that is lost
or goes dead is reported on every diff, and so is a change to a switch's or
port group's security, teaming, shaping or offload settings, and an alarm
that fires, changes colour or clears on a datastore.

### Imports and live captures

An RVTools import records fewer fields than a live capture, and records some
differently, so comparing the two reports differences between the sources
rather than changes to the estate. VM history follows a VM a live capture has
seen through live captures only; a VM known only from imports is followed
through those. `capture diff` with no capture, or one, picks a capture of the
same kind. Naming an import and a live capture still compares them, with a
warning.

## Snapshots, trends, and reports

```sh
vsfleet analyze snapshots --older-than 30d
vsfleet analyze churn
vsfleet analyze snapshots --trend --older-than 30d
vsfleet analyze capacity --trend --kind all
vsfleet describe capture latest
```

`analyze snapshots` measures each age at the capture it reads, not today, and
its first line names that capture and its date.

Trends show estate totals, then context and resource detail, for a window of
captures: from `--from`, or the start of history, up to `--run`, or the most
recent. They use complete assessments by default; `--include-partial`
includes partial runs.

### Scope stored evidence

[Trends](tui.md#trends) uses a calendar window. For one vCenter it
includes a capture when that site's VM, snapshot and datastore collections
succeeded or were empty, even if another site failed. The header, CPU and
memory also need host and cluster coverage. Incomplete local captures and
mismatched vCenter IDs count as skipped. Trends only forecasts accessible
datastores with usable space readings in the latest qualifying capture.
For all vCenters, Trends applies the same rule to each one and adds them up,
counting a datastore that several vCenters mount once. The CLI defaults to
complete runs.

`--context` scopes reports, diffs, exports, VM history and every
[`analyze`](commands.md#analyze) command. Without it, an analysis covers every
context the capture recorded, because its questions cross vCenters. Names come from the ledger, without current configuration,
and match case-insensitively after trimming whitespace.

- Blank names or names absent from every selected run return exit code `1`.
- A context on only one side of a diff produces a coverage warning, without
  inferred appeared/vanished changes.
- A diff compares each VM once per vCenter, however many contexts reach that
  vCenter. When both captures recorded some of the same contexts, only those
  are compared; when they share none, as after a rename, all of them are.
- `latest`, `previous` and a date pick among the captures that recorded every
  scoped context, so a newer capture of another vCenter does not hide them.
  An ID or label names its capture regardless. `describe capture` and
  `capture diff` resolve their arguments the same way.
- `capture diff` with no capture, or one, only pairs captures that share a
  context, because a pair that shares none compares nothing. With no capture it
  takes the newest such pair, passing over a newer capture that has no earlier
  capture to compare with, and fails if there is no such pair. Naming two
  captures compares them regardless, with coverage warnings.
- VM history judges a gap only by the captures of the scoped contexts. A
  capture through another context, even of the same vCenter, is not reported
  as `vanished`.
- Trends skip runs that did not record the context. `--limit` counts contributing
  runs only.
- A successful empty collection counts as zero; a failed collection produces
  a coverage warning.

Metadata and maintenance commands reject `--context`.

### Resource audit

The [resource audit](tui.md#trends) uses the same qualifying captures as
Trends. Allocations include powered-off VMs and exclude
templates. Cluster rows group by stored cluster name. VMs without one
appear under Unclustered. A rename can shift totals between rows.

Ratios use physical cores and installed RAM from all captured hosts,
including standalone hosts and hosts in maintenance. Missing hardware
readings suppress the affected ratio. Missing VM settings mark the
affected history as incomplete. One capture gives totals without growth.

Storage sums capacity minus free space once per datastore ID. Only
datastores with accessible, valid readings in every qualifying capture
contribute to the chart and growth ranking. A datastore added during
the interval can therefore appear in Trends without contributing
to audit growth.

### Capacity attribution and projection

```sh
vsfleet analyze capacity --since 30d --top 5
vsfleet analyze capacity --min-free 10 --min-free-bytes 500Gi -o json
```

Capacity growth uses used bytes (`capacity - free`) and records datastore
resizes separately. Contributors have an evidence level:

| Level | Basis |
| --- | --- |
| `exact` | Complete browse file-size deltas mapped through VM disk backing paths |
| `inferred` | Committed-storage delta for a VM on one datastore |
| `split` | Per-disk provisioned-capacity deltas for a VM spanning datastores |

Unresolved files remain file contributors. `unattributed` is the residual that
makes contributors sum to datastore growth.

Projection fits used bytes to usable history by linear least squares. It is
`unknown` with fewer than three points, under a day of history, non-shrinking
free space, or incomplete coverage. Sparse history, a weak fit, partial runs,
resizes, or pruning-like gaps produce `low-confidence`.

Shared backing identities merge datastores across vCenters; local datastores
stay context-scoped. JSON and stderr report missing coverage.

## Retention and recovery

```sh
vsfleet capture prune --older-than 90d          # dry-run
vsfleet capture prune --older-than 90d --execute
vsfleet db backup ./history-backup.db
vsfleet db restore ./history-backup.db --force
vsfleet db doctor
vsfleet capture delete <run> --force
```

Prune keeps pinned captures, the newest complete ones (`--keep-last`, two by
default), and each vCenter's latest readings however old they are, so a site you
rarely capture keeps its history. `--execute` also returns the freed space to
the disk, which briefly needs free space for a second copy of the database.

`x` on the TUI's [Captures page](tui.md#history-workspace) does the same. It
lists what would go, and what stays and why, before you confirm with `y`.

Capture, prune, backup, and restore use a fenced lease that permits one writer
at a time. Listing, diffing, and the TUI do not take it. Backups are consistent
SQLite snapshots; restore makes a safety copy before replacing the database.
Restoring into a capture database that holds no data yet needs no `--force`;
replacing existing history does.

The database defaults to `<user-config-dir>/vsfleet/history.db`. Override it
with `--db <path>` or `VSFLEET_DB`. It may contain operational
inventory, so protect it using normal host disk and backup controls.

<span id="bounds-and-impact"></span>
<span id="unknown-is-never-zero"></span>
<span id="sizing-signal"></span>
<span id="in-reports"></span>
<span id="validation-status"></span>

## VM performance history

See [vm performance history](performance.md) for collection, missing samples, and sizing signals.

<span id="health-findings"></span>

## Health and orphan checks

See [health and orphan checks](health.md) for health findings and orphan-disk evidence.

<span id="deterministic-exports"></span>
<span id="source-provenance-vsource"></span>
<span id="datastore-file-inventory-vfileinfo"></span>
<span id="importing-an-rvtools-export"></span>
<span id="rvtools-file-interoperability"></span>
<span id="guest-partitions-need-vmware-tools"></span>
<span id="resource-pools-are-export-evidence"></span>
<span id="host-storage-and-network-inventory"></span>
<span id="distributed-switch-inventory"></span>

## Inventory exports

See [inventory exports](exports.md) for XLSX and CSV workflows, worksheet coverage, and compatibility.

<span id="migration-readiness"></span>
<span id="vm-decommission-review"></span>
<span id="topology-and-dependency-queries"></span>
<span id="cross-cluster-network-readiness"></span>
<span id="destination-sizing-scenarios"></span>

## Migration and capacity planning

See [migration and capacity planning](planning.md) for migration readiness, dependencies, sizing, and decommission blockers.

<span id="metadata-exports-and-saved-reports"></span>
<span id="saved-report-definitions"></span>
<span id="workbook-sheet-and-sharing-profiles"></span>

## Tags and custom attributes

See [tags and custom attributes](metadata.md) for metadata exports and saved report definitions.

<span id="scoped-sharing-profiles-and-pseudonymization"></span>

## Sharing inventory

See [sharing inventory](sharing.md) for scoped export profiles and pseudonymization.
