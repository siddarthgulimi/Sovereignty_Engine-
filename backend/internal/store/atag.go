package store

import (
	"sort"
	"strings"
	"time"

	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// ATAGLocation is one place a tagged dataset lives (a storage copy) or was sent (a flow destination).
type ATAGLocation struct {
	Kind    string `json:"kind"`  // primary | replica | backup | compute | cache | destination
	Key     string `json:"key"`   // provider:region or ext:host
	Label   string `json:"label"` // human label
	Country string `json:"country"`
	State   string `json:"state"`
	Asset   string `json:"asset,omitempty"`
	Count   int    `json:"count"`
	Allowed bool   `json:"allowed"` // inside the ATAG jurisdictions and clouds
}

// ATAGAsset is a storage asset carrying the ATAG.
type ATAGAsset struct {
	AssetID string `json:"asset_id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Where   string `json:"where"`
	Verdict string `json:"verdict"`
	Posture int    `json:"posture"`
	Open    int    `json:"open_atag_flags"`
}

// ATAGView is the tracker row for one ATAG.
type ATAGView struct {
	ATAG          m.DatasetTag          `json:"atag"`
	Status        string                `json:"status"` // OK | VIOLATED | UNUSED
	Assets        []ATAGAsset           `json:"assets"`
	Locations     []ATAGLocation        `json:"locations"`
	Flows         int                   `json:"flows"`
	FlowsFlagged  int                   `json:"flows_flagged"`
	Inherited     int                   `json:"inherited"`
	BytesMoved    int64                 `json:"bytes_moved"`
	OpenFlags     int                   `json:"open_flags"`
	OpenCritical  int                   `json:"open_critical"`
	Violations    []m.FlagHistoryRecord `json:"violations"` // open flags whose evidence names this ATAG
	ResolvedFlags int                   `json:"resolved_flags"`
	LastSeen      *time.Time            `json:"last_seen,omitempty"`
	RulesOpen     map[string]int        `json:"rules_open"`
}

// ATAGTracker is the ATAG page payload.
type ATAGTracker struct {
	WindowDays      int            `json:"window_days"`
	ATAGs           []ATAGView     `json:"atags"`
	UntaggedAssets  []ATAGAsset    `json:"untagged_assets"`
	UntaggedFlows   int            `json:"untagged_flows"`
	UnregisteredTag map[string]int `json:"unregistered_tags"` // tag -> flows
	CoveragePct     float64        `json:"coverage_pct"`
}

// ATAGs tracks every ATAG of an app: where its data lives, where it travelled
// in the window, and which flags it has raised.
func (s *Store) ATAGs(appID string, days int) (ATAGTracker, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.apps[appID]
	if !ok {
		return ATAGTracker{}, ErrNotFound
	}
	if days <= 0 {
		days = 30
	}
	out := ATAGTracker{WindowDays: days, ATAGs: []ATAGView{}, UntaggedAssets: []ATAGAsset{}, UnregisteredTag: map[string]int{}}
	d := s.data[appID]
	if d == nil {
		d = &AppData{}
	}
	idx := map[string]int{}
	for _, t := range a.Tags {
		idx[strings.ToLower(t.Tag)] = len(out.ATAGs)
		out.ATAGs = append(out.ATAGs, ATAGView{ATAG: t, Assets: []ATAGAsset{}, Locations: []ATAGLocation{}, Violations: []m.FlagHistoryRecord{}, RulesOpen: map[string]int{}})
	}
	locIdx := map[int]map[string]int{}
	addLoc := func(i int, l ATAGLocation) {
		v := &out.ATAGs[i]
		if locIdx[i] == nil {
			locIdx[i] = map[string]int{}
		}
		k := l.Kind + "|" + l.Key + "|" + l.Asset
		if j, ok := locIdx[i][k]; ok {
			v.Locations[j].Count += l.Count
			return
		}
		locIdx[i][k] = len(v.Locations)
		v.Locations = append(v.Locations, l)
	}
	regionLoc := func(t m.DatasetTag, kind, key, asset string) ATAGLocation {
		r, _ := engine.LookupRegionKey(key)
		label := engine.ProviderName(r.Provider) + " " + r.Name
		if r.Name == "" {
			label = key
		}
		inPolicy, _ := engine.RegionAllowed(a.Policy, key)
		return ATAGLocation{Kind: kind, Key: key, Label: label, Country: r.Country, State: r.State, Asset: asset, Count: 1,
			Allowed: inPolicy && engine.ATAGAllowsRegion(t, key)}
	}
	open := func(f *m.FlagHistoryRecord) bool { return f.Status == "OPEN" || f.Status == "ACKNOWLEDGED" }

	// storage copies
	tagged, items := 0, 0
	assetIDs := make([]string, 0, len(d.Assets))
	for id := range d.Assets {
		assetIDs = append(assetIDs, id)
	}
	sort.Strings(assetIDs)
	for _, id := range assetIDs {
		as := d.Assets[id]
		items++
		row := ATAGAsset{AssetID: as.AssetID, Name: as.Name, Kind: as.Kind, Where: engine.ProviderName(as.Provider) + " " + as.Region}
		if l := d.Audits[as.AssetID]; len(l) > 0 {
			row.Verdict, row.Posture = l[len(l)-1].Verdict, l[len(l)-1].PostureScore
		}
		i, ok := idx[strings.ToLower(as.DatasetTag)]
		if !ok {
			out.UntaggedAssets = append(out.UntaggedAssets, row)
			continue
		}
		tagged++
		t := out.ATAGs[i].ATAG
		for _, f := range d.Flags {
			if f.SubjectType == "storage" && f.SubjectID == as.AssetID && open(f) && engine.ATAGRuleIDs[f.RuleID] {
				row.Open++
			}
		}
		out.ATAGs[i].Assets = append(out.ATAGs[i].Assets, row)
		addLoc(i, regionLoc(t, "primary", as.Provider+":"+as.Region, as.Name))
		for _, k := range as.ReplicaRegions {
			addLoc(i, regionLoc(t, "replica", k, as.Name))
		}
		for _, k := range as.BackupRegions {
			addLoc(i, regionLoc(t, "backup", k, as.Name))
		}
		if as.ComputeRegion != "" {
			addLoc(i, regionLoc(t, "compute", as.ComputeRegion, as.Name))
		}
		if as.MemoryRegion != "" {
			addLoc(i, regionLoc(t, "cache", as.MemoryRegion, as.Name))
		}
	}

	// flows in the window
	since := s.Now().AddDate(0, 0, -days)
	for _, f := range d.Flows {
		if f.Event.Timestamp.Before(since) {
			continue
		}
		items++
		tg := strings.ToLower(f.Event.DatasetTag)
		i, ok := idx[tg]
		if !ok {
			if tg == "" {
				out.UntaggedFlows++
			} else {
				out.UnregisteredTag[tg]++
			}
			continue
		}
		tagged++
		v := &out.ATAGs[i]
		v.Flows++
		v.BytesMoved += f.Event.Bytes
		if len(f.Hits) > 0 {
			v.FlowsFlagged++
		}
		if f.Event.ATAGInherited {
			v.Inherited++
		}
		ts := f.Event.Timestamp
		if v.LastSeen == nil || ts.After(*v.LastSeen) {
			v.LastSeen = &ts
		}
		dst := f.Event.Dest
		var loc ATAGLocation
		if dst.Provider == "external" {
			loc = ATAGLocation{Kind: "destination", Key: "ext:" + dst.Endpoint, Label: nzs(dst.Label, dst.Endpoint), Country: dst.Country, Count: 1,
				Allowed: engine.JurisdictionAllowed(v.ATAG.AllowedJurisdictions, dst.Country, "") && contains(a.Policy.ApprovedProcessors, dst.Endpoint)}
		} else {
			loc = regionLoc(v.ATAG, "destination", dst.Provider+":"+dst.Region, "")
		}
		addLoc(i, loc)
	}
	if items > 0 {
		out.CoveragePct = float64(int(1000*float64(tagged)/float64(items))) / 10
	}

	// flags that name an ATAG in their evidence
	for _, f := range d.Flags {
		tg := strings.ToLower(f.Evidence["atag"])
		i, ok := idx[tg]
		if !ok {
			continue
		}
		v := &out.ATAGs[i]
		if open(f) {
			v.OpenFlags++
			if f.Severity == m.SevCritical {
				v.OpenCritical++
			}
			if engine.ATAGRuleIDs[f.RuleID] || f.Category == "JURISDICTION" || f.Category == "RESIDENCY" {
				v.RulesOpen[f.RuleID]++
				c := *f
				c.Timeline = nil
				v.Violations = append(v.Violations, c)
			}
		} else if f.Status == "RESOLVED" {
			v.ResolvedFlags++
		}
	}
	for i := range out.ATAGs {
		v := &out.ATAGs[i]
		sort.Slice(v.Violations, func(x, y int) bool {
			if v.Violations[x].Severity.Rank() != v.Violations[y].Severity.Rank() {
				return v.Violations[x].Severity.Rank() > v.Violations[y].Severity.Rank()
			}
			return v.Violations[x].LastSeen.After(v.Violations[y].LastSeen)
		})
		if len(v.Violations) > 25 {
			v.Violations = v.Violations[:25]
		}
		sort.SliceStable(v.Locations, func(x, y int) bool {
			if v.Locations[x].Allowed != v.Locations[y].Allowed {
				return !v.Locations[x].Allowed
			}
			return v.Locations[x].Count > v.Locations[y].Count
		})
		switch {
		case len(v.Violations) > 0:
			v.Status = "VIOLATED"
		case len(v.Assets) == 0 && v.Flows == 0:
			v.Status = "UNUSED"
		default:
			v.Status = "OK"
		}
	}
	sort.SliceStable(out.ATAGs, func(x, y int) bool {
		rank := map[string]int{"VIOLATED": 0, "OK": 1, "UNUSED": 2}
		return rank[out.ATAGs[x].Status] < rank[out.ATAGs[y].Status]
	})
	return out, nil
}

func nzs(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
