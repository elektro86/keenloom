# Руководство разработчика (`DEVELOPMENT.md`)

## Требования к окружению

- **Go 1.25+** (`CGO_ENABLED=0` — статическая кросс-компиляция для `arm64`, `mipsle`, `mips` без внешних C-тулчейнов)
- **Node.js 22+ / npm 10+** (сборка фронтенда Svelte 5 + Tailwind CSS v4)
- **bash / GNU tar / gzip** (для упаковки `.ipk` через `scripts/build-ipk.sh`; на Windows — Git Bash или WSL)

## Архитектура

Подробные схемы взаимодействия, контракты, пути на роутере и инварианты вынесены в тематические справочники `docs/architecture/`:

| Документ | Что покрывает |
|---|---|
| [network-and-ndms.md](docs/architecture/network-and-ndms.md) | `internal/ndms/`, `internal/netctrl/`, `internal/engines/dns.go` — RCI (`HTTP → SCGI → X-NDMA-TKN`), `OpkgTun`, `SCM_RIGHTS` FD-passing, хуки `55-keenloom.sh`, фаервол `85-keenloom.sh`, DNS |
| [instances-and-engines.md](docs/architecture/instances-and-engines.md) | `internal/instances/`, `internal/engines/{mrtt,qwdtt}/`, `internal/runtime/`, `internal/exitreg/` — жизненный цикл туннелей, `EngineAdapter`, супервизор, порты `qWDTT`, `presence` |
| [auth-and-turnbroker.md](docs/architecture/auth-and-turnbroker.md) | `internal/auth/`, `internal/accounts/`, `internal/turnbroker/` — вход через `/auth` Keenetic (`x-ndw2`/`ndw4`), `Vault` (AES-256-GCM), TURN-брокер (VK, MAX, VK Teams) |
| [modules-cores-updates.md](docs/architecture/modules-cores-updates.md) | `internal/components/`, `internal/cores/`, `internal/updater/`, `cmd/sign-manifest/` — модули, ядра (Ed25519 + откат), самообновление (`Packages.gz` / ветки), CI/CD |
| [api-and-frontend.md](docs/architecture/api-and-frontend.md) | `internal/api/`, `internal/modules/vkturn/`, `internal/sysmon/`, `frontend/` — REST API, SSE, диагностика, Svelte 5 сторы и карта секций крупных страниц |

Точка входа демона — `cmd/keenloom/` (адаптивный `GOMEMLIMIT`/`GOGC` по `/proc/meminfo`, wiring, `-cleanup`), хранение конфигов и атомарная запись — `internal/config/`.

## Стратегия тестирования

В проекте применяется многоуровневая пирамида тестирования для системного сетевого ПО:

1. **Unit-тесты (table-driven, `t.TempDir()`, инъекция часов):** криптография Vault (включая AAD), кодеки ссылок (`mrtt://`, `qwdtt://`, `wdtt://`), `RouterLimiter`, `Backoff`, `RingLog`, генератор `85-keenloom.sh`, парсеры `ndmc`/`components.xml`/`Packages.gz`.
2. **Contract / Fake-тесты системных границ (`httptest.NewServer` + mock WS):**
   - `internal/auth` — эмуляция `x-ndw2` и 3-фазного `x-ndw4-interactive` (Argon2id + HMAC-SHA3-512).
   - `internal/ndms` — эмуляция RCI `/show/interface/`, рекурсивного парсера ошибок HTTP 200 и ротации спула хуков через `rename`.
   - `internal/turnbroker` — сквозной тест VK (`remixsid` → `web_token` → `calls.okcdn.ru`) и MAX (бинарный WebSocket + LZ4 + ротация токена).
   - `internal/cores` и `internal/extension` — проверка Ed25519/SHA-256, распаковки `.tar.gz` и целостности сгенерированного `.zip`.
3. **Fuzz-тесты (Go native `testing.F`):** на внешние входы (`FuzzDecodeMRTTLink`, `FuzzDecodeQWDTTLink`, `FuzzDecodeMAXAppBody`).
4. **CI-гейты:** `go vet ./...`, `go test -race -coverprofile=coverage.out ./...`, `npm run check` (`svelte-check`), кросс-сборка 3 архитектур и валидация ELF-заголовков при упаковке `.ipk`.

Запуск локально:

```sh
go vet ./...
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -n 1
cd frontend && npm run check
```

## Локальная разработка и сборка

```sh
# 1. Собрать и сжать фронтенд в internal/api/web/
./scripts/build-frontend.sh

# 2. Собрать статические бинарники Go (arm64, mipsle, mips)
./scripts/build-backend.sh 0.1.0 aarch64-3.10
./scripts/build-backend.sh 0.1.0 mipsel-3.4
./scripts/build-backend.sh 0.1.0 mips-3.4

# 3. Упаковать .ipk (tar --format=ustar + ELF валидация) и opkg-индекс
./scripts/build-ipk.sh 0.1.0 aarch64-3.10
./scripts/build-ipk.sh 0.1.0 mipsel-3.4
./scripts/build-ipk.sh 0.1.0 mips-3.4
./scripts/build-opkg-index.sh dist/ipk dist/site
```

Локальный запуск без роутера:

