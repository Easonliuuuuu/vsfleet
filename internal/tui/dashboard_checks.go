package tui

import (
	"strings"

	"github.com/easonliuuuuu/vsfleet/internal/health"
	"github.com/easonliuuuuu/vsfleet/internal/vsphere"
)

// checkNames words each critical rule as a dashboard row. Two rules with one
// name share a row.
var checkNames = map[string]string{
	"datastore-space-low":      "Datastore space low",
	"datastore-inaccessible":   "Datastore inaccessible",
	"ha-failover-capacity-low": "HA failover capacity low",
	"host-disconnected":        "Host not responding",
	"vm-inaccessible":          "VM inaccessible, invalid or orphaned",
	"vm-orphaned":              "VM inaccessible, invalid or orphaned",
}

// ruleAlarms names the vCenter alarms that report the same trouble as a rule,
// by their default names. A renamed or custom alarm does not match, so its
// finding is listed twice rather than hidden on a guess.
var ruleAlarms = map[string][]string{
	"datastore-space-low":      {"Datastore usage on disk"},
	"ha-failover-capacity-low": {"Insufficient vSphere HA failover resources"},
	"host-disconnected":        {"Host connection and power state", "Host connection failure"},
}

func findingKind(st *contextState, o health.Object) vsphere.Kind {
	switch o.Kind {
	case "host":
		return vsphere.KindHost
	case "datastore":
		return vsphere.KindDatastore
	case "cluster":
		return vsphere.KindCluster
	case "vm":
		return vmKind(st, o.ID)
	}
	return ""
}

// checkProblems groups critical findings from the latest capture that no
// triggered alarm already covers.
func checkProblems(st *contextState, findings []health.Finding) []problem {
	var out []problem
	index := map[string]int{}
	for _, f := range findings {
		if f.Severity != health.SeverityCritical || alarmCovers(st, f) {
			continue
		}
		name := checkNames[f.Rule]
		if name == "" {
			name = f.Rule
		}
		kind := findingKind(st, f.Object)
		key := "check\x00" + string(kind) + "\x00" + name
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, problem{key: key, name: name, kind: kind})
		}
		id := f.Object.ID
		if id == "" {
			id = clusterID(st, f.Object)
		}
		if id == "" {
			// Without an ID the name still tells two objects apart.
			id = f.Object.Datacenter + "/" + f.Object.Name
		}
		out[i].add(problemObject{context: st.cc.Name, id: id, name: f.Object.Name, pct: -1})
	}
	sortProblems(out)
	return out
}

// clusterID finds a finding's cluster in inventory. Some rules know a cluster
// only by the name its hosts report, which is unique within a datacenter.
func clusterID(st *contextState, o health.Object) string {
	if st.inv == nil || o.Kind != "cluster" {
		return ""
	}
	for i := range st.inv.Clusters {
		if c := &st.inv.Clusters[i]; c.Name == o.Name && (o.Datacenter == "" || c.Datacenter == o.Datacenter) {
			return c.ID
		}
	}
	return ""
}

func alarmCovers(st *contextState, f health.Finding) bool {
	id := f.Object.ID
	if id == "" {
		id = clusterID(st, f.Object)
	}
	if id == "" {
		return false
	}
	for _, a := range st.alarms.list.Alarms {
		if a.EntityID != id {
			continue
		}
		for _, name := range ruleAlarms[f.Rule] {
			// "Datastore usage on disk based on available capacity" is a
			// variant of the same alarm.
			if strings.HasPrefix(a.Name, name) {
				return true
			}
		}
	}
	return false
}
