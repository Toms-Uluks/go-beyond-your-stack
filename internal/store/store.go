// Package store persists profiles in a single JSON file.
//
// The whole data set is small (a handful of profiles), so it lives in memory
// and is written out in full on every change: to a temporary file first, then
// renamed over the old one, so a crash never leaves a half-written file.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/profile"
)

// ErrNotFound is returned when a profile does not exist.
var ErrNotFound = errors.New("profile not found")

// FileStore is a profile store backed by one JSON file. It is safe for concurrent use.
type FileStore struct {
	path string
	now  func() time.Time

	mu       sync.RWMutex
	profiles map[string]profile.Profile
}

// Open loads the store at path, or starts an empty one if the file does not exist.
func Open(path string) (*FileStore, error) {
	s := &FileStore{path: path, now: time.Now, profiles: make(map[string]profile.Profile)}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read store: %w", err)
	}
	if err := json.Unmarshal(data, &s.profiles); err != nil {
		return nil, fmt.Errorf("decode store %s: %w", path, err)
	}
	return s, nil
}

// List returns all profiles, sorted by name.
func (s *FileStore) List() []profile.Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := slices.Collect(maps.Values(s.profiles))
	slices.SortFunc(out, func(a, b profile.Profile) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// Get returns one profile.
func (s *FileStore) Get(id string) (profile.Profile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.profiles[id]
	if !ok {
		return profile.Profile{}, fmt.Errorf("profile %q: %w", id, ErrNotFound)
	}
	return clone(p), nil
}

// Create stores a new profile, giving it an ID and timestamps.
func (s *FileStore) Create(p profile.Profile) (profile.Profile, error) {
	id, err := newID()
	if err != nil {
		return profile.Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	p.ID, p.CreatedAt, p.UpdatedAt = id, now, now
	s.profiles[id] = clone(p)
	if err := s.flushLocked(); err != nil {
		delete(s.profiles, id)
		return profile.Profile{}, err
	}
	return p, nil
}

// Update runs fn on a copy of the profile and saves the result if fn returns nil.
// Doing the read-modify-write under one lock means concurrent edits cannot lose each other.
func (s *FileStore) Update(id string, fn func(*profile.Profile) error) (profile.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.profiles[id]
	if !ok {
		return profile.Profile{}, fmt.Errorf("profile %q: %w", id, ErrNotFound)
	}
	p := clone(old)
	if err := fn(&p); err != nil {
		return profile.Profile{}, err
	}
	p.ID, p.CreatedAt, p.UpdatedAt = old.ID, old.CreatedAt, s.now()
	s.profiles[id] = p
	if err := s.flushLocked(); err != nil {
		s.profiles[id] = old
		return profile.Profile{}, err
	}
	return clone(p), nil
}

// Delete removes a profile.
func (s *FileStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.profiles[id]
	if !ok {
		return fmt.Errorf("profile %q: %w", id, ErrNotFound)
	}
	delete(s.profiles, id)
	if err := s.flushLocked(); err != nil {
		s.profiles[id] = old
		return err
	}
	return nil
}

func (s *FileStore) flushLocked() error {
	data, err := json.MarshalIndent(s.profiles, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".pathfinder-*.json")
	if err != nil {
		return fmt.Errorf("write store: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write store: %w", err)
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

// clone deep-copies the slices and maps of a profile so callers never share
// memory with the store.
func clone(p profile.Profile) profile.Profile {
	p.Skills = slices.Clone(p.Skills)
	p.Goal.Targets = slices.Clone(p.Goal.Targets)
	p.Added = slices.Clone(p.Added)
	p.Removed = slices.Clone(p.Removed)
	p.CustomOrder = slices.Clone(p.CustomOrder)
	p.Progress.Done = maps.Clone(p.Progress.Done)
	return p
}

func newID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
