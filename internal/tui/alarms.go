package tui

import (
	"context"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/easonliuuuuu/vsfleet/internal/config"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// alarmBackend is the live-query extension behind the dashboard's alarm list.
// It is optional and type-asserted: without it the dashboard says alarms were
// not read rather than that there are none.
type alarmBackend interface {
	ListAlarms(ctx context.Context, cc *config.Context) (vsphere.AlarmList, error)
}

// ListAlarms implements alarmBackend.
func (b *sessionBackend) ListAlarms(ctx context.Context, cc *config.Context) (vsphere.AlarmList, error) {
	return liveQuery(ctx, b, cc, func(client *vsphere.Client, opCtx context.Context) (vsphere.AlarmList, error) {
		idx, err := client.NewIndex(opCtx)
		if err != nil {
			return vsphere.AlarmList{}, err
		}
		return client.ListAlarms(opCtx, idx)
	})
}

// alarmState is one vCenter's last alarm read. A failed read keeps the
// previous list and its time.
type alarmState struct {
	list    vsphere.AlarmList
	at      time.Time
	err     error
	loading bool
	// load is the inventory load this read followed, so alarms refresh with
	// the inventory and a failed read is not retried on every keypress.
	load       time.Time
	generation uint64
}

func (a *alarmState) read() bool { return !a.at.IsZero() }

type alarmsMsg struct {
	cc         *config.Context
	generation uint64
	list       vsphere.AlarmList
	at         time.Time
	err        error
}

// ensureAlarms reads alarms for the vCenters on the dashboard whose inventory
// has loaded. It never connects to one that has not been loaded.
func (m *Model) ensureAlarms() tea.Cmd {
	b, ok := m.backend.(alarmBackend)
	if !ok || m.quitting || m.mode != modeDashboard {
		return nil
	}
	states := m.states
	if !m.allScope {
		states = nil
		if st := m.current(); st != nil {
			states = append(states, st)
		}
	}
	var cmds []tea.Cmd
	for _, st := range states {
		a := &st.alarms
		if st.inv == nil || st.loading || st.err != nil || st.loggedOut || st.credentialsRequired() ||
			a.loading || (a.generation > 0 && a.load.Equal(st.startedAt)) {
			continue
		}
		a.loading, a.load = true, st.startedAt
		a.generation++
		cc, gen, ctx, now := st.cc, a.generation, m.ctx, m.now()
		cmds = append(cmds, func() tea.Msg {
			list, err := b.ListAlarms(ctx, cc)
			return alarmsMsg{cc: cc, generation: gen, list: list, at: now, err: err}
		})
	}
	return tea.Batch(cmds...)
}

func (m *Model) applyAlarms(msg alarmsMsg) tea.Cmd {
	st, ok := m.byName[msg.cc.Name]
	if !ok || st.cc != msg.cc || st.alarms.generation != msg.generation {
		return nil
	}
	a := &st.alarms
	a.loading, a.err = false, msg.err
	if msg.err == nil {
		a.list, a.at = msg.list, msg.at
	}
	// A reload may have finished while this read was in flight.
	return m.ensureAlarms()
}

// problem is one dashboard row: every object with the same trouble.
type problem struct {
	key     string
	status  string // red, yellow, or "" for a vsfleet check
	name    string
	kind    vsphere.Kind // empty when no resource tab lists the object
	objects []problemObject
	// opens is the full list a heading leads to; empty on a problem row.
	opens overviewList
}

type problemObject struct {
	context, id, name string
	// pct is a datastore's used share, or -1.
	pct float64
}

func (p *problem) add(o problemObject) {
	for _, have := range p.objects {
		if have.context == o.context && have.id == o.id {
			return
		}
	}
	p.objects = append(p.objects, o)
}

// alarmKind is the resource tab that lists an alarm's object.
func alarmKind(st *contextState, a vsphere.TriggeredAlarm) vsphere.Kind {
	switch a.EntityType {
	case "HostSystem":
		return vsphere.KindHost
	case "Datastore":
		return vsphere.KindDatastore
	case "ClusterComputeResource", "ComputeResource":
		return vsphere.KindCluster
	case "VirtualApp":
		return vsphere.KindVApp
	case "VirtualMachine":
		return vmKind(st, a.EntityID)
	case "Network", "DistributedVirtualPortgroup", "OpaqueNetwork":
		return vsphere.KindNetwork
	}
	return ""
}

func vmKind(st *contextState, id string) vsphere.Kind {
	if st.inv != nil {
		for i := range st.inv.Templates {
			if st.inv.Templates[i].ID == id {
				return vsphere.KindTemplate
			}
		}
	}
	return vsphere.KindVM
}

// problemKinds orders rows by how much sits on the object. Objects without a
// tab come first: that is vCenter itself, or a datacenter.
var problemKinds = map[vsphere.Kind]int{
	"": 0, vsphere.KindHost: 1, vsphere.KindDatastore: 2, vsphere.KindCluster: 3,
	vsphere.KindVM: 4, vsphere.KindVApp: 5, vsphere.KindTemplate: 6, vsphere.KindNetwork: 7,
}

// alarmProblems groups the unacknowledged alarms of the given vCenters, red
// first. An acknowledged alarm is one somebody has already dealt with; the
// dashboard counts it and the full list shows it.
func alarmProblems(states []*contextState) []problem {
	var out []problem
	index := map[string]int{}
	for _, st := range states {
		used := map[string]float64{}
		if st.inv != nil {
			for i := range st.inv.Datastores {
				d := &st.inv.Datastores[i]
				if d.Accessible && d.CapacityBytes > 0 {
					used[d.ID] = 100 * float64(d.CapacityBytes-d.FreeBytes) / float64(d.CapacityBytes)
				}
			}
		}
		for _, a := range st.alarms.list.Alarms {
			if a.Acknowledged {
				continue
			}
			kind := alarmKind(st, a)
			key := a.Status + "\x00" + string(kind) + "\x00" + a.Name
			i, ok := index[key]
			if !ok {
				i = len(out)
				index[key] = i
				out = append(out, problem{key: key, status: a.Status, name: a.Name, kind: kind})
			}
			o := problemObject{context: st.cc.Name, id: a.EntityID, name: a.Entity, pct: -1}
			if pct, ok := used[a.EntityID]; ok && kind == vsphere.KindDatastore {
				o.pct = pct
			}
			out[i].add(o)
		}
	}
	sortProblems(out)
	return out
}

func sortProblems(rows []problem) {
	for i := range rows {
		objects := rows[i].objects
		sort.SliceStable(objects, func(a, b int) bool {
			if objects[a].pct != objects[b].pct {
				return objects[a].pct > objects[b].pct
			}
			return naturalCompare(objects[a].name, objects[b].name) < 0
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.status != b.status {
			return a.status == "red"
		}
		if a.kind != b.kind {
			return problemKinds[a.kind] < problemKinds[b.kind]
		}
		return a.name < b.name
	})
}

type alarmTally struct{ red, yellow, acknowledged int }

func tallyAlarms(states []*contextState) alarmTally {
	var n alarmTally
	for _, st := range states {
		for _, a := range st.alarms.list.Alarms {
			switch {
			case a.Acknowledged:
				n.acknowledged++
			case a.Status == "red":
				n.red++
			default:
				n.yellow++
			}
		}
	}
	return n
}
