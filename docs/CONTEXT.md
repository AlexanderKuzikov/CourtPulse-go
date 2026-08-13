# CourtPulse-go — CONTEXT

> Последнее обновление: 2026-08-13

## Статус
| Компонент | Статус | Заметка |
|-----------|--------|---------|
| Ядро | ✅ | порт 1:1 из Node-версии: probe (1 коннект), scheduler (streak-инциденты), storage (атомарные записи) |
| API | ✅ | те же роуты, кэш TTL 45с, no-cache, embed.FS статика |
| UI | ✅ | webview_go, loopback 127.0.0.1:0 + Navigate (правило №10 knowledge) |
| Тесты | ✅ | 11 тестов: классификация, инциденты (порог/восстановление/стрик), cutoff, битые строки, day rollover, регион/хост-фильтр, вшитый справочник |
| Проверено | ✅ | --once --limit=3: 3/3 OK за 4.3с; headless :8898 — дашборд (183 строки, ссылки, сортировка) через Playwright; GUI-exe запускается |

## Open-проблемы
| # | Priority | Описание |
|---|----------|----------|
| 1 | med | Трей-иконка (systray): сейчас закрытие окна = выход; для 24/7 — `--headless` + автозапуск |
| 2 | low | Linux-сборка не проверена на реальной Ubuntu (нужен libwebkit2gtk-4.0-dev) |
| 3 | low | Linux-бинарь собрать на целевой машине (cross-compile c cgo не делается) |

## Журнал работ
| Дата | Изменение |
|------|-----------|
| 2026-08-13 | WSL GUI-сага: WebKitGTK в WSLg на этой машине не выводит окно на рабочий стол Windows (релей WSLg сломан: пингвин + «[WARN: COPY MODE]», поверхность не доезжает). Приложение при этом РАБОТАЕТ: окно X создаётся (xwininfo), контент рендерится (скриншот import → пиксели дашборда подтверждены), headless/API/пробы — ок. Решение для WSL: автодетект WSL_DISTRO_NAME → DISPLAY=:0 + GDK_BACKEND=x11 + LIBGL_DRI3_DISABLE=1 + LIBGL_ALWAYS_SOFTWARE=1 + GALLIUM_DRIVER=llvmpipe (вшито в ui.go). ВЫВОД: дисплейный слой проверяется ТОЛЬКО на реальном Ubuntu/VM; WSL для GUI-проверок не годится на этой машине. ОТКРЫТО: проверка GUI на реальном Ubuntu (VM VirtualBox, ~30 мин) |
| 2026-08-13 | Порт Node-версии в Go (новый репо): main/config/courts/probe/scheduler/storage/api/ui/autostart (win+linux). courts.json вшит (data_default/). Найдена регрессия Go 1.25.12+/1.26.x: //go:embed в string/[]byte с именованным импортом → «imported and not used» (embed.FS работает) — фикс `import _ "embed"`. 11 тестов зелёные. Смоук: реальные пробы 3/3 OK, дашборд в Playwright, GUI-exe запущен |

## Структура
```
см. README.md
```
