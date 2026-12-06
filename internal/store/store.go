// Package store keeps Haznedar's own objects (shares, schedules, alert rules …) in one JSON
// file, written atomically after every change. It is Haznedar's intent; the host's actual
// configuration is generated from it by the feature packages through the engine.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/onurbaydas/haznedar/internal/atomicfile"
)

// Store is a set of named collections of JSON objects keyed by ID.
type Store struct {
	mu   sync.Mutex
	path string
	data map[string]map[string]json.RawMessage
}

// Open loads dir/state.json, creating it when missing. A damaged file is never overwritten.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "state.json"), data: map[string]map[string]json.RawMessage{}}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, fmt.Errorf("%s is damaged (%v); it was left untouched, fix or move it and start again", s.path, err)
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.data, "", " ")
	if err != nil {
		return err
	}
	return atomicfile.Write(s.path, b, 0o600)
}

// Object is anything stored: it has an ID.
type Object interface{ Key() string }

// Coll is a typed view of one collection.
type Coll[T Object] struct {
	s    *Store
	name string
}

// C returns the collection name of store s holding values of type T.
func C[T Object](s *Store, name string) Coll[T] { return Coll[T]{s: s, name: name} }

// List returns all objects sorted by ID.
func (c Coll[T]) List() []T {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	keys := make([]string, 0, len(c.s.data[c.name]))
	for k := range c.s.data[c.name] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]T, 0, len(keys))
	for _, k := range keys {
		var v T
		if json.Unmarshal(c.s.data[c.name][k], &v) == nil {
			out = append(out, v)
		}
	}
	return out
}

// Get returns the object with id.
func (c Coll[T]) Get(id string) (T, bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	var v T
	raw, ok := c.s.data[c.name][id]
	if !ok {
		return v, false
	}
	return v, json.Unmarshal(raw, &v) == nil
}

// Put stores v (insert or replace).
func (c Coll[T]) Put(v T) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if c.s.data[c.name] == nil {
		c.s.data[c.name] = map[string]json.RawMessage{}
	}
	c.s.data[c.name][v.Key()] = b
	return c.s.saveLocked()
}

// Delete removes the object with id.
func (c Coll[T]) Delete(id string) error {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	delete(c.s.data[c.name], id)
	return c.s.saveLocked()
}
