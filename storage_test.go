package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestStorage(t *testing.T) *Storage {
	t.Helper()
	s, err := NewStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Смена UTC-дня: пробы до/после полуночи ложатся в разные файлы.
func TestAppendProbeDayRollover(t *testing.T) {
	s := newTestStorage(t)
	day1 := time.Date(2026, 8, 12, 23, 59, 59, 0, time.UTC)
	day2 := time.Date(2026, 8, 13, 0, 0, 1, 0, time.UTC)
	p1 := ProbeResult{TS: day1.UnixMilli(), Code: "59MS0001", Status: "OK"}
	p2 := ProbeResult{TS: day2.UnixMilli(), Code: "59MS0001", Status: "OK"}
	if err := s.AppendProbe(p1); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendProbe(p2); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(s.probesDir)
	if len(entries) != 2 {
		t.Fatalf("ожидалось 2 файла, получено %d", len(entries))
	}
}

// ReadProbes: cutoff по дням, фильтр по суду, битые строки пропускаются.
func TestReadProbesCutoffAndCorrupt(t *testing.T) {
	s := newTestStorage(t)
	now := time.Now()
	old := ProbeResult{TS: now.Add(-48 * time.Hour).UnixMilli(), Code: "59MS0001", Status: "OK"}
	fresh := ProbeResult{TS: now.Add(-time.Hour).UnixMilli(), Code: "59MS0001", Status: "OK"}
	other := ProbeResult{TS: now.Add(-2 * time.Hour).UnixMilli(), Code: "59RS0001", Status: "OK"}
	for _, p := range []ProbeResult{old, fresh, other} {
		if err := s.AppendProbe(p); err != nil {
			t.Fatal(err)
		}
	}
	// битая строка в сегодняшний файл
	day := now.UTC().Format("2006-01-02")
	f, _ := os.OpenFile(filepath.Join(s.probesDir, day+".jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("{corrupt\n")
	f.Close()

	all := s.ReadProbes(1, "")
	if len(all) != 2 {
		t.Fatalf("за 1 день ожидалось 2 пробы, получено %d", len(all))
	}
	one := s.ReadProbes(1, "59MS0001")
	if len(one) != 1 {
		t.Fatalf("по суду 59MS0001 ожидалось 1, получено %d", len(one))
	}
}

// Битый state.json → пустой мап, не паника.
func TestLoadStateGarbage(t *testing.T) {
	s := newTestStorage(t)
	os.WriteFile(s.path("state.json"), []byte("{{{"), 0o644)
	st := s.LoadState()
	if len(st) != 0 {
		t.Fatalf("ожидался пустой state, получен %v", st)
	}
	// отсутствие файла тоже ок
	st2, err := NewStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := st2.LoadState(); len(got) != 0 {
		t.Fatalf("ожидался пустой state, получен %v", got)
	}
}

// Атомарная запись: после SaveState файл читается, tmp не остаётся.
func TestSaveStateAtomic(t *testing.T) {
	s := newTestStorage(t)
	st := map[string]StateEntry{"59MS0001": {Status: "OK", TS: 123, TotalMs: 400}}
	if err := s.SaveState(st); err != nil {
		t.Fatal(err)
	}
	loaded := s.LoadState()
	if loaded["59MS0001"].Status != "OK" {
		t.Fatalf("state не сохранился: %v", loaded)
	}
	if _, err := os.Stat(filepath.Join(s.dataDir, "state.json.tmp")); err == nil {
		t.Error("tmp-файл не удалён")
	}
}

var _ = strings.TrimSpace
