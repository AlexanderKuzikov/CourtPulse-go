# CourtPulse-go — Instructions for AI Agents

Go-порт CourtPulse: мониторинг доступности сайтов судов ГАС «Правосудие»
(Пермский край). Один бинарник + встроенный дашборд (WebView2/WebKitGTK).
Единственная зависимость: `github.com/webview/webview_go` (cgo).

## Commands

- **build win:** `go build -ldflags="-s -w -H windowsgui" -o CourtPulse.exe .` (иконка — из `rsrc_windows_amd64.syso`, регенерировать при смене icon.ico: `rsrc -ico icon.ico -o rsrc_windows_amd64.syso`)
- **build linux:** `go build -ldflags="-s -w" -o courtpulse .` — на Ubuntu 24.04: `libwebkit2gtk-4.1-dev` (НЕ 4.0 — в 24.04 его нет); webview_go завендорен в `libs/webview_go` с патчем pkg-config на 4.1
- **test:** `go test ./...`
- **run headless:** `go run . --headless --port=8781`

## Conventions

- Ноль зависимостей, кроме webview_go (завендорен в libs/, как ClipNip/CourtDesk)
- Трей (Windows) — чистый syscall (tray_windows.go), БЕЗ getlantern/systray
- Логика ядра — порт Node-версии (D:\GitHub\CourtPulse): правки согласовывать с обеими
- `public/` — КОПИЯ дашборда из Node-версии; после правок дашборда в CourtPulse —
  перекопировать и пересобрать (embed!)
- Коммиты в main напрямую, повелительное наклонение, ≤72 символа

## Do NOT touch

- `data/` — генерируется приложением; `data_default/courts.json` — вшитый справочник
  (копия CourtPulse/data/courts.json, 5.6 МБ)
- WAF ГАС банит за rate-limit: concurrency ≤2, интервал не ниже 15 мин

## Известные грабли (обновить knowledge/go-webview-desktop.md при новых)

- Go 1.25.12+/1.26.x: `//go:embed` в `string`/`[]byte` с именованным импортом
  `"embed"` → «imported and not used». Фикс: `import _ "embed"` (см. courts.go).
  `embed.FS` работает с именованным импортом.
