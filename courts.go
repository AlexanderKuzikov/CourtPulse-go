package main

// Справочник судов: фильтр региона, дедуп хостов, приоритет типов,
// срезание « Пермского края» у мировых и районных — 1:1 с src/courts.ts.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Встроенный справочник по умолчанию — exe самодостаточен; файл рядом перекрывает.
// import _ "embed" (а не именованный): в Go 1.25+/1.26 именованный импорт embed без
// реальной ссылки на embed.FS считается неиспользованным при //go:embed в []byte.
//
//go:embed data_default/courts.json
var defaultCourtsJSON []byte

type CourtTarget struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	CourtType string `json:"courtType"`
	Host      string `json:"host"`
	Base      string `json:"base"`
}

type rawCourt struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	CourtType string `json:"court_type"`
	Website  string `json:"website"`
}

var courtTypeLabels = map[string]string{
	"MS": "Мировой", "RS": "Районный", "OS": "Краевой", "AS": "Арбитражный",
	"VS": "Верховный", "KAS": "Кассационный", "GV": "Гарнизонный", "OV": "Окружной",
	"KV": "Военный", "AV": "Апелляционный", "KJ": "Кассационный", "AJ": "Апелляционный",
	"AA": "Апелляционный", "AO": "Апелляционный", "UD": "Прочее",
}

// Порядок отображения: краевой, арбитражный, районные, участки.
var typePriority = map[string]int{
	"Краевой": 0, "Арбитражный": 1, "Районный": 2, "Мировой": 3,
}

var hostRe = regexp.MustCompile(`\.(sudrf|msudrf|arbitr)\.ru$`)
var suffixRe = regexp.MustCompile(`\s+Пермского края$`)

// LoadRegionCourts читает data/courts.json (или рядом с exe), фильтрует регион.
func LoadRegionCourts(dataDir string) ([]CourtTarget, error) {
	paths := []string{
		filepath.Join(dataDir, "courts.json"),
		"courts.json", // рядом с exe — override
	}
	var raw struct {
		Courts []rawCourt `json:"courts"`
	}
	var rawData []byte
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err == nil {
			rawData = b
			break
		}
	}
	if rawData == nil {
		rawData = defaultCourtsJSON // вшитый справочник — exe работает из коробки
	}
	if err := json.Unmarshal(rawData, &raw); err != nil {
		return nil, fmt.Errorf("courts.json: %w", err)
	}

	seen := make(map[string]bool)
	out := make([]CourtTarget, 0, len(raw.Courts))
	for _, c := range raw.Courts {
		if !strings.HasPrefix(c.Code, Region) {
			continue
		}
		host, err := hostFromWebsite(c.Website)
		if err != nil || !hostRe.MatchString(host) || seen[host] {
			continue
		}
		seen[host] = true
		ct := courtTypeLabels[c.CourtType]
		if ct == "" {
			ct = c.CourtType
		}
		name := strings.Replace(c.Name, "Судебный участок №", "Участок №", 1)
		if ct == "Мировой" || ct == "Районный" {
			name = suffixRe.ReplaceAllString(name, "")
		}
		out = append(out, CourtTarget{
			Code: c.Code, Name: name, CourtType: ct, Host: host,
			Base: strings.TrimPrefix(host, firstLabel(host)+"."),
		})
	}

	sort.Slice(out, func(i, j int) bool {
		pi, pok := typePriority[out[i].CourtType]
		pj, pjok := typePriority[out[j].CourtType]
		if !pok {
			pi = 9
		}
		if !pjok {
			pj = 9
		}
		if pi != pj {
			return pi < pj
		}
		return out[i].Code < out[j].Code
	})
	return out, nil
}

func firstLabel(host string) string {
	if i := strings.IndexByte(host, '.'); i >= 0 {
		return host[:i]
	}
	return host
}

func hostFromWebsite(website string) (string, error) {
	// http://1.perm.msudrf.ru → 1.perm.msudrf.ru
	s := strings.TrimPrefix(website, "http://")
	s = strings.TrimPrefix(s, "https://")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return "", fmt.Errorf("empty host")
	}
	return s, nil
}
