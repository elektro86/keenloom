# Инстансы, супервизор процессов и адаптеры движков (`MRTT` / `qWDTT`)

Подсистема оркестрирует запуск, перезапуск, мониторинг и настройку клиентских и серверных туннелей поверх бинарных протокольных ядер `mrtt` и `qwdtt`.

## Схема взаимодействия

```mermaid
flowchart TD
    MOD["modules/vkturn<br/>HTTP handlers"] --> MGR["instances.Manager"]
    MGR --> STORE["instances.Store<br/>modules/vk-turn/instances.json"]
    MGR --> REG["engines.Registry<br/>mrtt | qwdtt"]
    MGR --> CORES["cores.Manager<br/>поиск бинарников"]
    MGR --> BRK["turnbroker.Broker<br/>получение TURN creds"]
    MGR --> NET["ndms.OpkgTunManager<br/>+ netctrl.FDPass / Firewall"]
    MGR --> SUP["runtime.ManagedProcess<br/>Backoff + RingLog (tmpfs)"]
    MGR --> EXIT["exitreg.Registry"]
    SUP --> BIN["mrtt-client / mrtt-server<br/>qwdtt-client / qwdtt-server"]
    MGR -. "on-demand Admin API" .-> BIN
```

## Ключевые файлы и роли

| Файл | Ответственность |
|---|---|
| `internal/instances/manager.go`, `crud.go`, `users.go`, `lifecycle.go` | Оркестратор жизненного цикла (`Start`/`Stop`/`Restart` с per-instance сериализацией), CRUD инстансов и пользователей, связка `OpkgTun` + `FDPass` + `Firewall` + `ExitReg`, SSE-события |
| `internal/instances/store.go` | Атомарное хранение инстансов в `modules/vk-turn/instances.json` |
| `internal/instances/suggest.go`, `validate.go` | Автоподбор свободных портов (канонические `56000..56003` и далее), подсетей без конфликтов и валидация конфига |
| `internal/instances/presence.go` | On-demand опрос локального Admin API запущенных серверов (онлайн/оффлайн, число устройств, `downBytes`/`upBytes`, кэш 2 с) |
| `internal/runtime/supervisor.go`, `backoff.go`, `ringlog.go` | Запуск дочернего процесса, stdin/stdout/stderr пайпы, watchdog по фатальным сигнатурам, backoff-рестарт, кольцевой лог в `tmpfs` |
| `internal/engines/types.go`, `common.go` | Единый контракт `EngineAdapter`, структуры `Instance`, `ServerUser`, `RuntimeStatus`, `ServerFirewallPorts` и общие хелперы адаптеров (`SyncPasswordsDB`, `HandleCommonControlLine`, пути кредов) |
| `internal/engines/rawconf.go`, `workers.go` | Парсинг `RAWCONF` (выданные IP/DNS/MTU клиента) и подсчёт/валидация воркеров |
| `internal/engines/mrtt/{adapter,cert,link}.go` | Адаптер `MRTT 1.5`: флаги, самоподписанные TLS-сертификаты, кодек `mrtt://` |
| `internal/engines/qwdtt/{adapter,link}.go` | Адаптер `qWDTT / WDTT`: режимы `raw` / `wg` / `dual`, Direct (`-notls`), кодеки `qwdtt://` и `wdtt://` |
| `internal/exitreg/registry.go` | Реестр активных выходов (точка будущей интеграции с `sing-box`) |

## Как это работает

### 1. Контракт `EngineAdapter` (`internal/engines/types.go`)
`instances.Manager` не знает деталей CLI-флагов конкретных протоколов — всё инкапсулировано в `EngineAdapter`:
- `RequiredBinaries(role, cfg)` — какие бинарники должны быть установлены в `cores.Manager`.
- `DecodeLink(raw)` / `EncodeUserLink(inst, user, stateDir)` — импорт клиентских ссылок и генерация ссылок/QR для пользователей сервера.
- `BuildClientSpec(...)` / `BuildServerSpec(...)` — формирует `runtime.ProcessSpec` (бинарник, аргументы, env, `WorkDir`) и для сервера возвращает `ServerFirewallPorts` (внешние порты, внутренние loopback-порты, MTU, подсеть, DNS, режим доступа).
- `HandleControlLine(ctx, inst, line, stdin, fetchTurn, onRawConf)` — обрабатывает управляющие строки из stdout/stderr процесса (например, запрос свежих TURN-кредов через stdin или получение `RAWCONF` с IP/MTU туннеля).
- `FatalLogSignatures()` — подстроки лога, при появлении которых `ManagedProcess` принудительно завершает процесс для перезапуска через backoff.

### 2. Жизненный цикл клиентского инстанса
1. Проверка наличия бинарников через `cores.Manager`.
2. Выделение/проверка `OpkgTunN` (`ndms.OpkgTunManager`), открытие TUN и старт `FDPassServer` на `/var/run/keenloom/sockets/<id>.sock`.
3. Вызов `adapter.BuildClientSpec` (при `AuthLocalAccount` или `AuthVKTeams` запрашиваются TURN-креды через `turnbroker.Broker`).
4. Запуск `ManagedProcess`; при получении `RAWCONF` через `HandleControlLine` менеджер донастраивает IP/MTU на `OpkgTunN`, переводит статус в `up`, регистрирует выход в `exitreg.Registry` и отправляет SSE-событие.
5. При падении процесса цикл супервизора перезапускает его с экспоненциальным `Backoff`.

