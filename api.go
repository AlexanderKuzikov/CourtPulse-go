package main

// HTTP API + раздача статики из embed.FS. Порт src/api.ts:
// кэш summary/courts (TTL 45с, инвалидация по волне), clampDays,
// Cache-Control: no-cache, статика через http.FileServer (path-safe).

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"
)

//go:embed public
var publicFS embed.FS

var (
	okStatuses   = map[string]bool{"OK": true}
	badStatuses  = map[string]bool{"DNS_FAIL": true, "CONNECT_FAIL": true, "TLS_FAIL": true, "TIMEOUT": true, "HTTP_ERR": true}
)

type apiCache struct {
	mu      sync.Mutex
	ts      int64
	summary any
	courts  any
}

var cache apiCache

func invalidateApiCache() {
	cache.mu.Lock()
	cache.ts = 0
	cache.mu.Unlock()
}

func getCached(key string, build func() any) any {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	now := time.Now().UnixMilli()
	if cache.ts == 0 || now-cache.ts > APICacheTTLMs {
		cache.ts = now
		cache.summary, cache.courts = nil, nil
	}
	switch key {
	case "summary":
		if cache.summary == nil {
			cache.summary = build()
		}
		return cache.summary
	default:
		if cache.courts == nil {
			cache.courts = build()
		}
		return cache.courts
	}
}

func clampDays(raw string) int {
	if raw == "" {
		return 7
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 7
	}
	if n < 1 {
		return 1
	}
	if n > 31 {
		return 31
	}
	return n
}

type CourtRow struct {
	CourtTarget
	Status    string  `json:"status"`
	LastTs    int64   `json:"lastTs"`
	HTTPCode  *int    `json:"httpCode"`
	TotalMs   int64   `json:"totalMs"`
	Uptime24h float64 `json:"uptime24h"`
	Probes24h int     `json:"probes24h"`
	Down24h   int     `json:"down24h"`
}

func buildCourtRows(courts []CourtTarget, state map[string]StateEntry, probes []ProbeResult) []CourtRow {
	byCode := map[string][]ProbeResult{}
	for _, p := range probes {
		byCode[p.Code] = append(byCode[p.Code], p)
	}
	rows := make([]CourtRow, 0, len(courts))
	for _, c := range courts {
		s := state[c.Code]
		ps := byCode[c.Code]
		ok := 0
		for _, p := range ps {
			if p.Status == "OK" {
				ok++
			}
		}
		status := "UNKNOWN"
		if s.Status != "" {
			status = s.Status
		}
		uptime := 0.0
		if len(ps) > 0 {
			uptime = float64(ok) / float64(len(ps))
		}
		rows = append(rows, CourtRow{
			CourtTarget: c, Status: status, LastTs: s.TS, HTTPCode: s.HTTPCode, TotalMs: s.TotalMs,
			Uptime24h: uptime, Probes24h: len(ps), Down24h: len(ps) - ok,
		})
	}
	return rows
}

type Server struct {
	sched   *Scheduler
	courts  []CourtTarget
	storage *Storage
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/summary", s.handleSummary)
	mux.HandleFunc("/api/courts", s.handleCourts)
	mux.HandleFunc("/api/history", s.handleHistory)
	mux.HandleFunc("/api/incidents", s.handleIncidents)
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}))

	sub, err := fs.Sub(publicFS, "public")
	if err != nil {
		log.Fatal(err)
	}
	static := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	}))
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	payload := getCached("summary", func() any { return s.buildSummary() })
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleCourts(w http.ResponseWriter, r *http.Request) {
	payload := getCached("courts", func() any {
		return buildCourtRows(s.courts, s.storage.LoadState(), s.storage.ReadProbes(1, ""))
	})
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days := clampDays(q.Get("days"))
	code := q.Get("code")
	writeJSON(w, http.StatusOK, s.storage.ReadProbes(days, code))
}

func (s *Server) handleIncidents(w http.ResponseWriter, r *http.Request) {
	days := clampDays(r.URL.Query().Get("days"))
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	out := []Incident{}
	for _, i := range s.sched.GetIncidents() {
		if i.EndTs == nil || *i.EndTs >= cutoff {
			out = append(out, i)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) buildSummary() map[string]any {
	state := s.storage.LoadState()
	probes7 := s.storage.ReadProbes(7, "")
	cutoff24h := time.Now().Add(-24 * time.Hour).UnixMilli()
	probes24 := make([]ProbeResult, 0, len(probes7))
	for _, p := range probes7 {
		if p.TS >= cutoff24h {
			probes24 = append(probes24, p)
		}
	}
	rows := buildCourtRows(s.courts, state, probes24)

	statusCounts := map[string]int{}
	for _, r := range rows {
		statusCounts[r.Status]++
	}

	uptimeSum, withData := 0.0, 0
	for _, r := range rows {
		if r.Probes24h > 0 {
			uptimeSum += r.Uptime24h
			withData++
		}
	}
	uptime24h := 0.0
	if withData > 0 {
		uptime24h = uptimeSum / float64(withData)
	}

	ok7, total7 := 0, 0
	for _, p := range probes7 {
		total7++
		if okStatuses[p.Status] {
			ok7++
		}
	}
	ok7ratio := 0.0
	if total7 > 0 {
		ok7ratio = float64(ok7) / float64(total7)
	}

	lastWave := int64(0)
	for _, r := range rows {
		if r.LastTs > lastWave {
			lastWave = r.LastTs
		}
	}

	ms := []int64{}
	for _, p := range probes24 {
		if p.Status == "OK" && p.TotalMs > 0 {
			ms = append(ms, p.TotalMs)
		}
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i] < ms[j] })
	median := int64(0)
	if len(ms) > 0 {
		median = ms[len(ms)/2]
	}

	bad24, banned24 := 0, 0
	for _, p := range probes24 {
		if badStatuses[p.Status] {
			bad24++
		}
		if p.Status == "BANNED" {
			banned24++
		}
	}

	return map[string]any{
		"courtsTotal": len(rows),
		"statusCounts": statusCounts,
		"uptime24h": uptime24h,
		"ok7": ok7ratio,
		"probes7": total7,
		"probes24h": len(probes24),
		"bad24h": bad24,
		"banned24h": banned24,
		"lastWave": lastWave,
		"medianMs": median,
		"now": time.Now().UnixMilli(),
	}
}

// startServer — HTTP на host:port; при port=0 берёт случайный. Возвращает фактический порт.
func startServer(cfg Config, sched *Scheduler, storage *Storage, courts []CourtTarget, host string) (int, error) {
	srv := &Server{sched: sched, courts: courts, storage: storage}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		if err := http.Serve(ln, srv.handler()); err != nil {
			log.Println("API:", err)
		}
	}()
	log.Printf("дашборд: http://127.0.0.1:%d", port)
	return port, nil
}
