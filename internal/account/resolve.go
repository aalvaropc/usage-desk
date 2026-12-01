package account

const sourcePrefix = "claude:"

type Resolved struct {
	Account
	Identity
	SourceID    string
	SignedIn    bool
	DuplicateOf string
}

func Resolve(accounts []Account, home string) []Resolved {
	owners := map[string]string{}
	out := make([]Resolved, 0, len(accounts))
	for _, a := range accounts {
		r := Resolved{Account: a, SourceID: sourcePrefix + a.Name}
		r.Identity, r.SignedIn = a.Identify(home)
		if r.SignedIn {
			r.SourceID = sourcePrefix + r.ID
			r.DuplicateOf = owners[r.ID]
			if r.DuplicateOf == "" {
				owners[r.ID] = a.Name
			}
		}
		out = append(out, r)
	}
	return out
}

func (r Resolved) Usable() bool {
	return r.SignedIn && r.DuplicateOf == ""
}
