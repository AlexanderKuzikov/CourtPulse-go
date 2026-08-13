package main

// Оркестратор: волны проб каждые 15 минут + детект инцидентов (порог 3 подряд).
// Порт src/scheduler.ts: streak-счётчик, jitter, gap, saveState после каждой пробы.

import (
	"context"
	"log"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"
)

type RunStats struct {
	OK     int64
	Bad    int64
	Banned int64
	Total  int64
	Ms     int64
}

type streak struct {
	count int
	first ProbeResult
}

type Scheduler struct {
	storage   *Storage
	courts    []CourtTarget
	state     map[string]StateEntry
	incidents []Incident

	mu     sync.Mutex // state / incidents / streak
	streak map[string]*streak
	running atomic.Bool
}

func NewScheduler(st *Storage, courts []CourtTarget) *Scheduler {
	return &Scheduler{
		storage: st, courts: courts,
		state: st.LoadState(), incidents: st.LoadIncidents(),
		streak: map[string]*streak{},
	}
}

// StartOnce — одна волна (без jitter) и выход; код возврата 0/1.
func (s *Scheduler) StartOnce(ctx context.Context, limit int) int {
	courts := s.courts
	if limit > 0 && limit < len(courts) {
		courts = courts[:limit]
	}
	log.Printf("регион %s: %d судов", Region, len(courts))
	stats := s.runWave(ctx, courts, true)
	s.saveAll()
	log.Printf("done: ok=%d banned=%d bad=%d total=%d %dмс", stats.OK, stats.Banned, stats.Bad, stats.Total, stats.Ms)
	if stats.Total == 0 {
		return 1
	}
	return 0
}

// Run — фоновый цикл волн (интервал ProbeInterval, пропуск при перекрытии).
func (s *Scheduler) Run(ctx context.Context) {
	log.Printf("регион %s: %d судов, интервал %d мин", Region, len(s.courts), ProbeInterval/(60*1000))
	go func() {
		s.runWave(ctx, s.courts, false)
		ticker := time.NewTicker(ProbeInterval * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runWave(ctx, s.courts, false)
			}
		}
	}()
}

func (s *Scheduler) runWave(ctx context.Context, courts []CourtTarget, skipJitter bool) RunStats {
	if !s.running.CompareAndSwap(false, true) {
		log.Println("волна пропущена: предыдущая ещё идёт")
		return RunStats{}
	}
	defer s.running.Store(false)

	t0 := time.Now()
	var stats RunStats

	// jitter, чтобы волны не шли ровно в один момент (не в --once)
	if !skipJitter {
		time.Sleep(time.Duration(rand.Int63n(JitterMaxMs)) * time.Millisecond)
	}

	queue := make([]CourtTarget, len(courts))
	copy(queue, courts)
	rand.Shuffle(len(queue), func(i, j int) { queue[i], queue[j] = queue[j], queue[i] })

	var idxMu sync.Mutex
	idx := 0
	var wg sync.WaitGroup
	for w := 0; w < Concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				idxMu.Lock()
				if idx >= len(queue) {
					idxMu.Unlock()
					return
				}
				court := queue[idx]
				idx++
				idxMu.Unlock()

				p := ProbeCourt(ctx, court.Code, court.Host)
				atomic.AddInt64(&stats.Total, 1)
				switch p.Status {
				case "OK":
					atomic.AddInt64(&stats.OK, 1)
				case "BANNED":
					atomic.AddInt64(&stats.Banned, 1)
				default:
					atomic.AddInt64(&stats.Bad, 1)
				}

				_ = s.storage.AppendProbe(p)
				s.mu.Lock()
				s.state[court.Code] = StateEntry{Status: p.Status, TS: p.TS, HTTPCode: p.HTTPCode, TotalMs: p.TotalMs}
				s.mu.Unlock()
				_ = s.storage.SaveState(s.state)
				s.updateIncidents(court, p)
				time.Sleep(GapMinMs * time.Millisecond)
			}
		}()
	}
	wg.Wait()

	stats.Ms = time.Since(t0).Milliseconds()
	s.saveAll()
	invalidateApiCache()
	log.Printf("волна: %d судов, ok=%d, banned=%d, bad=%d, %dмс", stats.Total, stats.OK, stats.Banned, stats.Bad, stats.Ms)
	return stats
}

// UpdateIncidents — streak-счётчик: инцидент только после ≥ IncidentsThreshold неудач подряд.
func (s *Scheduler) updateIncidents(court CourtTarget, p ProbeResult) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var open *Incident
	for i := range s.incidents {
		if s.incidents[i].Code == court.Code && s.incidents[i].EndTs == nil {
			open = &s.incidents[i]
			break
		}
	}

	if p.Status == "OK" {
		delete(s.streak, court.Code)
		if open != nil {
			end := p.TS
			open.EndTs = &end
			_ = s.storage.SaveIncidents(s.incidents)
		}
		return
	}

	count := 1
	first := p
	if st := s.streak[court.Code]; st != nil {
		count = st.count + 1
		first = st.first
	}
	s.streak[court.Code] = &streak{count: count, first: first}

	if open != nil {
		open.Probes = count
		return
	}
	if count >= IncidentsThreshold {
		s.incidents = append(s.incidents, Incident{
			Code: court.Code, Host: court.Host, Name: court.Name,
			StartTs: first.TS, EndTs: nil, Reason: first.Status, Probes: count,
		})
		_ = s.storage.SaveIncidents(s.incidents)
		log.Printf("ИНЦИДЕНТ: %s (%s) — %s, %d проб", court.Name, court.Host, first.Status, count)
	}
}

// GetIncidents — копия списка для API.
func (s *Scheduler) GetIncidents() []Incident {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Incident, len(s.incidents))
	copy(out, s.incidents)
	return out
}

func (s *Scheduler) saveAll() {
	s.mu.Lock()
	st := s.state
	cutoff := time.Now().Add(-IncidentsKeepDays * 24 * time.Hour).UnixMilli()
	inc := make([]Incident, 0, len(s.incidents))
	for _, i := range s.incidents {
		if i.EndTs == nil || *i.EndTs >= cutoff {
			inc = append(inc, i)
		}
	}
	s.mu.Unlock()
	_ = s.storage.SaveState(st)
	_ = s.storage.SaveIncidents(inc)
}
