# CourtPulse-go

Мониторинг доступности сайтов судов ГАС «Правосудие» (Пермский край, регион 59).
Go-порт Node-версии: один бинарник с встроенным дашбордом (WebView2 на Windows,
WebKitGTK на Linux). Ноль внешних файлов для работы — справочник судов вшит.

## Запуск

- **Двойной клик** — окно с дашбордом (loopback-сервер на случайном порту);
  закрытие окна — свёртка в трей (иконка, меню «Показать дашборд» / «Выход»).
- `CourtPulse.exe --headless` — без окна: сервер на :8781 + мониторинг (для автозапуска).
- `CourtPulse.exe --install` / `--uninstall` — автозапуск мониторинга при входе в систему.
- `CourtPulse.exe --once --limit=5` — одна волна проб по 5 судам (диагностика).

Данные пишутся в `data/` рядом с exe (можно перенаправить `--data-dir`).

## Сборка

Windows (требуется gcc для cgo, webview_go):
```bash
go build -ldflags="-s -w -H windowsgui" -o CourtPulse.exe .
```
Иконка exe — ресурс из `icon.ico` (`rsrc_windows_amd64.syso`); регенерация:
```bash
go install github.com/akavel/rsrc@latest
rsrc -ico icon.ico -o rsrc_windows_amd64.syso
```

Linux (Ubuntu 24.04; `libwebkit2gtk-4.1-dev`, webview_go завендорен с патчем на 4.1):
```bash
sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev
go build -ldflags="-s -w" -o courtpulse .
```

## Как работает

Проба каждого суда: DNS → TCP(443) → TLS (кривые сертификаты ГАС — без проверки) →
HTTP GET `/`. Волны каждые 15 мин, concurrency 2, gap 2с, jitter ≤30с.
Статусы: OK / BANNED (403/429) / HTTP_ERR / DNS_FAIL / CONNECT_FAIL / TLS_FAIL / TIMEOUT.
Инцидент — ≥3 неудач подряд (streak-счётчик, порог 3).

## Структура

```
main.go        флаги, запуск
config.go      таймауты и параметры волны
courts.go      справочник (вшит, data_default/) + приоритет типов
probe.go       DNS → TCP+TLS → HTTP (один коннект на пробу)
scheduler.go   волны, jitter, gap, инциденты
storage.go     JSONL-пробы по дням, state/incidents (атомарные записи)
api.go         HTTP API + статика из embed.FS (кэш TTL 45с)
ui.go          окно дашборда (webview_go)
public/        дашборд (vanilla JS + uPlot) — копия из Node-версии
```
