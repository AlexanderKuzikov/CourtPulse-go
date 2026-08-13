package main

// Хранилище: JSONL-пробы по UTC-дням, снапшот state.json, инциденты.
// Порт src/storage.ts: атомарные записи (tmp+rename), readProbes с cutoff.

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type ProbeResult struct {
	TS       int64  `json:"ts"`
	Code     string `json:"code"`
	Host     string `json:"host"`
	Status   string `json:"status"`
	HTTPCode *int   `json:"httpCode"`
	DNSMs    *int64 `json:"dnsMs"`
	ConnectMs *int64 `json:"connectMs"`
	TLSMs    *int64 `json:"tlsMs"`
	TotalMs  int64  `json:"totalMs"`
	Bytes    *int64 `json:"bytes"`
}

type Incident struct {
	Code    string `json:"code"`
	Host    string `json:"host"`
	Name    string `json:"name"`
	StartTs int64  `json:"startTs"`
	EndTs   *int64 `json:"endTs"`
	Reason  string `json:"reason"`
	Probes  int    `json:"probes"`
}

type StateEntry struct {
	Status   string `json:"status"`
	TS       int64  `json:"ts"`
	HTTPCode *int   `json:"httpCode"`
	TotalMs  int64  `json:"totalMs"`
}

// Storage — конкурентный доступ (воркеры волны пишут параллельно).
type Storage struct {
	mu       sync.Mutex
	dataDir  string
	probesDir string
}

func NewStorage(dataDir string) (*Storage, error) {
	s := &Storage{dataDir: dataDir, probesDir: filepath.Join(dataDir, "probes")}
	if err := os.MkdirAll(s.probesDir, 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Storage) path(name string) string { return filepath.Join(s.dataDir, name) }

func writeJSONAtomic(path string, v any) error {
	tmp := path + ".tmp"
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// AppendProbe — дописывание в data/probes/YYYY-MM-DD.jsonl.
func (s *Storage) AppendProbe(p ProbeResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	day := time.UnixMilli(p.TS).UTC().Format("2006-01-02")
	f, err := os.OpenFile(filepath.Join(s.probesDir, day+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return err
}

func (s *Storage) LoadState() map[string]StateEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]StateEntry{}
	b, err := os.ReadFile(s.path("state.json"))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

func (s *Storage) SaveState(st map[string]StateEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONAtomic(s.path("state.json"), st)
}

func (s *Storage) LoadIncidents() []Incident {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Incident{}
	b, err := os.ReadFile(s.path("incidents.json"))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

func (s *Storage) SaveIncidents(inc []Incident) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONAtomic(s.path("incidents.json"), inc)
}

// ReadProbes — пробы за N дней, опционально по одному суду.
func (s *Storage) ReadProbes(days int, code string) []ProbeResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	cutoffMs := cutoff.UnixMilli()

	entries, _ := os.ReadDir(s.probesDir)
	// Стабильный порядок по имени файла = по дате
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	out := []ProbeResult{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		day := strings.TrimSuffix(e.Name(), ".jsonl")
		dayStart, err := time.Parse("2006-01-02", day)
		if err != nil || dayStart.Before(cutoff.Add(-24*time.Hour)) {
			continue
		}
		f, err := os.Open(filepath.Join(s.probesDir, e.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var p ProbeResult
			if json.Unmarshal([]byte(line), &p) != nil {
				continue // битая строка — пропускаем
			}
			if p.TS < cutoffMs {
				continue
			}
			if code != "" && p.Code != code {
				continue
			}
			out = append(out, p)
		}
		f.Close()
	}
	return out
}
