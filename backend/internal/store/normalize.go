package store

import (
	"github.com/panaceavista/sovereignty-suite/internal/engine"
	m "github.com/panaceavista/sovereignty-suite/internal/model"
)

// The UI expects arrays, never null: normalise every slice and map before it
// is stored or returned.

func ss(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func normPolicy(p *m.SovereigntyPolicy) {
	p.AllowedCountries, p.AllowedStates, p.AllowedProviders, p.AllowedRegions = ss(p.AllowedCountries), ss(p.AllowedStates), ss(p.AllowedProviders), ss(p.AllowedRegions)
	p.ApprovedProcessors, p.RequiredTags, p.SensitiveClasses, p.ComplianceProfile = ss(p.ApprovedProcessors), ss(p.RequiredTags), ss(p.SensitiveClasses), ss(p.ComplianceProfile)
}

func normAsset(a *m.StorageAsset) {
	a.ReplicaRegions, a.BackupRegions = ss(a.ReplicaRegions), ss(a.BackupRegions)
}

func normApp(a *m.App) {
	normPolicy(&a.Policy)
	if a.Tags == nil {
		a.Tags = []m.DatasetTag{}
	}
	for i := range a.Tags {
		engine.NormalizeATAG(a.AppID, a.Policy, &a.Tags[i])
	}
	if a.Keys == nil {
		a.Keys = []m.AppWorkspaceCredential{}
	}
	for i := range a.Keys {
		a.Keys[i].Scopes = ss(a.Keys[i].Scopes)
	}
	if a.Quota.Events == nil {
		a.Quota.Events = []m.QuotaEvent{}
	}
	if a.Quota.WarningsFired == nil {
		a.Quota.WarningsFired = map[string]bool{}
	}
}

func normFlow(r *m.TransmissionFlagEvent) {
	if r.Hits == nil {
		r.Hits = []m.RuleHit{}
	}
	if r.FlagIDs == nil {
		r.FlagIDs = []string{}
	}
	for i := range r.Hits {
		if r.Hits[i].Evidence == nil {
			r.Hits[i].Evidence = map[string]string{}
		}
	}
}

func (s *Store) normaliseAllLocked() {
	for _, a := range s.apps {
		normApp(a)
	}
	for _, u := range s.users {
		if u.Grants == nil {
			u.Grants = []m.AppWorkspaceCredential{}
		}
	}
	for _, d := range s.data {
		for i := range d.Flows {
			normFlow(&d.Flows[i])
		}
		for _, a := range d.Assets {
			normAsset(a)
		}
	}
}