### 3. Жизненный цикл серверного инстанса
1. Выделение/настройка серверного `OpkgTunN` (с `EnableNAT=true` и опциональной `HotspotPolicy`).
2. После остановки предыдущего процесса `SyncPasswordsDB` сверяет список паролей и управляемые поля (`label`, `max_devices`, `is_deactivated`, у qWDTT также `vk_hash`). Синхронизация сохраняет поля ядра и точность чисел, не меняет эквивалентный JSON и прерывает запуск при ошибке чтения или разбора. На Linux `config.WriteFileAtomic` синхронизирует каталог после `rename`.

   `adapter.BuildServerSpec` генерирует конфиги/ключи в `modules/vk-turn/state/<id>/` (для `MRTT` — TLS-сертификаты, для `qWDTT` — ключи/пользователи) и возвращает `ServerFirewallPorts`.
3. `FirewallManager` перегенерирует и применяет `85-keenloom.sh` (открывает внешние порты, включает NAT/DNS/MSS и при `AccessMode="internet"` изолирует LAN).
4. Запуск процесса сервера. Статус онлайн-пользователей и трафик запрашиваются **только по требованию** (`presence.go`) через локальный Admin API без фонового опроса, с кэшем `2s` и таймаутом `1.5s`; пароли пользователей наружу не возвращаются (маппинг по `user.ID`).

### 4. Портовая схема `qWDTT` и режимы
В `internal/engines/qwdtt/adapter.go` закреплена каноническая 4-портовая схема (совместимая с `proxy-turn-vk-android` и iOS-клиентами):
- `DTLS = peer + 0` (по умолчанию `56000`): ping/diag сервера и WG-over-DTLS.
- `WG = peer + 1` (`56001`): внутренний loopback UDP-порт WireGuard (`127.0.0.1`) — **не открывается** в `filter INPUT`, но учитывается в `InternalUDPPorts` при проверке занятости портов.
- `Direct = peer + 2` (`56002`): UDP-порт WG без DTLS (`-notls`).
- `RAW = peer + 3` (`56003`): UDP-порт RAW-IP туннеля (`-raw-only` / `dual` / `-mode rawtun`).

Режимы сервера `qWDTT`: `raw` (по умолчанию для обратной совместимости со старыми конфигами), `wg`, `dual`. Для iOS-клиентов (`YPtun`, `vk-turn-proxy-ios`) нужен `wg` или `dual` и ссылка `wdtt://`.

## Инварианты и грабли (Gotchas)

1. **Канонический RAW-порт `peer + 3` (`56003`):** часть версий Android-клиента `proxy-turn-vk-android` игнорирует `&raw=` в ссылке и всегда стучится на `56003`. `suggest.go` автоматически старается выдавать каноническую четвёрку `56000..56003` первому серверу.
2. **Внутренние порты vs внешние:** `ServerFirewallPorts.InternalUDPPorts` (например, WG `56001`) никогда не открываются в `INPUT`, но передаются в `suggest.go` / проверку конфликтов, чтобы второй сервер не занял их.
3. **Патчи протокольных ядер:** `engines-specs/mrtt/patches/` и `engines-specs/qwdtt/patches/` адаптируют upstream-ядра под Entware (включая `-tun-fd-sock` и совместимость с Keenetic). При любом обновлении upstream-ядра проверяй совместимость CLI-флагов и форматов ссылок с `internal/engines/*/adapter.go`.
4. **Обратная совместимость конфигов:** пустой `mode` в `qwdtt` трактуется как `raw`; пустой `dnsMode` с пустым DNS или `8.8.8.8` — как `auto`; `ExposeInNDMS == nil` — как `true`. Не ломай миграцию старых `instances.json`.
5. **Логи только в `tmpfs`:** `RingLog` держит буфер в памяти/tmpfs (`/var/run/keenloom/logs/`), чтобы не изнашивать flash роутера. Серверы MRTT и qWDTT выводят `[СТАТ]` через стандартный логгер. Патчи удаляют запись JSON-снимка `server.log` из `statsLoop`. Подсчёт трафика и периодическое сохранение `passwords.json` независимы от этого снимка.

### Сохранение состояния сервера

После запуска файлом `passwords.json` владеет ядро. Под `dbMutex` оно сверяет SHA-256 сериализованных данных с последним успешным снимком и проверяет идентичность файла, размер, время изменения и права. Ошибка записи сбрасывает кеш. После `rename` ядро вызывает `fsync` каталога. При перезагрузке базы кеш сбрасывается.

Привязка, адрес и ключи нового устройства сохраняются до выдачи конфигурации. При ошибке выделения адреса или ключей ядро отменяет привязку. При ошибке записи полное изменение остаётся в памяти, клиент не получает подтверждение, а ядро повторяет запись на следующем такте. Не редактируйте файл параллельно с работой сервера.

`statsLoop` во всех режимах, включая RAW-only, обновляет счётчики каждые 10 секунд и сохраняет изменения каждый шестой такт. При штатном завершении сервер дожидается остановки цикла, даёт соединениям до двух секунд на завершение и сохраняет финальные счётчики, включая WireGuard.
