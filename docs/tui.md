# Terminal UI

Run `vsfleet` to browse inventory, switch vCenters, and inspect resources.
Press `?` on any screen for its keys.

## Browse screen

| Key | Action |
|---|---|
| `0` | Open the [dashboard](#vcenter-dashboard) |
| `1`–`7` | VMs, templates, hosts, clusters, datastores, networks, vApps |
| `h` / `l`, `←` / `→` | Previous/next resource tab |
| `k` / `j`, `↑` / `↓` | Previous/next row |
| `Enter` | Open selected resource |
| `c` | Manage contexts |
| `a` | Toggle current/all contexts |
| `/` | Filter table |
| `Tab` | Widen filter to estate search |
| `Esc` | Clear filter, restore view, or go up a folder |
| `s` / `S` | Open the [sort menu](#sorting) / reverse the sort |
| `r` / `R` | Reload current/all contexts |
| `d` | Diagnose selected row's vCenter |
| `space` / `t` on Networks | Fold switch / toggle tree and plain list |
| `t` on VMs or Templates | Toggle [folders](#browsing-by-folder) and plain list |
| `v` on Networks | Open [VLAN map](tui-network.md#vlan-map) |
| `H` | Open the dashboard at [Changes](#history-workspace) |
| `?` / `q` | Help / quit |

The selected row is marked `▸`, so it stays visible under `NO_COLOR`.

<span id="vm-detail-dashboard"></span>
<span id="detail-pane-actions"></span>
<span id="openssh-alias-discovery"></span>
<span id="destination-and-route"></span>
<span id="datastore-file-browser"></span>
<span id="real-vsphere-validation-gate"></span>
<span id="networks-and-switches"></span>
<span id="vlan-map"></span>
<span id="host-network-page"></span>
<span id="cluster-workspace"></span>

Other screens have their own pages: [VM dashboard](tui-vm.md),
[detail actions and SSH](tui-actions.md), [datastore browser](tui-storage.md),
and [networks and clusters](tui-network.md).

## vCenter dashboard

Press `0`. The dashboard has six pages, named under the tab bar. `Tab` and
`Shift+Tab` turn them:

| Page | Shows | Direct key |
|---|---|---|
| [Overview](#dashboard-overview) | What needs attention now | `0` |
| [Performance](#dashboard-pages) | CPU and memory charts for one vCenter | |
| [Trends](#trends) | Growth, fill dates and overcommitment | |
| [Changes](#history-workspace) | What changed between two captures | `H` or `D` |
| [Health](#history-workspace) | Findings, and migration readiness | `F` |
| [Captures](#history-workspace) | Every stored capture | `C` |

Overview and Performance read vCenter. The other four read
[stored captures](assessments.md).

These keys work on every page:

- `0`–`7` switch tabs.
- `c` chooses a vCenter, and `a` switches between it and all vCenters.
- `Esc` goes back to where you opened the page from.

### Overview {#dashboard-overview}

**Overview** starts with what needs attention:

- **vCenter alarms** are the alarms vCenter has triggered. Red and yellow
  come from vCenter, so changing an alarm's thresholds there changes them
  here. Objects with the same alarm share a row.
- **vsfleet checks** are critical findings from the latest capture that no
  alarm in the list covers.
- **Capacity** shows usage now, with the fullest cluster, standalone host or
  datastore. Its name is coloured when vCenter has an alarm for it.
- **Last 24 hours** charts CPU and memory for the whole vCenter.
- **Changed since** compares two stored captures.

Use `↑`/`↓` and `Enter` to open any line with an arrow, and `Esc` to come
back to it. The arrow names where it leads:

- A row lists its objects in their own tab.
- **→ All alarms** lists every alarm with its start time, including
  acknowledged ones, which the Overview only counts.
- **→ Health** lists every finding, including warnings.
- **→ Trends** shows growth, fill dates and overcommitment from stored captures.
- **→ Changes** lists what changed.

An account sees alarms only on objects it has access to. The Overview says
so when some hosts are hidden. A context limited to one datacenter does not
show alarms on vCenter itself. A custom or renamed alarm can appear beside
the check for the same problem.

### Performance {#dashboard-pages}

**Performance** charts CPU and memory utilization. Use `<` and `>` to
switch between 1h, 24h, 7d and 30d. Press `r` to refresh the charts.
While open, they refresh every 20 seconds, 5 minutes, 10 minutes and
10 minutes respectively, unless background refresh is disabled.

The dashboard reads host CPU and memory percentages from vCenter in
batches. Each interval weights reporting hosts by their current CPU or
memory capacity, including standalone hosts. This uses today's inventory,
so it cannot reconstruct earlier host membership or hardware changes.
Partial intervals include only reporting hosts. Empty intervals are gaps.
Each last reading shows its sample time in local time. If only some hosts
reported in that interval, the fraction beside it gives their count.
The read time above the charts is when the query ran. A missing counter
means the vCenter did not advertise that metric. A range with no samples
has no usable measurements for its requested interval.
Averages and peaks summarize
available interval averages when there is enough coverage. A failed refresh
keeps the previous charts and read time.

Below the charts, one gauge identifies the cluster or standalone host with
the highest reported CPU or memory percentage. Press `4` to compare
[cluster performance](tui-network.md#cluster-workspace) over the same
window. The cursor moves to that resource if it appears in the filtered
inventory. VMs without a matching runtime host appear in the unplaced count.

### All vCenters

Press `a` to compare vCenters and see the alarms of every loaded one.
Performance needs one vCenter, so this view leaves it out. Unloaded sites stay visible. Select a row
and press `Enter` to open that vCenter, or use `c` to choose a context.
On the Overview, use `r` to reload the selected vCenter or `R` to reload all.

## Filtering and searching

Press `/` to filter the current view by name. The query line also counts
matches elsewhere: `/ubuntu   0 VMs in prod · 2 in the estate — tab to widen`.
`Tab` searches every kind and vCenter in cached inventory; `Tab` again or
`Esc` narrows back. `↑`/`↓` move the selection while typing, and `Enter`
keeps it.

## Sorting

Press `s` to choose the order of the current tab. The menu lists the tab's
columns with a letter each: `s` then `m` sorts VMs by memory. Choosing the
current order again, or `r` in the menu, reverses it; `S` reverses it without
opening the menu.

| Tab | Sorts by |
|---|---|
| VMs | name, power, CPU, memory, IP address, host, datacenter |
| Templates | name, guest OS, CPU, memory, disk, datacenter |
| Hosts | name, state, cluster, CPU used, memory used, VMs, version |
| Clusters | name, status, hosts, cores, memory, DRS, HA, datacenter |
| Datastores | name, status, type, capacity, free, used %, datacenter |
| Networks, vApps | name, status |

Numbers start largest first and text A to Z. Values not reported sort last
either way, and ties fall back to name. Names and versions compare their
numbers, so `web-2` comes before `web-10`. The header shows the order, such as
`sort: memory ↓`, and the sorted column's heading carries the arrow. Each tab
keeps its own order, and vsfleet remembers it for the next run. Search results
sort by name or status (`s` toggles).

## Browsing by folder

Press `t` on the VMs or Templates tab to browse folders one level at a time,
as in the vSphere client. `Enter` opens a folder, `Esc` goes up, and the
message line shows where you are: `in Taipei › Prod › Web`. Folder rows show
how many VMs they hold and their vCPU and memory totals. A filter searches
the open folder and everything below it. vApps appear in their folder marked
`▣`; `Enter` opens the [vApp page](#vapp-workspace).

## Contexts and vApps

On Contexts (`c`): `Enter` selects a context, `a` selects all, `n`/`e`/`x`
add, edit or remove, `o` logs out, and `d` diagnoses. Logging out keeps
cached inventory and stops refreshing that context.

Browse-screen `a` shows only vCenters that are loaded. The others are listed
below the table with their state:

```text
○ not connected: edge-vc, dr-vc · R connects all · c then enter connects one, d diagnoses
◐ credentials required: site-3 · R asks for them · c then enter picks one
✕ old-vc: connection failed · c select, d diagnose
```

In `vsfleet demo`, `n` opens a read-only preview of the setup form.

### A password source that is gone

`env:`, `file:` and `exec:` passwords are read on every connection, so a
missing source shows its cause:

```text
✕ lab-vc: LAB_VC_PW is not set · d diagnose
✕ lab-vc: password helper vsfleet-credential failed: Vault is sealed · d diagnose
```

`d` explains how to recover: export the variable and restart vsfleet, restore
the file and press `r`, or fix the helper and press `r`. Press `e` there to
switch to another source; the form tests it before saving. See
[credentials](configuration.md#credentials).

### vApp workspace

`Enter` on a vApp shows its CPU and memory allocation, start order, and
nested members. A vApp's limit is shared by its members and can throttle VMs
that have no limit of their own. `Enter` on a member opens it; `Esc` goes
back.

Live charts sum member CPU and active memory against the vApp's limit, or
its members' total when unlimited; `▲` marks samples near the limit. Members
show peak CPU, CPU ready and CPU limited time, and `s` sorts by start order
or busiest. `<`/`>` changes the range. Members that cannot be read are named
and left out of the totals.

## Stored captures {#history-workspace}

Trends, Changes, Health and Captures are [dashboard](#vcenter-dashboard)
pages that read stored captures. On any of them, `n` takes a capture of the
current scope in the background.

- **Changes** compares two captures. The default list starts with removals,
  sizing changes and additions. Press `Enter` to inspect the evidence.
  Press `i` to step through the migration impact filters and back to the
  whole list.
- **[Trends](#trends)** shows growth, fill dates and overcommitment.
- **Captures** shows when each vCenter was last captured, then all vCenters’
  captures, newest first. Select a capture to see its status, coverage,
  duration, source, label, pin and note. Press `x` to
  [clean up old captures](assessments.md#retention-and-recovery).
- **Health** shows operational findings for the selected vCenter,
  worst first. It uses the latest capture that recorded that vCenter and shows
  its start time in UTC. In all-vCenters mode it checks every vCenter in the
  latest capture.
  Press `M` for **Migration** to see readiness and migration findings from
  the same capture. Press `M` again to return to operations. Both lists
  support `/` to filter and `Enter` for evidence and recommendations. Use
  [`vsfleet analyze health`](health.md) to tune thresholds.

| Keys | Action |
|---|---|
| `b` / `t` | Choose which end of the comparison to move: baseline or target |
| `←` / `→` | Move that end one run |
| `R` | Pick a run from a list |
| `v` | Set the baseline to the newest older run covering the same vCenters |
| `i` | Next filter: blocks, sizing, growth, churn, all |
| `h` | Open the VM timeline from a change |
| `e` / `N` / `p` in Captures | Edit label / note / pin |
| `Enter` in Captures | Compare with the run before |
| `x` in Captures | Preview a cleanup of old captures; `<` / `>` changes the age, `y` deletes what is listed |

The coverage line marks each vCenter `●` reached, `✕` not compared, or `·`
no record; `v` limits the comparison to what both runs covered.
`vsfleet demo` stores nothing, so it refuses `n`, `e`, `N`, `p` and deleting captures. See
[assessments](assessments.md) for captures and comparisons.

### Trends

<a id="capacity-dashboard"></a>

Trends reads stored captures over a date range. Use `<` and `>` to choose
7 days, 30 days, 90 days (default), one year or everything stored. The
header shows the captures used, how many were partial, and the age of the
last one. If the range has no usable capture, Trends gives the date of the
latest one before it.

- **Needs attention** lists datastores that are full or due to fill within
  30 days, and stale snapshots that are growing. Snapshots are stale at 30
  days of age.
- **Last capture** shows CPU, memory and storage use, and the change since
  the first capture in the range.
- **Allocated / physical** compares what VMs are configured with against
  installed hardware. A ratio of 2.00× means two allocated vCPUs per physical
  core, or twice as much configured memory as physical RAM. It includes
  powered-off VMs and excludes templates.
- **Datastore** ranks datastores by when they run out of space. **Full by**
  is the date free space reaches zero. `~` marks low confidence, from sparse
  or uneven history. **Date passed** means the forecast is out of date: check
  the datastore and take a new capture. A forecast needs at least three
  captures over a day or more, and increasing use.
- **Estate over time** charts VMs, including templates, and snapshots.
  **Changes per run** compares at most the newest 30 captures.

With one vCenter selected, press `Enter` for its **Resource audit** over the
same range:

- **Capture history** charts VM count, allocated vCPUs, configured memory and
  consumed storage.
- **Cluster change** compares the first and last captures, with the largest
  vCPU increases first. Moving a VM changes both clusters' totals.
- **Datastore growth** ranks increases in used space.

For all vCenters, Trends adds up each configured vCenter's own captures, so
they can be captured separately and one that is down does not hide the rest.
Notes under the header name what the totals leave out:

- **Not included**: no usable capture in the range.
- **Older readings**: added from a capture at least a day older than the newest.
- **Estate charts start**: the charts begin once every included vCenter has
  been captured, so that adding one does not look like growth.

This view has no allocation or audit. See
[stored evidence](assessments.md#scope-stored-evidence) and
[audit coverage](assessments.md#resource-audit) for which captures count.

### VM timeline

Press `h` on a VM, a vApp member, or a Changes row for that VM's timeline:

| Tab | Shows |
|---|---|
| `1 Changes` | What changed between stored captures, as far back as your history |
| `2 vCenter events` | Who did what and when, read live, including failed tasks and changes undone before the next capture; as far back as vCenter keeps events |
| `3 Combined` | Each stored change beside the event that caused it |

On Combined, `←` marks the event that caused a change, `‹` an event from
before vsfleet first saw the VM, and `·` an event that left no stored
change, for example because it failed or was undone.

Events are read only when you open an events tab or press `r`. The header
says `LIVE` and names the vCenter; a vCenter that could not be read is
named, not left out. Task rows show `✓` or `✕` with vCenter's error. `a`
shows unchanged runs or routine events. The same log is available as
`vsfleet events --for vm/<name>`.

## Refresh and cache behavior

| Context | Background refresh |
|---|---|
| Selected | Every 20 seconds |
| Visited before, not selected | Every 200 seconds |
| Never visited or logged out | None |
| Waiting for a password | Only when selected or reloaded |
| Refresh failed | Keeps cached inventory, with a warning |

`--refresh 5s` polls faster and `--refresh -1` turns timers off. Slow
vCenters are polled less often.

## Large estates

Rows arrive in pages while the cursor stays put, and a load fails only when
it stops making progress; `--timeout` bounds connecting and logging in.
Browsing skips virtual disks, guest NICs and snapshot trees, which a
[capture](assessments.md) collects.

## Welcome animation

On first run and after an upgrade, a short animation plays while the last
vCenter loads; any key skips it. Upgrades also show release notes. Set
`VSFLEET_NO_WELCOME` or `CI` to turn it off.

## Upgrade prompt

When a newer release is out, vsfleet asks at launch:

| Key | Action |
|---|---|
| `y` | Upgrade and restart (Homebrew or `go install`, macOS and Linux) |
| `c` | Copy the upgrade command or release link (other installs) |
| `n` / `Esc` | Ask again in a week |
| `s` | Skip this release |
| `w` | Read the release's notes |

`VSFLEET_NO_UPDATE_NOTIFIER=1` turns off checks, prompts and notices.
