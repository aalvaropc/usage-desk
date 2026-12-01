package history

import (
	"context"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/aalvaropc/usage-desk/internal/account"
	"github.com/aalvaropc/usage-desk/internal/jsonl"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	recordOwner      = "session-owner"
	recordAssistant  = "assistant"
	recordCredential = "credential_org"
	syntheticModel   = "<synthetic>"
	subagentFolder   = "/subagents/"
)

var claudeMarks = [][]byte{[]byte(`"session-owner"`), []byte(`"credential_org"`), []byte(`"usage"`)}

type ClaudeAccount struct {
	Root string
	Org  string
	ID   string
}

type Claude struct {
	Accounts []ClaudeAccount
	Home     string
}

type claudeRecord struct {
	Type       string    `json:"type"`
	Time       time.Time `json:"timestamp"`
	Cwd        string    `json:"cwd"`
	Request    string    `json:"requestId"`
	Org        string    `json:"organizationUuid"`
	Attachment struct {
		Type string `json:"type"`
		Org  string `json:"organizationUuid"`
	} `json:"attachment"`
	Message struct {
		ID    string       `json:"id"`
		Model string       `json:"model"`
		Usage *claudeUsage `json:"usage"`
	} `json:"message"`
}

type claudeUsage struct {
	Input      int64 `json:"input_tokens"`
	Output     int64 `json:"output_tokens"`
	CacheRead  int64 `json:"cache_read_input_tokens"`
	CacheWrite int64 `json:"cache_creation_input_tokens"`
}

type credential struct {
	at  time.Time
	org string
}

type claudeEvent struct {
	Event
	key string
	org string
}

type claudeSession struct {
	id          string
	root        string
	subagent    bool
	owner       string
	active      string
	credentials []credential
	events      []claudeEvent
	err         error
}

func (c Claude) Vendor() quota.Vendor {
	return quota.Claude
}

func (c Claude) Read(ctx context.Context, since time.Time) (Activity, error) {
	files, err := recentLogs(ctx, c.roots(), since)
	if err != nil {
		return Activity{}, err
	}
	sessions, err := readAll(ctx, files, func(f logFile) claudeSession { return c.readSession(f, since) })
	if err != nil {
		return Activity{}, err
	}
	parents := parentSessions(sessions)
	var out Activity
	index := map[string]int{}
	for _, s := range sessions {
		if s.err != nil {
			out.Unreadable++
		}
		for _, e := range s.events {
			if e.org == "" && s.subagent {
				e.org = parents[s.id].orgAt(e.Time)
			}
			e.Account = c.reference(e.org, s.root)
			out.addUnique(index, e)
		}
	}
	out.sort()
	return out, nil
}

func (c Claude) roots() []string {
	var out []string
	for _, a := range c.Accounts {
		if !slices.Contains(out, a.Root) {
			out = append(out, a.Root)
		}
	}
	return out
}

func (c Claude) reference(org, root string) AccountRef {
	if org == "" {
		return AccountRef{}
	}
	var members []ClaudeAccount
	for _, a := range c.Accounts {
		if a.Org == org {
			members = append(members, a)
		}
	}
	switch len(members) {
	case 0:
		return AccountRef{ID: account.Hash(org), Foreign: true}
	case 1:
		return AccountRef{ID: members[0].ID}
	}
	for _, a := range members {
		if a.Root == root {
			return AccountRef{ID: a.ID}
		}
	}
	return AccountRef{}
}

func (c Claude) readSession(f logFile, since time.Time) claudeSession {
	s := newClaudeSession(f)
	s.err = jsonl.Each(f.path, func(line []byte) {
		if !containsAny(line, claudeMarks) {
			return
		}
		var r claudeRecord
		if json.Unmarshal(line, &r) == nil {
			s.apply(r, since, c.Home)
		}
	})
	return s
}

func newClaudeSession(f logFile) claudeSession {
	rel := f.relative()
	if parent, _, ok := strings.Cut(rel, subagentFolder); ok {
		return claudeSession{id: path.Base(parent), root: f.root, subagent: true}
	}
	return claudeSession{id: strings.TrimSuffix(path.Base(rel), ".jsonl"), root: f.root}
}

func (s *claudeSession) apply(r claudeRecord, since time.Time, home string) {
	switch {
	case r.Type == recordOwner:
		if s.owner == "" {
			s.owner = r.Org
		}
	case r.Attachment.Type == recordCredential:
		s.active = r.Attachment.Org
		s.credentials = append(s.credentials, credential{r.Time, s.active})
	case r.isReply() && !r.Time.Before(since):
		s.events = append(s.events, r.event(s, home))
	}
}

func (s claudeSession) orgAt(t time.Time) string {
	org := s.owner
	var latest time.Time
	for _, c := range s.credentials {
		if !c.at.After(t) && !c.at.Before(latest) {
			org, latest = c.org, c.at
		}
	}
	return org
}

func (r claudeRecord) isReply() bool {
	return r.Type == recordAssistant && r.Message.Usage != nil && r.Message.Model != syntheticModel
}

func (r claudeRecord) event(s *claudeSession, home string) claudeEvent {
	org := s.active
	if org == "" {
		org = s.owner
	}
	key := ""
	if r.Message.ID != "" || r.Request != "" {
		key = r.Message.ID + "|" + r.Request
	}
	u := r.Message.Usage
	return claudeEvent{key: key, org: org, Event: Event{
		Time:       r.Time,
		Vendor:     quota.Claude,
		Model:      r.Message.Model,
		Project:    projectName(r.Cwd, home),
		Subagent:   s.subagent,
		Input:      u.Input,
		Output:     u.Output,
		CacheRead:  u.CacheRead,
		CacheWrite: u.CacheWrite,
	}}
}

func parentSessions(sessions []claudeSession) map[string]claudeSession {
	out := map[string]claudeSession{}
	for _, s := range sessions {
		if s.subagent {
			continue
		}
		merged := out[s.id]
		if merged.owner == "" {
			merged.owner = s.owner
		}
		merged.credentials = append(merged.credentials, s.credentials...)
		out[s.id] = merged
	}
	return out
}

func (a *Activity) addUnique(index map[string]int, e claudeEvent) {
	i, seen := index[e.key]
	if e.key == "" || !seen {
		index[e.key] = len(a.Events)
		a.Events = append(a.Events, e.Event)
		return
	}
	known := &a.Events[i]
	known.Output = max(known.Output, e.Output)
	if known.Account == (AccountRef{}) {
		known.Account = e.Account
	}
}
