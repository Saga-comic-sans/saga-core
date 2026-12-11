package fsm

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/hikiuzrx/saga/pkg/json"
)

const TypeSetConfig = "set_config"

var Versions = map[string]int{TypeSetConfig: 1}

var (
	ErrUnknownCommand = errors.New("fsm: unknown command type or version")
	ErrInvalidCommand = errors.New("fsm: invalid command")
)

type Command struct {
	Type      string          `json:"type"`
	Version   int             `json:"version"`
	RequestID uint64          `json:"request_id"`
	Payload   json.RawMessage `json:"payload"`
}

type SetConfig struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Member struct {
	RaftID uint64 `json:"raft_id"`
	NodeID string `json:"node_id"`
	Addr   string `json:"addr"`
}

type Result struct {
	Index uint64 `json:"index"`
	Key   string `json:"key,omitempty"`
	Value string `json:"value,omitempty"`
}

func Validate(c Command) error {
	v, ok := Versions[c.Type]
	if !ok || v != c.Version {
		return fmt.Errorf("%w: %s v%d", ErrUnknownCommand, c.Type, c.Version)
	}
	switch c.Type {
	case TypeSetConfig:
		var p SetConfig
		if err := json.Unmarshal(c.Payload, &p); err != nil || p.Key == "" {
			return fmt.Errorf("%w: set_config needs a key", ErrInvalidCommand)
		}
	}
	return nil
}

func NewSetConfig(key, value string) (Command, error) {
	payload, err := json.Marshal(SetConfig{Key: key, Value: value})
	if err != nil {
		return Command{}, err
	}
	return Command{Type: TypeSetConfig, Version: Versions[TypeSetConfig], Payload: payload}, nil
}

type state struct {
	Applied uint64            `json:"applied"`
	Members map[string]Member `json:"members"`
	Config  map[string]string `json:"config"`
}

type FSM struct {
	mu sync.RWMutex
	s  state
}

func New() *FSM {
	return &FSM{s: state{Members: map[string]Member{}, Config: map[string]string{}}}
}

func (f *FSM) Apply(index uint64, data []byte) (Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if index <= f.s.Applied {
		return Result{Index: index}, nil
	}
	f.s.Applied = index
	var c Command
	if err := json.Unmarshal(data, &c); err != nil {
		return Result{Index: index}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	if err := Validate(c); err != nil {
		return Result{Index: index}, err
	}
	switch c.Type {
	case TypeSetConfig:
		var p SetConfig
		_ = json.Unmarshal(c.Payload, &p)
		f.s.Config[p.Key] = p.Value
		return Result{Index: index, Key: p.Key, Value: p.Value}, nil
	}
	return Result{Index: index}, nil
}

func (f *FSM) MarkApplied(index uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if index > f.s.Applied {
		f.s.Applied = index
	}
}

func (f *FSM) AddMember(index uint64, m Member) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if index > f.s.Applied {
		f.s.Applied = index
	}
	f.s.Members[m.NodeID] = m
}

func (f *FSM) RemoveMember(index uint64, raftID uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if index > f.s.Applied {
		f.s.Applied = index
	}
	for k, m := range f.s.Members {
		if m.RaftID == raftID {
			delete(f.s.Members, k)
		}
	}
}

func (f *FSM) Applied() uint64 {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.s.Applied
}

func (f *FSM) Config(key string) (string, bool, uint64) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	v, ok := f.s.Config[key]
	return v, ok, f.s.Applied
}

func (f *FSM) Members() ([]Member, uint64) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]Member, 0, len(f.s.Members))
	for _, m := range f.s.Members {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out, f.s.Applied
}

func (f *FSM) Snapshot() ([]byte, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return json.Marshal(f.s)
}

func (f *FSM) Restore(data []byte) error {
	s := state{Members: map[string]Member{}, Config: map[string]string{}}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s); err != nil {
			return fmt.Errorf("fsm restore: %w", err)
		}
		if s.Members == nil {
			s.Members = map[string]Member{}
		}
		if s.Config == nil {
			s.Config = map[string]string{}
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.s = s
	return nil
}
