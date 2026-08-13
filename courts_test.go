package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Вшитый справочник: пустой dataDir → дефолт (183 суда региона 59, приоритетный порядок).
func TestLoadRegionCourtsEmbeddedDefault(t *testing.T) {
	courts, err := LoadRegionCourts(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(courts) != 183 {
		t.Fatalf("ожидалось 183 суда, получено %d", len(courts))
	}
	if courts[0].CourtType != "Краевой" {
		t.Errorf("первый должен быть Краевой, получен %s", courts[0].CourtType)
	}
	if courts[1].CourtType != "Арбитражный" {
		t.Errorf("второй должен быть Арбитражный, получен %s", courts[1].CourtType)
	}
	last := courts[len(courts)-1]
	if last.CourtType != "Апелляционный" {
		t.Errorf("последний должен быть Апелляционный, получен %s", last.CourtType)
	}
	for _, c := range courts {
		if c.CourtType == "Мировой" || c.CourtType == "Районный" {
			if hasSuffix(c.Name, "Пермского края") {
				t.Errorf("суффикс « Пермского края» не срезан: %s", c.Name)
			}
		}
	}
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

// Файловый справочник: фильтр региона, хост-фильтр (sudrf/msudrf/arbitr), дедуп, приоритет.
func TestLoadRegionCourtsFromFile(t *testing.T) {
	dir := t.TempDir()
	fixture := `{"courts":[
		{"code":"59OS0001","name":"Пермский краевой суд","court_type":"OS","website":"http://oblsud.perm.sudrf.ru"},
		{"code":"59AS0050","name":"Арбитражный суд Пермского края","court_type":"AS","website":"http://perm.arbitr.ru"},
		{"code":"59MS0001","name":"Судебный участок № 1 Дзержинского судебного района г. Перми Пермского края","court_type":"MS","website":"http://1.perm.msudrf.ru"},
		{"code":"59MS0002","name":"Судебный участок № 2 Пермского края","court_type":"MS","website":"http://1.perm.msudrf.ru"},
		{"code":"59RS0001","name":"Дзержинский районный суд г. Перми","court_type":"RS","website":"http://dzerjin.perm.sudrf.ru"},
		{"code":"77MS0001","name":"Московский участок","court_type":"MS","website":"http://1.msk.msudrf.ru"},
		{"code":"59XX0001","name":"Чужой сайт","court_type":"MS","website":"http://example.com"},
		{"code":"59MS0003","name":"Участок № 3","court_type":"MS","website":"http://3.perm.msudrf.ru"}
	]}`
	if err := os.WriteFile(filepath.Join(dir, "courts.json"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	courts, err := LoadRegionCourts(dir)
	if err != nil {
		t.Fatal(err)
	}
	types := make([]string, len(courts))
	for i, c := range courts {
		types[i] = c.CourtType
	}
	want := []string{"Краевой", "Арбитражный", "Районный", "Мировой", "Мировой"}
	for i := range want {
		if i >= len(types) || types[i] != want[i] {
			t.Fatalf("порядок: %v, ожидалось %v (хвост %v)", types, want, types[min(i, len(types)-1):])
		}
	}
	// 77-й регион и example.com отфильтрованы, дубль хоста 1.perm.msudrf.ru схлопнут
	if len(courts) != 5 {
		t.Fatalf("ожидалось 5 судов, получено %d: %v", len(courts), types)
	}
	for _, c := range courts {
		if c.Code == "59MS0001" && hasSuffix(c.Name, "Пермского края") {
			t.Errorf("суффикс не срезан: %s", c.Name)
		}
	}
}
