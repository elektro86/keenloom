# Модули, протокольные ядра, обновления и CI/CD

Подсистема управляет подключаемыми компонентами `keenloom`, безопасной установкой бинарных протокольных ядер, самообновлением пакета (стабильный `opkg`-фид и тестовые ветки) и автоматизацией сборок в GitHub Actions.

## Схема взаимодействия

```mermaid
flowchart TD
    MAIN["cmd/keenloom/main.go"] --> COMP["components.Manager<br/>components.json"]
    COMP --> VKMOD["modules/vkturn.Module"]
    COMP --> CORES["cores.Manager<br/>/opt/lib/keenloom/cores"]
    MAIN --> UPD["updater.Updater<br/>feed (Packages.gz) | branch-manifest.json"]
    CORES -- "Ed25519 + SHA-256" --> GH_CORES["GitHub Releases<br/>cores-latest / branch-<slug>"]
    UPD -- "SHA-256 + detached opkg" --> GH_PKG["GitHub Pages (opkg) /<br/>GitHub Releases (branch-<slug>)"]
```

## Ключевые файлы и роли

| Файл | Ответственность |
|---|---|
| `internal/components/{manager,store,types}.go` | Реестр модулей (`Module`), жизненный цикл (`Init`/`Start`/`Stop`/`PurgeData`), хранение состояния в `components.json`, проксирование `MountAPIs` с `requireComponentActive` |
| `internal/modules/vkturn/module.go` | Изолированный модуль `vk-turn`: собирает `Vault`, `Broker`, `EngineRegistry`, `instances.Manager`, монтирует API и отдаёт `RunningProcesses()` для `sysmon` |
| `internal/modules/hub/` | Подключаемый модуль `hub` (Site-to-Site и удалённое администрирование): разбит на `manager.go`, `hub_ops.go`, `nodes.go`, `spoke_ops.go`, `runtime.go`, `checkin.go`, `status.go`, `ndms_cache.go`, `netutil.go`, `control.go`, `proxy.go`, `store.go`; роли Хаб/Узел, ссылки `klhub://`, HTTPS Control API (`/hub/checkin` с SPKI pin, метки `LastCheckin` в RAM без износа flash), нативный `WireGuard` KeeneticOS, Reverse Proxy и 1:1 Prefix NAT |
| `internal/cores/{manager,manifest}.go` | Загрузка `cores-manifest.json`, проверка подписи **Ed25519** и **SHA-256**, проверка `minKeenloomVersion`, атомарная распаковка `.tar.gz` с откатом |
| `internal/updater/updater.go` | Проверка обновлений через `Packages.gz` (канал `main`) или `branch-manifest.json` (тестовые ветки), загрузка `.ipk`, проверка SHA-256, detached-установка через `opkg` |
| `internal/backup/` | Выборочное резервное копирование (`core`, `vkturn.instances`, `vkturn.accounts`, `hub`, `cores`, `binary`) в `.tar.gz` с `manifest.json` и SHA-256, проверка совместимости архитектуры CPU для бинарных секций, потоковое двухфазное восстановление (`inspect` → `restore` с откатом при сбое) и авто-снапшоты перед обновлением в `/opt/etc/keenloom/snapshots/` (retention = 2, Write-Before-Prune, fallback без бинарников при < 40 МБ свободно) |
| `cmd/sign-manifest/main.go` | Утилита генерации ключей (`-keygen`) и подписи `cores-manifest.json` ключом Ed25519 |
| `engines-specs/manifest.json` | Источник правды по версиям, upstream-ревизиям, `watchPaths` и `minKeenloomVersion` протокольных ядер |
| `scripts/build-{frontend,backend,cores,ipk,opkg-index,branch-manifest}.sh` | Сборочные скрипты кросс-компиляции (`aarch64-3.10`, `mipsel-3.4`, `mips-3.4`) и упаковки `.ipk` |

## Как это работает

### 1. Модульная платформа (`internal/components/`)
- При старте демона модули регистрируются через `Register(mod)` (без запуска).
- `Bootstrap(ctx)` активирует только те модули, у которых в `/opt/etc/keenloom/components.json` выставлены `Installed && Enabled`.
- API каждого модуля монтируется под `/api/modules/<id>/...` через обёртку `requireComponentActive`: если компонент выключен или не установлен, запросы отклоняются до попадания в хендлеры модуля.
- Модуль реализует `Summary()` (счётчики и бейдж для сайдбара/обзора) и `RunningProcesses()` (PID дочерних туннелей для `internal/sysmon/`).

