// CourtPulse — мониторинг доступности сайтов судов ГАС «Правосудие»
// Пермский край (регион 59). Go-порт Node-версии: один бинарник, дашборд в WebView.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
)

var (
	headless  = flag.Bool("headless", false, "без окна: только HTTP-сервер и мониторинг")
	once      = flag.Bool("once", false, "одна волна проб и выход (диагностика)")
	limit     = flag.Int("limit", 0, "проверить только первые N судов (для отладки)")
	port      = flag.Int("port", 0, "порт HTTP-сервера (0 = случайный; headless по умолчанию 8781)")
	dataDir   = flag.String("data-dir", "data", "каталог данных (probes/, state.json, incidents.json)")
	install   = flag.Bool("install", false, "автозапуск мониторинга при входе в систему")
	uninstall = flag.Bool("uninstall", false, "убрать автозапуск")
)

func main() {
	log.SetPrefix("[pulse] ")
	flag.Parse()

	if *install || *uninstall {
		if *install {
			fmt.Println(installAutostart())
		} else {
			fmt.Println(uninstallAutostart())
		}
		return
	}

	cfg := Config{DataDir: *dataDir, Port: *port}
	if cfg.Port == 0 {
		if *headless {
			cfg.Port = DefaultPort
		}
		// GUI-режим: 0 = случайный loopback-порт
	}

	if *once {
		os.Exit(runOnce(cfg, *limit))
	}

	storage, err := NewStorage(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	courts, err := LoadRegionCourts(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	sched := NewScheduler(storage, courts)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sched.Run(ctx)

	host := ""
	if !*headless {
		host = "127.0.0.1"
	}
	port, err := startServer(cfg, sched, storage, courts, host)
	if err != nil {
		log.Fatal(err)
	}

	if *headless {
		log.Printf("мониторинг запущен (регион %s, интервал 15 мин)", Region)
		select {} // вечно
	}

	log.Printf("мониторинг запущен (регион %s, интервал 15 мин)", Region)
	runUI(port) // блокирует, пока окно открыто; закрытие окна = выход
}

func runOnce(cfg Config, limit int) int {
	storage, err := NewStorage(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	courts, err := LoadRegionCourts(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	sched := NewScheduler(storage, courts)
	return sched.StartOnce(context.Background(), limit)
}