```sh
go run ./cmd/keenloom -data-dir ./.dev-data -run-dir ./.dev-run -listen 127.0.0.1:7780 -dev-no-auth
```

## Релизы, ветки и отслеживание upstream

### 1. Тестовые сборки веток (не `main`)

При каждом `git push` в любую ветку, кроме `main` и `gh-pages`, автоматически запускается `.github/workflows/branch-build.yml`:

```sh
git checkout -b dev   # или push в существующую ветку
git push -u origin dev
```

- Workflow прогоняет `go vet ./...`, `go test -race ./...`, собирает фронтенд и 3 `.ipk` под `aarch64-3.10`, `mipsel-3.4`, `mips-3.4` с версией вида `<next_patch>-<slug>.<commits>` (например, `0.0.16-dev.3` — автоматически от последнего релизного тега и числа коммитов с него) и вшивает имя ветки в `version.Branch`.
- Создаётся или обновляется rolling pre-release с тегом `branch-<slug>` (например, `branch-dev`), куда загружаются `.ipk`, `branch-manifest.json` и `install-branch.sh` (устаревшие `.ipk` прошлого прогона удаляются).
- **Тестовые протокольные ядра ветки:** если в ветке изменены файлы в `engines-specs/` или `scripts/build-cores.sh` относительно `main`, отдельный job `build-branch-cores` (Go `1.26.x`, с кэшированием по `cores-specs.sha256`) собирает изменившиеся движки, дополняет неизменённые из `cores-latest`, подписывает Ed25519 и публикует `cores-manifest.json` + `keenloom-core-*.tar.gz` прямо в `branch-<slug>` (не затрагивая `cores-latest` для `main`). Сборки веток автоматически используют `branch-<slug>/cores-manifest.json` с fallback на `cores-latest` при HTTP 404.
- Переключиться на тестовую ветку на роутере можно в Web UI (**Настройки → Обновления**) либо одной командой по SSH:
  ```sh
  wget -qO- https://github.com/<owner>/keenloom/releases/download/branch-dev/install-branch.sh | sh
  ```

### 2. Релиз пакета keenloom (`main`)

Триггером `.github/workflows/release.yml` служит пуш тега формата `X.Y.Z` или `vX.Y.Z`:

```sh
git checkout main && git pull
git tag 0.0.15
git push origin 0.0.15
```

Workflow прогоняет тесты, собирает 3 `.ipk`, публикует GitHub Release (автоматически подтягивая описание версии из `CHANGELOG.md`) и обновляет `opkg`-фид (`Packages.gz`) на GitHub Pages. Перед тегированием перенесите изменения из `## [Unreleased]` в секцию `## [X.Y.Z] — YYYY-MM-DD` в `CHANGELOG.md`.

### 3. Мониторинг upstream и релиз ядер (`cores-*`)

- **Авто-PR от upstream:** `.github/workflows/check-upstream.yml` раз в сутки проверяет отслеживаемые пути (`watchPaths`) в `engines-specs/manifest.json`. При изменениях он создаёт или обновляет **единый PR** (`chore/upstream-cores-update`) и запускает пробную кросс-сборку ядер (`dry-run-build-cores`) под все 3 архитектуры Entware **без публикации релиза и без доступа к секрету подписи**. Артефакты `.tar.gz` можно скачать из PR и проверить на роутере до релиза.
- При обновлении MRTT и qWDTT применяйте патчи по порядку, как в `scripts/build-cores.sh`. На Linux выполните `CGO_ENABLED=0 go test -count=1 -run '^TestKeenloom' ./server` в каждом подготовленном дереве для проверки снимков базы, привязок и финального сохранения. Проверьте два запуска с разными каталогами состояния (без `server.log` и с контрольным файлом). После появления `[СТАТ]` файл должен отсутствовать в первом случае и сохранить содержимое и время изменения во втором.
- **Совместимость (`minKeenloomVersion`):** в `engines-specs/manifest.json` для движка можно указать минимальную версию keenloom. Если поле не задано, `cores.yml` автоматически подставляет в `cores-manifest.json` последний релизный тег пакета — если у пользователя установлен более старый keenloom, UI заблокирует установку ядра и предложит сначала обновить сам пакет.
- **Публикация ядер:** после ревью и мержа PR в `main` релиз запускается тегом `cores-YYYYMMDD` (`.github/workflows/cores.yml`):
  ```sh
  git checkout main && git pull
  git tag cores-20261207
  git push origin cores-20261207
  ```
  При наличии секрета `CORES_ED25519_PRIVATE_KEY` манифест `cores-manifest.json` подписывается через `go run ./cmd/sign-manifest`. Ядра собираются на Go `1.26.x` (во избежание бага `go1.26.0` с `futex_time64 ENOSYS` на старых MIPS-ядрах `< 5.1`). Описание релиза ядер формируется автоматически из таблицы версий в `engines-specs/manifest.json` и секции `## [cores-YYYYMMDD]` в `engines-specs/CHANGELOG.md`.
- **Генерация ключей Ed25519:**
  ```sh
  go run ./cmd/sign-manifest -keygen
  ```
  Публичный ключ (`PUBLIC_KEY_B64`) вписывается в `internal/config/settings.go`, приватный (`PRIVATE_KEY_B64`) — в GitHub Actions Secret `CORES_ED25519_PRIVATE_KEY`.
