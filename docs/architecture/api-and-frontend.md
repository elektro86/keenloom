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
| `internal/api/handlers_system.go` | Информация о роутере, ресурсы `sysmon`, логи сервиса, внешний IP, DNS-инфо, политики NDMS, настройки, обновления/ветки/changelog, рестарт |
| `internal/api/handlers_components.go` | Список/обновление/установка/удаление/включение/выключение компонентов и артефактов (ядер) |
| `internal/api/diagnostics.go` | Формирование сводки для Issue и санитизированного архива логов (вырезает пароли, токены, куки) |
| `internal/api/sse.go` | `SSEHub`: трансляция событий в реальном времени (`/api/events`) |
| `internal/sysmon/{sampler,parse,proc_linux}.go` | On-demand сбор CPU и RAM (`VmRSS`) дерева процессов `keenloom` через `/proc` без фонового опроса и внешних форков |
| `internal/modules/vkturn/handlers_{accounts,instances,cores}.go` | REST-маршруты модуля `vk-turn` (аккаунты, VK QR, инстансы, декод/выдача ссылок, presence, логи, ядра) |
| `frontend/src/lib/api.ts` | Единый типизированный HTTP-клиент и TypeScript-типы всех ответов API |
| `frontend/src/lib/{app,vkturn,hub,theme,ui}.svelte.ts` | Реактивные сторы на Svelte 5 runes (`$state`, `$derived`): глобальное состояние + SSE (`app`), данные модулей (`vkturn`, `hub`), тема (`theme`), UI-флаги (`ui`) |

## Карта REST API

### Публичные маршруты (без сессии)
- `GET /api/auth/status` (возвращает статус сессии + публичные поля `routerModel`, `routerShort`, `hostname`), `POST /api/auth/login`, `POST /api/auth/logout`

### Системные маршруты (`internal/api/server.go`, требуют сессию)
- **Система и диагностика:** `GET /api/system/info`, `GET /api/system/resources`, `GET /api/system/logs`, `GET /api/system/diagnostics/logs`, `GET /api/system/external-host`, `GET /api/system/dns-info`, `GET /api/ndms/policies`, `POST /api/system/restart`
- **Настройки:** `GET /api/settings`, `PATCH /api/settings`
- **Обновления:** `GET /api/system/update`, `GET /api/system/update/branches`, `GET /api/system/update/changelog`, `POST /api/system/update/apply`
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

## Карта крупных страниц Frontend (Hotspot Map)

Крупные `.svelte`-страницы содержат по 600–1 700 строк. Чтобы не читать файл целиком, ориентируйся по секциям и ищи через `grep` по ключевым маркерам:

| Файл | Секции / вкладки и модалки |
|---|---|
| `frontend/src/routes/+layout.svelte` | Форма входа (`handleLogin` + `retryCountdown` + модель/имя роутера), сайдбар и навигация по `ComponentInfo` (+ ссылка GitHub), верхний заголовок (`pageMeta`), хост тостов (`toastHost` popover), bootstrap + `app.disconnectSSE()` |
| `frontend/src/routes/+page.svelte` | «Обзор системы»: карточки роутера, активные выходы, сводка модулей |
| `frontend/src/routes/settings/+page.svelte` | 5 вкладок (`activeTab`: `general`, `components`, `updates`, `access`, `system`) + модалки `Live Service Log Modal` (`svcLogDlg`), `Changelog Modal` (`changelogDlg`, парсер секций `parsedChangelog`) и `Component Cores Modal` (`coresDlg`) |
| `frontend/src/routes/hub/+page.svelte` | Выбор роли, карточка Хаба со свёрнутым по умолчанию аккордеоном «Узлы», карточка Узла с «Отдаём сети» в хедере и аккордеоном «Доступные устройства» (Хаб + Spoke-to-Spoke); 2-табовые модалки создания/редактирования Хаба и Узла, модалки добавления/редактирования узла, выдачи ссылки `klhub://` и живого лога (`logDlg`) |
| `frontend/src/routes/vk-turn/servers/+page.svelte` | Список серверов с раскрываемым блоком пользователей и presence; модалки `Add Server` (`addDlg`) и `Edit Server` (`editDlg`) по 2 вкладкам (секции: «Общее и доступ», «Адрес и аккаунты/VK-звонок», «Порты и подсеть», «DNS для клиентов»), модалки пользователя (`userDlg`, `editUserDlg`), выдачи ссылки/QR (`linkDlg`), живого лога (`logDlg`) |
| `frontend/src/routes/vk-turn/clients/+page.svelte` | Список клиентских туннелей, импорт по ссылке (`decode-link`), модалки добавления/редактирования (3 вкладки), живой лог |
| `frontend/src/routes/vk-turn/accounts/+page.svelte` | Список аккаунтов VK/MAX в `Vault`, ручной импорт токена/кук, мастер QR-авторизации VK |
| `frontend/src/app.css` | CSS-переменные светлой и тёмной тем (`:root` / `[data-theme="dark"]`), базовые компоненты (`.kl-section`, карточки, бейджи, тултипы, таблицы) и мобильные медиа-запросы |

## Инварианты и грабли (Gotchas)

1. **Никаких внешних CDN и `any`:** фронтенд работает в локальной сети роутера (часто без интернета до поднятия туннеля) — все шрифты/ассеты локальные, TypeScript строго без `any`, реактивность строго на Svelte 5 runes (`$state`, `$derived`, `$effect`).
2. **Встроенный `.gz` SPA:** при изменении фронтенда перед сборкой Go-бинарника нужно прогнать `./scripts/build-frontend.sh` (кладёт сжатые файлы в `internal/api/web/`, которые игнорируются Git). Проверять типы через `cd frontend && npm run check`.
3. **Обе темы + мобильная вёрстка:** все новые компоненты должны корректно выглядеть в светлой и тёмной темах и на узких экранах (используйте существующие CSS-токены из `app.css`).
4. **On-demand мониторинг:** `sysmon` и `presence` не запускают фоновые таймеры в бэкенде — опрос идёт только пока пользователь открыл соответствующую вкладку/экран.
