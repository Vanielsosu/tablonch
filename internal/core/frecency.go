package core

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// HalfLifeDays is the exponential decay half-life for frecency scores.
// A launch 7 days ago carries half the weight of a launch today.
const HalfLifeDays = 7.0

var decayLambda = math.Ln2 / HalfLifeDays

// FrecencyRecord stores launch statistics for a single entry key.
type FrecencyRecord struct {
	Count    int   `json:"count"`
	LastUsed int64 `json:"last_used"` // Unix seconds
}

// FrecencyStore persists launch counts and timestamps for frecency ranking.
type FrecencyStore struct {
	mu      sync.RWMutex
	path    string
	records map[string]FrecencyRecord
}

// FrecencyPath returns the default state file path:
// $XDG_STATE_HOME/tablonch/frecency.json (fallback ~/.local/state/tablonch/frecency.json).
func FrecencyPath() string {
	if dir := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); dir != "" {
		return filepath.Join(filepath.Clean(dir), "tablonch", "frecency.json")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "state", "tablonch", "frecency.json")
}

// NewFrecencyStore initializes an empty store bound to path.
func NewFrecencyStore(path string) *FrecencyStore {
	return &FrecencyStore{
		path:    path,
		records: make(map[string]FrecencyRecord),
	}
}

// LoadFrecency reads the frecency store from path. Missing or unreadable files
// return an empty store so startup is never blocked.
func LoadFrecency(path string) *FrecencyStore {
	s := NewFrecencyStore(path)
	if path == "" {
		return s
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return s
	}
	var recs map[string]FrecencyRecord
	if err := json.Unmarshal(data, &recs); err != nil || recs == nil {
		return s
	}
	s.records = recs
	return s
}

// KeyForEntry returns the canonical frecency lookup key for an entry.
func KeyForEntry(e Entry) string {
	if cmd := strings.ToLower(strings.TrimSpace(CleanExec(e.Exec))); cmd != "" {
		return cmd
	}
	return strings.ToLower(strings.TrimSpace(e.Name))
}

// Record increments the launch count for key at timestamp now.
func (s *FrecencyStore) Record(key string, now time.Time) {
	if s == nil {
		return
	}
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.records == nil {
		s.records = make(map[string]FrecencyRecord)
	}
	rec := s.records[key]
	rec.Count++
	rec.LastUsed = now.Unix()
	s.records[key] = rec
}

// Score computes the exponentially decayed frecency score for key at time now.
func (s *FrecencyStore) Score(key string, now time.Time) float64 {
	if s == nil {
		return 0
	}
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return 0
	}
	s.mu.RLock()
	rec, ok := s.records[key]
	s.mu.RUnlock()
	if !ok || rec.Count <= 0 {
		return 0
	}
	ageDays := now.Sub(time.Unix(rec.LastUsed, 0)).Hours() / 24.0
	if ageDays < 0 {
		ageDays = 0
	}
	return float64(rec.Count) * math.Exp(-decayLambda*ageDays)
}

// ScoreEntry returns the frecency score for an Entry.
func (s *FrecencyStore) ScoreEntry(e Entry, now time.Time) float64 {
	return s.Score(KeyForEntry(e), now)
}

// Save writes the frecency store atomically to disk.
func (s *FrecencyStore) Save() error {
	if s == nil || s.path == "" {
		return nil
	}
	s.mu.RLock()
	data, err := json.MarshalIndent(s.records, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
