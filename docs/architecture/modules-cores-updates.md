# Модули, ядра и обновления

## Модульная платформа (`internal/components/`)
- При старте демона модули регистрируются через `Register(mod)` (без запуска).
- `Bootstrap(ctx)` активирует только те модули, у которых в `/opt/etc/keenloom/components.json` выставлены `Installed && Enabled`.
- API каждого модуля монтируется под `/api/modules/<id>/...` через обёртку `requireComponentActive`: если компонент выключен или не установлен, запросы отклоняются до попадания в обработчики модуля.
- Модуль реализует `Summary()` (счётчики и бейдж для сайдбара/обзора) и `RunningProcesses()` (PID дочерних туннелей для `internal/sysmon/`).

## Установка ядра

- Ядра хранятся в `/opt/lib/keenloom/cores/<engine>/` вместе с метаданными (`InstalledMeta`).
- Для установки из манифеста менеджер проверяет подпись Ed25519 при заданном `config.DefaultCoresPublicKey`. В исходниках значение пустое. Без настроенного публичного ключа проверка подписи отключена.
- `minKeenloomVersion` задаёт минимальную версию пакета. При несовместимости интерфейс предлагает обновить keenloom.
- Перед распаковкой менеджер сверяет SHA-256 архива `.tar.gz`.
- Распаковка выполняется во временную директорию с атомарным переключением и откатом при ошибке.
- **Тестовые ветки:** сборки не из `main` сначала запрашивают `branch-<slug>/cores-manifest.json`, а при HTTP 404 (`ErrManifestNotFound`) автоматически откатываются на `cores-latest`.

## Обновление пакета

- **Стабильный канал (`source="feed"`):** читает `Packages.gz` с GitHub Pages (`opkg`-фид), сравнивает версию, скачивает `.ipk`, сверяет SHA-256 и запускает `opkg install` в detached-процессе (чтобы перезапуск сервиса `S99keenloom` не оборвал установку).
- **Тестовые ветки (`source="branch"`):** получает список rolling pre-release `branch-<slug>` через GitHub API, читает `branch-manifest.json` и ставит выбранную ветку тем же безопасным механизмом.

## Снимки перед обновлением

`autoSnapshotOnUpdate` включён по умолчанию. Снимок создаётся из `ApplyUpdate` или при вызове `keenloom -snapshot-pre-update` из `entware/CONTROL/prerm`. Для CLI действует двухминутное окно защиты от повторного сохранения.

В `/opt/etc/keenloom/snapshots/` остаются два последних снимка. Удаление выполняется после успешной записи. По умолчанию сохраняются конфигурации. При `autoSnapshotIncludeBinaries=true` и наличии хотя бы 40 МиБ свободного места добавляются программа и ядра.

## Сборка и публикация

| Workflow | Триггер | Что делает |
|---|---|---|
| `ci.yml` | Push в `main`, любой PR | `go vet`, `go test -race`, `svelte-check`, проверка сборки |
| `branch-build.yml` | Вручную или push вне `main` и `gh-pages` | Тесты и публикация пакетов в `branch-<slug>`. При изменении спецификаций собираются ядра. Подпись зависит от наличия ключа |
| `release.yml` | Тег `X.Y.Z` / `vX.Y.Z` | Тесты, сборка 3 `.ipk`, GitHub Release (текст из `CHANGELOG.md`), обновление `Packages.gz` на `gh-pages` |
| `check-upstream.yml` | Вручную или ежедневно в 06:00 UTC | Проверяет `watchPaths` из `engines-specs/manifest.json`, создаёт/обновляет единый PR `chore/upstream-cores-update` и запускает `dry-run-build-cores` |
| `cores.yml` | Тег `cores-YYYYMMDD` (и reusable `dry-run`) | Кросс-сборка ядер на Go `1.26.x`, подпись `cores-manifest.json` при наличии ключа (`CORES_ED25519_PRIVATE_KEY`), публикация `cores-latest` (текст из `engines-specs/CHANGELOG.md`) |

[Локальная сборка и выпуск релизов](../../DEVELOPMENT.md)
