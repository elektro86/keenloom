---
name: docs-sync
description: >-
  Use before merging a feature branch into main, preparing a release, or whenever
  the user asks to audit/sync keenloom documentation against code changes.
---

# Аудит и синхронизация документации (`keenloom`)

Этот скилл проверяет, не разошлась ли документация (`AGENTS.md`, `README.md`, `DEVELOPMENT.md`, `docs/architecture/*.md`, `docs/guide/*.md`) с фактическими изменениями кода.

## Шаг 1. Определить затронутые области

Посмотри список изменённых файлов относительно `main` (или в текущем рабочем дереве):

```sh
git diff --stat main..HEAD
git status -sb
```

## Шаг 2. Сопоставить изменения с документацией по таблице из `AGENTS.md`

Для каждой затронутой области открой **только соответствующие ей документы**:

1. **`internal/ndms/`, `internal/netctrl/`, `internal/engines/dns.go`, `cmd/keenloom/`, `entware/`**
   → `docs/architecture/network-and-ndms.md`, `docs/guide/quickstart.md`, `docs/guide/troubleshooting.md`
   - Проверь: имена хуков (`55-keenloom.sh`, `85-keenloom.sh`), правила `iptables` (режим `internet`, `ctstate DNAT`, DNS DNAT), пути на роутере, лимиты `OpkgTun`.
2. **`internal/instances/`, `internal/engines/`, `internal/runtime/`, `internal/exitreg/`, `engines-specs/*/patches/`**
   → `docs/architecture/instances-and-engines.md`, `docs/guide/quickstart.md`, `docs/guide/troubleshooting.md`
   - Проверь: режимы движков, портовые смещения, форматы ссылок, контракты `EngineAdapter` и `ServerFirewallPorts`.
3. **`internal/auth/`, `internal/accounts/`, `internal/turnbroker/`**
   → `docs/architecture/auth-and-turnbroker.md`, `docs/guide/quickstart.md`
   - Проверь: схемы входа на роутер, формат шифрования `Vault`, провайдеры TURN (VK, MAX, VK Teams).
4. **`internal/components/`, `internal/cores/`, `internal/updater/`, `engines-specs/manifest.json`, `.github/workflows/`, `scripts/`**
   → `docs/architecture/modules-cores-updates.md`, `DEVELOPMENT.md`, `README.md`
   - Проверь: каналы обновлений, требования к Go/подписям, список workflow и скриптов.
5. **`internal/api/`, `internal/modules/vkturn/`, `internal/sysmon/`, `frontend/`**
   → `docs/architecture/api-and-frontend.md`, `docs/guide/quickstart.md`
   - Проверь: добавленные/удалённые REST-маршруты, вкладки/модалки в крупных `.svelte`-страницах, пользовательские сценарии.

## Шаг 3. Проверить гигиену документации

- **Без номеров строк:** не добавляй номера строк в `docs/architecture/*.md` — ссылайся на имена файлов, типов и функций.
- **Без дублей:** не копируй внутреннюю архитектуру в `README.md` или `DEVELOPMENT.md`, а пользовательские инструкции — в `docs/architecture/`.
- **Без лишнего шума:** не пересказывай тривиальные хелперы; фиксируй новые инварианты, грабли, маршруты, порты и UX-изменения.
- **Проверить `CHANGELOG.md`:** если изменения пользовательски значимы, убедись, что они отражены в `## [Unreleased]` по стандарту [release-notes](../release-notes/SKILL.md).

## Шаг 4. Обновить доки и отчитаться

Внеси точечные правки в устаревшие разделы и кратко перечисли пользователю:
- какие файлы документации проверены;
- что именно обновлено (или почему правки не потребовались).
