# Сеть Keenetic, NDMS (RCI), `OpkgTun` и фаервол

Подсистема отвечает за всё взаимодействие `keenloom` с прошивкой KeeneticOS 5.x и ядром Linux на роутере: управление интерфейсами `OpkgTun`, передачу TUN-дескрипторов движкам, перехват событий NDMS, генерацию правил `iptables` (доступ, NAT, DNS, MSS) и автоопределение DNS.

## Схема взаимодействия

```mermaid
flowchart LR
    INST["instances.Manager"] --> OPKG["ndms.OpkgTunManager"]
    INST --> TUN["netctrl.OpenTUN + FDPassServer"]
    INST --> FW["netctrl.FirewallManager"]
    OPKG --> RCI["ndms.Client<br/>HTTP -> SCGI -> X-NDMA-TKN"]
    RCI --> NDMS["Keenetic NDMS"]
    NDMS -. "if*changed.d/55-keenloom.sh" .-> SPOOL["/var/run/keenloom/hooks/events.spool"]
    SPOOL --> INST
    TUN -- "SCM_RIGHTS (-tun-fd-sock)" --> CORE["mrtt / qwdtt"]
    FW --> NF["/opt/etc/ndm/netfilter.d/85-keenloom.sh"]
```

## Ключевые файлы и роли

| Файл | Ответственность |
|---|---|
| `internal/ndms/client.go` | 3-уровневый RCI-клиент, семафор конкурентности (`defaultCap=16`), рекурсивный парсер ошибок внутри HTTP 200, определение версии/модели роутера |
| `internal/ndms/scgi.go`, `token.go`, `version.go` | Транспорт SCGI (KeeneticOS 5.01.C.9), выпуск/кэш `X-NDMA-TKN` (`5.02+`, `/opt/etc/keenloom/rci.token`), парсинг версий `ndmc` / `components.xml` |
| `internal/ndms/opkgtun.go`, `router_query.go`, `keendns.go`, `dns_detect.go` | Выделение, создание, настройка и удаление интерфейсов `OpkgTunN`, чтение политик/WAN/подсетей/HTTP-порта, обнаружение KeenDNS и локальных DNS |
| `internal/ndms/routes.go`, `wireguard.go` | Синхронизация статических маршрутов (`SyncRoutes`), проверка пересечений CIDR и управление нативными интерфейсами `WireguardN` (+ `asc`) через RCI для компонента «Хаб» |
| `internal/ndms/hooks.go` | Установка zero-fork хука `55-keenloom.sh` и чтение спула с ротацией через `rename` |
| `internal/netctrl/tun_linux.go` | Открытие `/dev/net/tun` (`TUNSETIFF`, `IFF_TUN | IFF_NO_PI`) и проверка занятости через `/proc/*/fdinfo/*` (`IsTUNHeld`) |
| `internal/netctrl/fdpass_linux.go` | `FDPassServer`: передача открытого TUN FD дочернему движку через Unix-сокет (`SCM_RIGHTS`) |
| `internal/netctrl/firewall.go`, `firewall_manager.go` | Композиция и идемпотентное применение `/opt/etc/ndm/netfilter.d/85-keenloom.sh` |
| `internal/netctrl/ports.go` | Сканирование занятых UDP/TCP портов роутера |
| `internal/engines/dns.go` | Нормализация режимов DNS сервера (`auto` / `custom` / `passthrough`) |

## Как это работает

### 1. RCI-клиент (`internal/ndms/client.go`)
- При старте `DetectRouter` определяет версию KeeneticOS по 3 каналам: `/bin/ndmc -c "show version"` → RCI `/show/version` → `/etc/components.xml`.
- Транспорт выбирается автоматически с fallback:
  1. Прямой HTTP `http://127.0.0.1:79/rci` (на `>= 5.02` заранее подгружается/выпускается заголовок `X-NDMA-TKN`).
  2. SCGI-сокет на прошивках `5.01.C.9`, где локальный HTTP RCI закрыт.
- **Важно:** NDMS часто возвращает ошибки внутри `HTTP 200 OK` (вложенный JSON со статусом `error`), поэтому `ndms.Client` рекурсивно проверяет тело каждого ответа.