### 2. Менеджер ядер (`internal/cores/`)
- Ядра хранятся в `/opt/lib/keenloom/cores/<engine>/` вместе с метаданными (`InstalledMeta`).
- Перед установкой ядра проверяются:
  1. Подпись манифеста **Ed25519** (опционально включается через `config.DefaultCoresPublicKey` или `-ldflags` после публикации подписанного `cores-*`).
  2. Совместимость `minKeenloomVersion` с текущей версией пакета — если пакет старее, UI блокирует установку ядра (`RequiresKeenloomUpdate=true`).
  3. Контрольная сумма **SHA-256** архива `.tar.gz`.
- Распаковка выполняется во временную директорию с атомарным переключением и откатом при ошибке.
- **Тестовые ветки:** сборки не из `main` сначала запрашивают `branch-<slug>/cores-manifest.json`, а при HTTP 404 (`ErrManifestNotFound`) автоматически откатываются на `cores-latest`.

### 3. Самообновление (`internal/updater/`)
- **Стабильный канал (`source="feed"`):** читает `Packages.gz` с GitHub Pages (`opkg`-фид), сравнивает версию, скачивает `.ipk`, сверяет SHA-256 и запускает `opkg install` в detached-процессе (чтобы перезапуск сервиса `S99keenloom` не оборвал установку).
- **Тестовые ветки (`source="branch"`):** получает список rolling pre-release `branch-<slug>` через GitHub API, читает `branch-manifest.json` и ставит выбранную ветку тем же безопасным механизмом.
- **Автоматические снапшоты перед обновлением:** если в `settings.json` включено `autoSnapshotOnUpdate` (по умолчанию `true`), перед установкой обновления из Web UI (`ApplyUpdate`) и при обновлении через SSH (`entware/CONTROL/prerm` → `keenloom -snapshot-pre-update` с 2-минутной дедупликацией) автоматически создаётся снимок в `/opt/etc/keenloom/snapshots/`. Если также включено `autoSnapshotIncludeBinaries` (по умолчанию `false`) и свободно ≥ 40 МБ, в снимок включаются и конфиги, и протокольные ядра компонентов (`cores`), и текущий бинарник `keenloom` (`binary`); иначе сохраняются только конфиги. Хранятся ровно 2 последних снимка (удаление старого выполняется только после успешной атомарной записи нового).

### 4. Карта CI/CD workflow (`.github/workflows/`)

| Workflow | Триггер | Что делает |
|---|---|---|
| `ci.yml` | Push / PR в `main` | `go vet`, `go test -race`, `svelte-check`, проверка сборки |
| `branch-build.yml` | Push в любую ветку, кроме `main` и `gh-pages` | Тесты, сборка 3 `.ipk` (`<next_patch>-<slug>.<commits>`), публикация в rolling pre-release `branch-<slug>`; при изменениях в `engines-specs/` или `build-cores.sh` — пересборка и подпись тестовых ядер |
| `release.yml` | Тег `X.Y.Z` / `vX.Y.Z` | Тесты, сборка 3 `.ipk`, GitHub Release (текст из `CHANGELOG.md`), обновление `Packages.gz` на `gh-pages` |
| `check-upstream.yml` | Расписание (раз в сутки) | Проверяет `watchPaths` из `engines-specs/manifest.json`, создаёт/обновляет единый PR `chore/upstream-cores-update` и гоняет `dry-run-build-cores` |
| `cores.yml` | Тег `cores-YYYYMMDD` (и reusable `dry-run`) | Кросс-сборка ядер на Go `1.26.x`, подпись `cores-manifest.json` (`CORES_ED25519_PRIVATE_KEY`), публикация `cores-latest` (текст из `engines-specs/CHANGELOG.md`) |

## Инварианты и грабли (Gotchas)

1. **Go `1.26.x` для сборки ядер:** версия зафиксирована специально, чтобы избежать бага `go1.26.0` с `futex_time64 ENOSYS` на старых MIPS-ядрах `< 5.1`.
2. **`CGO_ENABLED=0` везде:** и сам `keenloom`, и ядра обязаны собираться статически под `aarch64-3.10`, `mipsel-3.4`, `mips-3.4`; при упаковке `.ipk` `scripts/build-ipk.sh` валидирует ELF-заголовки.
3. **`version` в `engines-specs/manifest.json`:** бот `check-upstream.yml` обновляет только `revision`, но не `version` и не `minKeenloomVersion`. Без поднятия `version` Web UI не увидит обновление ядра. Это правило действует и при изменении только локальных патчей без смены upstream-ревизии. После применения патчей `build-cores.sh` запускает тесты `TestKeenloom` на хосте сборки. Ошибка останавливает сборку до упаковки ядер.
4. **Адаптивная память при старте (`cmd/keenloom/sysenv_linux.go`):** на роутерах с малым ОЗУ демон сам настраивает `GOMEMLIMIT` / `GOGC` по `/proc/meminfo`.
