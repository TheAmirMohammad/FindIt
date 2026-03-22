// Package signals holds short-lived state: a user's recent interactions, session
// item lists (for co-view) and ranked-list snapshots (result cache + stable paging).
// Redis is the real implementation; Memory is used by tests, eval and demos.
package signals

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// ErrExpired means a snapshot is gone (TTL elapsed or never existed).
var ErrExpired = errors.New("snapshot expired")

const (
	MaxRecent  = 20
	MaxSession = 20
)

// Interaction is one recent user action, newest first when returned.
type Interaction struct {
	Item string `json:"item"`
	Type string `json:"type"`
}

type Signals interface {
	PushRecent(ctx context.Context, user, item, typ string) error
	Recent(ctx context.Context, user string, n int) ([]Interaction, error)
	// SessionPush appends item and returns the items seen before it in this session.
	SessionPush(ctx context.Context, session, item string) ([]string, error)
	SaveSnapshot(ctx context.Context, id string, data []byte, ttl time.Duration) error
	LoadSnapshot(ctx context.Context, id string) ([]byte, error)
	Ping(ctx context.Context) error
}

type snap struct {
	data []byte
	exp  time.Time
}

// Memory implements Signals in-process.
type Memory struct {
	mu       sync.Mutex
	recent   map[string][]Interaction
	sessions map[string][]string
	snaps    map[string]snap
	Now      func() time.Time // injectable clock for TTL tests
}

func NewMemory() *Memory {
	return &Memory{recent: map[string][]Interaction{}, sessions: map[string][]string{}, snaps: map[string]snap{}, Now: time.Now}
}

func (m *Memory) PushRecent(_ context.Context, user, item, typ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := append([]Interaction{{item, typ}}, m.recent[user]...)
	if len(r) > MaxRecent {
		r = r[:MaxRecent]
	}
	m.recent[user] = r
	return nil
}

func (m *Memory) Recent(_ context.Context, user string, n int) ([]Interaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.recent[user]
	if len(r) > n {
		r = r[:n]
	}
	return append([]Interaction(nil), r...), nil
}

func (m *Memory) SessionPush(_ context.Context, session, item string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prior := append([]string(nil), m.sessions[session]...)
	s := append(m.sessions[session], item)
	if len(s) > MaxSession {
		s = s[len(s)-MaxSession:]
	}
	m.sessions[session] = s
	return prior, nil
}

func (m *Memory) SaveSnapshot(_ context.Context, id string, data []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snaps[id] = snap{data, m.Now().Add(ttl)}
	return nil
}

func (m *Memory) LoadSnapshot(_ context.Context, id string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.snaps[id]
	if !ok || m.Now().After(s.exp) {
		delete(m.snaps, id)
		return nil, ErrExpired
	}
	return s.data, nil
}

func (m *Memory) Ping(context.Context) error { return nil }

func encode(i Interaction) string { return i.Item + "|" + i.Type }
func decode(s string) Interaction {
	a, b, _ := strings.Cut(s, "|")
	return Interaction{a, b}
}
