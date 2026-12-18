# HTTP API, SSE, диагностика и структура Frontend (Svelte 5)

Подсистема связывает встроенный в бинарник SPA-фронтенд (Svelte 5 + Tailwind CSS v4) с Go-бэкендом через REST API и поток событий SSE.

## Схема взаимодействия

```mermaid
flowchart LR
    SPA["Frontend SPA<br/>Svelte 5 + Runes<br/>(встроен как .gz)"] -- "REST JSON" --> MUX["api.Server<br/>RequireSession"]
    SPA <-- "GET /api/events (SSE)" --> SSE["api.SSEHub"]
    MUX --> SYS["handlers_system.go<br/>+ diagnostics.go + sysmon"]
    MUX --> CMP["handlers_components.go"]
    MUX --> MOD["/api/modules/vk-turn/*<br/>(requireComponentActive)"]
```

## Ключевые файлы и роли

| Файл | Ответственность |
|---|---|
| `internal/api/server.go`, `embed.go` | Сборка `http.ServeMux`, подключение `RequireSession`, монтирование модулей и отдача встроенного `.gz` SPA из `internal/api/web/` |
| `internal/api/handlers_auth.go` | `GET /api/auth/status`, `POST /api/auth/login`, `POST /api/auth/logout` |
| `internal/httpx/json.go` | Общие HTTP-хелперы (`WriteJSON`, `WriteError`, `DecodeJSON`, потоковый `ReadMultipartFilePart` без буферизации в RAM) |
| `internal/api/handlers_system.go`, `handlers_network.go`, `handlers_settings.go`, `handlers_update.go`, `handlers_backup.go` | Информация о роутере, ресурсы `sysmon`, рестарт, политики/внешний IP/DNS, настройки, обновления/ветки/changelog, выборочные бэкапы и авто-снапшоты |
| `internal/api/handlers_components.go` | Список/обновление/установка/удаление/включение/выключение компонентов и артефактов (ядер) |
| `internal/api/diagnostics.go` | Формирование сводки для Issue и санитизированного архива логов (вырезает пароли, токены, куки) |
| `internal/api/sse.go` | `SSEHub`: трансляция событий в реальном времени (`/api/events`) |
| `internal/sysmon/{sampler,parse,proc_linux}.go` | On-demand сбор CPU и RAM (`VmRSS`) дерева процессов `keenloom` через `/proc` без фонового опроса и внешних форков |
| `internal/modules/vkturn/handlers_{accounts,instances,cores}.go` | REST-маршруты модуля `vk-turn` (аккаунты, VK QR, инстансы, декод/выдача ссылок, presence, логи, ядра) |
| `frontend/src/lib/api/` | Модульный типизированный HTTP-клиент (`client.ts`, `types.ts`, `system.ts`, `vkturn.ts`, `hub.ts`, `index.ts`) |
| `frontend/src/lib/utils/` | Общие утилиты: форматирование (`format.ts`), ошибки (`errors.ts`), буфер (`clipboard.ts`), `debounce` и `createPoller` (`async.ts`) |
| `frontend/src/lib/components/{ui,layout}/` | Базовые UI-примитивы (`Modal`, `ConfirmDialog`, `LiveLogModal`, `MoreMenu`, `Icon`, `CopyButton`, `StatusBadge`, `InfoTip`, `ComponentGuard`) и оболочка (`LoginScreen`, `Topbar`, `Sidebar`, `ToastHost`, `PageHeader`) |
| `frontend/src/lib/features/{vkturn,hub,settings}/` | Доменные компоненты, единые Create/Edit-модалки и вкладки разделов |
| `frontend/src/lib/{app,vkturn,hub,theme,ui}.svelte.ts` | Реактивные сторы на Svelte 5 runes (`$state`, `$derived`): глобальное состояние + SSE + `onLogout` (`app`), данные модулей (`vkturn`, `hub`), тема (`theme`), UI-флаги и `confirm()` (`ui`) |

## Карта REST API

### Публичные маршруты (без сессии)
- `GET /api/auth/status` (возвращает статус сессии + публичные поля `routerModel`, `routerShort`, `hostname`), `POST /api/auth/login`, `POST /api/auth/logout`

### Системные маршруты (`internal/api/server.go`, требуют сессию)
- **Система и диагностика:** `GET /api/system/info`, `GET /api/system/resources`, `GET /api/system/logs`, `GET /api/system/diagnostics/logs`, `GET /api/system/external-host`, `GET /api/system/dns-info`, `GET /api/ndms/policies`, `POST /api/system/restart`
- **Настройки:** `GET /api/settings`, `PATCH /api/settings`
- **Обновления:** `GET /api/system/update`, `GET /api/system/update/branches`, `GET /api/system/update/changelog`, `POST /api/system/update/apply`
- **Бэкапы и снапшоты:** `GET /api/system/backups/sections`, `POST /api/system/backups/export`, `POST /api/system/backups/inspect`, `POST /api/system/backups/restore`, `GET /api/system/snapshots`, `GET /api/system/snapshots/{id}/download`, `DELETE /api/system/snapshots/{id}`
- **Компоненты и артефакты:** `GET /api/components`, `POST /api/components/refresh`, `POST /api/components/{id}/{install,uninstall,enable,disable}`, `POST /api/components/{id}/artifacts/{engine}/{install,upload}`, `DELETE /api/components/{id}/artifacts/{engine}`
- **События:** `GET /api/events` (SSE)