### 2. Выделение и настройка `OpkgTun` (`internal/ndms/opkgtun.go`)
- Список интерфейсов всегда запрашивается целиком через `/show/interface/` (point-read отдельных интерфейсов не используется).
- Потолок индексов зависит от архитектуры: `MaxOpkgTunIndex` = `16` для `mips`/`mipsle`, `49` для `arm64`.
- Аллокация (`AllocateFree`) **начинает с индекса `PreferredOpkgTunStart = 5`** (`OpkgTun5..max`), и только при исчерпании откатывается к `0..4`, чтобы не конфликтовать со сторонними скриптами с зашитыми именами (например, `awg-manager`). Дополнительно проверяется `netctrl.IsTUNHeld` по `/proc/*/fdinfo/*`.
- Для клиентских туннелей (`RoleClient`) при `ExposeInNDMS = true` интерфейс создаётся как `public` + `ip global auto`, чтобы он появлялся в «Приоритетах подключений» Keenetic; `Policies` привязывают его к выбранным политикам.
- Для серверных туннелей (`RoleServer`) включается `EnableNAT` (`ip nat <Name>`) и опционально `HotspotPolicy` (`ip hotspot policy <Name> <Policy>`), позволяющая направлять трафик клиентов сервера через выбранную политику роутера (например, `sing-box`).

### 3. Передача TUN FD через `SCM_RIGHTS` (`internal/netctrl/fdpass_linux.go`)
- Демон `keenloom` сам открывает `opkgtunN` через `OpenTUN` и запускает `FDPassServer` на Unix-сокете в `/var/run/keenloom/sockets/`.
- Дочернему движку (`mrtt` / `qwdtt`) передаётся флаг `-tun-fd-sock`. Движок слушает Unix-сокет, `FDPassServer` подключается с ретраем каждые 100 мс и передаёт файловый дескриптор через `syscall.UnixRights`.
- Это гарантирует, что `OpkgTun` привязан корректно и не падает с `EBADFD` на старых MIPS-ядрах.

### 4. События NDMS (`55-keenloom.sh`)
- `InstallHooks` раскладывает одинаковый zero-fork скрипт `55-keenloom.sh` в 4 каталога: `iflayerchanged.d`, `ifcreated.d`, `ifdestroyed.d`, `ifipchanged.d` под `/opt/etc/ndm/`.
- Скрипт **не запускает ни одного внешнего бинарника** (только shell-встроенные `read` из `/proc/uptime` и `echo >> spool`).
- `SpoolReader` читает новые строки по смещению, разбирает вручную (без `url.ParseQuery`, чтобы не падать на `%` в IPv6 zone ID) и при превышении 256 КБ ротирует спул через `rename` (без `ftruncate`).

### 5. Фаервол, NAT и DNS (`85-keenloom.sh`)
- `FirewallManager` собирает правила всех активных серверных инстансов и атомарно записывает `/opt/etc/ndm/netfilter.d/85-keenloom.sh` (одновременно удаляя устаревший `65-keenloom.sh`), после чего запускает скрипт с 3 ретраями на xtables lock (внутри используется `flock`).
- Все правила помечаются `--comment KEENLOOM_<ID>` (при необходимости подгружается `xt_comment.ko`).
- **Порядок вставки LIFO (`ensure_top_rule`):** NDMS при пересборке фаервола может опустить существующие правила ниже терминального `REJECT/DROP`, поэтому каждое правило сначала удаляется циклом `-D`, затем вставляется в позицию `1` (`-I <chain> 1`).
- **Таблицы:**
  - `filter INPUT`: разрешены внешние UDP/TCP-порты сервера и DNS (`:53` + кастомный порт DNS). В режиме `AccessMode="internet"` вставляется `REJECT` всего входящего с `opkgtunN`, а **выше него** — `ACCEPT` для `-m conntrack --ctstate DNAT` (и `:53` / порт DNS), чтобы не ломать штатный `nat PREROUTING` роутера (`FIRC_DNSOR :53 -> :3553`, `FIRC_REDIR`).
  - `filter FORWARD`: разрешён форвардинг `opkgtunN`; в режиме `internet` выше него стоят `REJECT` к `192.168.0.0/16` и `172.16.0.0/12` (но выше них — разрешение DNS).
  - `nat PREROUTING`: при `DNSIntercept=true` весь `:53` (UDP/TCP) с `opkgtunN` перенаправляется (`DNAT`) на `DNSTarget` (`Bridge0:53` в режиме `auto`, либо указанный `IP:port` в `custom`; для `127.0.0.1` включается `route_localnet=1`).
  - `nat POSTROUTING`: `MASQUERADE` подсети сервера.
  - `mangle FORWARD`: `TCPMSS --clamp-mss-to-pmtu` в обе стороны.
