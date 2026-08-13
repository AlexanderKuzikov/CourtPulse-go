package main

import (
	"testing"
)

func newTestScheduler(t *testing.T) *Scheduler {
	t.Helper()
	st, err := NewStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return NewScheduler(st, []CourtTarget{
		{Code: "59MS0001", Name: "Участок № 1", CourtType: "Мировой", Host: "1.perm.msudrf.ru"},
		{Code: "59RS0001", Name: "Районный суд", CourtType: "Районный", Host: "dzerjin.perm.sudrf.ru"},
	})
}

func courtOf(s *Scheduler, code string) CourtTarget {
	for _, c := range s.courts {
		if c.Code == code {
			return c
		}
	}
	return CourtTarget{}
}

func probe(status string) ProbeResult {
	return ProbeResult{TS: 1000, Code: "59MS0001", Status: status, TotalMs: 400}
}

// Порог 3: 2 неудачи → инцидента нет, 3-я создаёт с ts/reason первой неудачи.
func TestIncidentThreshold(t *testing.T) {
	s := newTestScheduler(t)
	c := courtOf(s, "59MS0001")

	s.updateIncidents(c, probe("TIMEOUT"))
	s.updateIncidents(c, probe("TIMEOUT"))
	if got := len(s.GetIncidents()); got != 0 {
		t.Fatalf("после 2 неудач инцидентов: %d, ожидалось 0", got)
	}
	p3 := ProbeResult{TS: 5000, Code: "59MS0001", Status: "HTTP_ERR", TotalMs: 100}
	s.updateIncidents(c, p3)
	inc := s.GetIncidents()
	if len(inc) != 1 {
		t.Fatalf("после 3 неудач инцидентов: %d, ожидалось 1", len(inc))
	}
	if inc[0].StartTs != 1000 {
		t.Errorf("startTs = %d, ожидался ts первой неудачи 1000", inc[0].StartTs)
	}
	if inc[0].Reason != "TIMEOUT" {
		t.Errorf("reason = %s, ожидался TIMEOUT", inc[0].Reason)
	}
	if inc[0].Probes != 3 {
		t.Errorf("probes = %d, ожидалось 3", inc[0].Probes)
	}
	if inc[0].EndTs != nil {
		t.Error("инцидент должен быть открыт")
	}
}

// Восстановление: OK закрывает открытый инцидент.
func TestIncidentRecovery(t *testing.T) {
	s := newTestScheduler(t)
	c := courtOf(s, "59MS0001")
	s.updateIncidents(c, probe("TIMEOUT"))
	s.updateIncidents(c, probe("TIMEOUT"))
	s.updateIncidents(c, probe("TIMEOUT"))
	ok := ProbeResult{TS: 9000, Code: "59MS0001", Status: "OK", TotalMs: 300}
	s.updateIncidents(c, ok)
	inc := s.GetIncidents()
	if len(inc) != 1 || inc[0].EndTs == nil {
		t.Fatalf("инцидент должен быть закрыт: %+v", inc)
	}
	if *inc[0].EndTs != 9000 {
		t.Errorf("endTs = %d, ожидался 9000", *inc[0].EndTs)
	}
	// новая серия после восстановления → новый инцидент
	s.updateIncidents(c, probe("TIMEOUT"))
	s.updateIncidents(c, probe("TIMEOUT"))
	s.updateIncidents(c, probe("TIMEOUT"))
	if got := len(s.GetIncidents()); got != 2 {
		t.Fatalf("ожидалось 2 инцидента, получено %d", got)
	}
}

// Стрик сбрасывается на OK: fail, OK, fail, fail → инцидента нет.
func TestIncidentStreakReset(t *testing.T) {
	s := newTestScheduler(t)
	c := courtOf(s, "59MS0001")
	s.updateIncidents(c, probe("TIMEOUT"))
	s.updateIncidents(c, ProbeResult{TS: 2000, Code: "59MS0001", Status: "OK", TotalMs: 300})
	s.updateIncidents(c, probe("TIMEOUT"))
	s.updateIncidents(c, probe("TIMEOUT"))
	if got := len(s.GetIncidents()); got != 0 {
		t.Fatalf("стрик должен был сброситься, инцидентов: %d", got)
	}
}