### Маршруты модуля `vk-turn` (`/api/modules/vk-turn/...`)
- **Аккаунты:** `/accounts`, `/accounts/import`, `/accounts/vk-qr/start`, `/accounts/vk-qr/{sid}`, `/accounts/vk-qr/{sid}/validate`, проверка/удаление
- **Инстансы:** CRUD клиентов и серверов, `start`/`stop`/`restart`, `decode-link`, `suggest`, `presence`, логи инстанса, управление пользователями сервера и генерация их ссылок (`mrtt://`, `qwdtt://`, `wdtt://`)
- **Ядра:** статус, установка, загрузка и удаление ядер через `handlers_cores.go`

### Маршруты модуля `hub` (`/api/modules/hub/...`)
- **Статус, логи и подбор:** `GET /status`, `GET /logs`, `GET /suggest`
- **Хаб и узлы:** `POST|PATCH|DELETE /hub`, `POST /hub/transport/{apply,cancel}` (двухфазная миграция WG/AWG и порта), `POST /hub/nodes`, `PATCH|DELETE /hub/nodes/{id}`, `POST /hub/nodes/{id}/approve-subnets`, `GET /hub/nodes/{id}/invite`
- **Узел (Spoke):** `POST /invite/decode`, `POST /spoke/connect`, `PATCH|DELETE /spoke`, `POST /spoke/toggle`, `POST /spoke/checkin`
- **Control API (внутри туннеля Хаба, TLS + SPKI pin):** `POST /hub/checkin`, `POST /hub/goodbye`
- **Удалённое администрирование (внутренний эндпоинт):** `ANY /nodes/{id}/proxy/{keenloom|ndms}/{rest...}` (под `RequireSession`)

## Карта страниц и модулей Frontend

Страницы в `frontend/src/routes/` выступают тонкими координаторами; формы, модалки и вкладки вынесены в `frontend/src/lib/features/`:

| Файл / директория | Ответственность |
|---|---|
| `frontend/src/routes/+layout.svelte` + `lib/components/layout/` | Тонкая оболочка + `LoginScreen`, `Topbar`, `Sidebar`, `ToastHost`, `PageHeader`, глобальный `ConfirmDialog` |
| `frontend/src/routes/+page.svelte` | «Обзор системы»: карточки роутера, активные выходы, сводка модулей |
| `frontend/src/routes/settings/+page.svelte` + `lib/features/settings/` | 6 вкладок (`GeneralTab`, `ComponentsTab`, `UpdatesTab`, `BackupsTab`, `AccessTab`, `SystemTab`) + `ChangelogModal` (`changelog.ts`), `CoresModal`, `BackupExportModal`, `BackupRestoreModal` и общий `LiveLogModal` |
| `frontend/src/routes/hub/+page.svelte` + `lib/features/hub/` | Выбор роли, карточки Хаба и Узла; единые модалки `HubFormModal`, `HubNodeModal`, `SpokeFormModal`, `InviteModal`, `SubnetList`, `RemoteAdminLinks`, `asc.ts` и общий `LiveLogModal` |
| `frontend/src/routes/vk-turn/*/+page.svelte` + `lib/features/vkturn/` | Единые модалки `ServerFormModal`, `ServerUserModal`, `ClientFormModal`, а также `UserLinkModal`, `VkQrModal`, `AccountImportModal`, `helpers.ts` и общий `LiveLogModal` |
| `frontend/src/app.css` + `frontend/src/styles/` | Модульные стили (`tokens.css` с `@theme inline`, `base.css`, `forms.css`, `components.css`), светлая/тёмная темы и мобильные медиа-запросы |

## Инварианты и грабли (Gotchas)

- Меню VK TURN ведёт на `/vk-turn`. После загрузки инстансов страница выбирает вкладку и заменяет запись истории. Вложенные маршруты открываются напрямую. В `localStorage` сохраняются явный выбор вкладки и идентификаторы раскрытых списков. Устаревшие ID серверов удаляются после загрузки списка.
- Каждая группа `.kl-tablist` ограничивает область CSS-якоря активной вкладки, чтобы модалка и страница не влияли друг на друга. Без поддержки области якоря используется подчёркивание самой вкладки.

1. **Никаких внешних CDN и `any`:** фронтенд работает в локальной сети роутера (часто без интернета до поднятия туннеля) — все шрифты/ассеты локальные, TypeScript строго без `any`, реактивность строго на Svelte 5 runes (`$state`, `$derived`, `$effect`).
2. **Встроенный `.gz` SPA:** при изменении фронтенда перед сборкой Go-бинарника нужно прогнать `./scripts/build-frontend.sh` (кладёт сжатые файлы в `internal/api/web/`, которые игнорируются Git). Проверять типы через `cd frontend && npm run check`.
3. **Обе темы + мобильная вёрстка:** все новые компоненты должны корректно выглядеть в светлой и тёмной темах и на узких экранах (используйте существующие CSS-токены из `app.css`).
4. **On-demand мониторинг:** `sysmon` и `presence` не запускают фоновые таймеры в бэкенде — опрос идёт только пока пользователь открыл соответствующую вкладку/экран.