- **Правила модуля «Хаб» (`KEENLOOM_HUB_<ID>`):**
  - Нативные интерфейсы `WireguardN` (`internal/ndms/wireguard.go`) настраиваются через NDMS CLI `parse` (`wireguard asc` из 9 параметров AWG 1.0, `wireguard peer <key> !<name>`, удаление через `no wireguard peer <key>`).
  - При совпадении локальных подсетей (`192.168.1.0/24`) в `nat` включается симметричный ядерный `1:1 NETMAP` (`xt_NETMAP.ko`): на Хабе `PREROUTING 10.100.1.0/24 -> LAN` (+ `MASQUERADE` к виртуальным подсетям узлов), на Узле `PREROUTING + POSTROUTING 10.100.N.0/24 <-> LAN`.

## Пути на роутере

- Конфиги (flash, только через `config.WriteFileAtomic`): `/opt/etc/keenloom/` (`settings.json`, `components.json`, `rci.token`, `modules/<id>/`).
- Рантайм (`tmpfs`): `/var/run/keenloom/` (`logs/`, `sockets/`, `pids/`, `hooks/`, `netfilter.lock`, `router-login.json`).
- Хуки NDMS: `/opt/etc/ndm/{iflayerchanged,ifcreated,ifdestroyed,ifipchanged}.d/55-keenloom.sh` и `/opt/etc/ndm/netfilter.d/85-keenloom.sh`.

## Инварианты и грабли (Gotchas)

1. **Режим `internet` и `ctstate DNAT`:** в `filter INPUT` правило `-m conntrack --ctstate DNAT -j ACCEPT` **обязательно** должно стоять выше `REJECT` для `opkgtunN` (и очищаться через `drop_rule` при переключении в `full`), иначе ломается `opkg dns-override` / `FIRC_DNSOR` (см. fix #15).
2. **Порядок `ensure_top_rule` — LIFO:** правило, вызванное *последним*, окажется в цепочке *первым*. При добавлении новых правил в `RenderNetfilterHook` проверяй итоговый порядок сверху вниз.
3. **DNS Hijack в `auto`:** мобильные операторы (Tele2/МТС/Билайн) выдают клиентам свои DNS, которые отвечают `REFUSED` с домашнего WAN. Поэтому `auto` перенаправляет `:53` на `Bridge0` (fallback — шлюз `OpkgTun`).
4. **Очистка при удалении (`-cleanup` / `prerm`):** любые новые хуки, правила или `OpkgTun`-артефакты должны убираться в `cmd/keenloom/main.go` (`-cleanup`) и `entware/CONTROL/prerm`.
6. **Владение интерфейсами (`internal/ndms/desc.go`):** описание интерфейса — маркер владения. Префиксы: `kl-tc // ` (клиент VK TURN), `kl-ts // ` (сервер VK TURN), `kl-hub // ` (Хаб), `kl-node // ` (Узел); устаревшие `kl // ` и `kl-hub // ` (у Узла) распознаются всегда (`IsOwnedDescription`). `EnsureCreated`/`EnsureUp`/`EnsureWireGuardUp` возвращают `ErrForeignInterface`, если имя занято интерфейсом без нашего префикса (инстансы и Хаб/Узел в этом случае переезжают на свободный слот и сохраняют новое имя в конфиге); `SetDown`, `SafeDelete`, `SafeDeleteWireGuard` и `-cleanup` не трогают чужие и отсутствующие интерфейсы. Вручную переименованный пользователем интерфейс считается чужим и при удалении пакета остаётся на роутере.
5. **Zero-fork и POSIX `/bin/sh`:** скрипты в `/opt/etc/ndm/` выполняются BusyBox `ash` на слабых роутерах — никаких bash-расширений, только LF-переносы.
