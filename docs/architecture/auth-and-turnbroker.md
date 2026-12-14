# Аутентификация, хранилище аккаунтов и TURN-брокер

Подсистема отвечает за вход администратора в Web UI через роутер Keenetic, зашифрованное хранение аккаунтов VK / MAX на роутере и получение TURN-лизов (`calls.okcdn.ru`) без передачи секретов пользователям.

## Схема взаимодействия

```mermaid
flowchart LR
    UI["Web UI"] -- "POST /api/auth/login" --> AUTH["auth.KeeneticClient<br/>+ RouterLimiter + SessionStore"]
    AUTH -- "http://<br0>:<port>/auth<br/>(no proxy)" --> KEEN["Keenetic /auth<br/>x-ndw2 | x-ndw4-interactive"]

    INST["instances.Manager"] --> BRK["turnbroker.Broker<br/>(кэш 90с)"]
    BRK --> VAULT["accounts.Vault<br/>AES-256-GCM + AAD"]
    BRK --> VK["VKClient + VK QR"]
    BRK --> MAX["MAXClient<br/>WS + LZ4"]
    BRK --> VKT["VKTeamsClient<br/>(гостевой, без аккаунта)"]
    VK & MAX & VKT --> OK["calls.okcdn.ru<br/>TURN lease"]
```

## Ключевые файлы и роли

| Файл | Ответственность |
|---|---|
| `internal/auth/keenetic.go` | Клиент `/auth` роутера (поддержка `x-ndw2` и `x-ndw4-interactive`), резолв `br0` + порта веб-интерфейса, отключение `HTTP_PROXY` |
| `internal/auth/ndw4.go` | 3-фазный протокол `x-ndw4-interactive` (Argon2id + HMAC-SHA3-512) для KeeneticOS 5.2+ |
| `internal/auth/session.go`, `middleware.go` | In-memory cookie-сессии (`DefaultSessionTTL`) и middleware `RequireSession` (с флагом `-dev-no-auth` для локальной разработки) |
| `internal/auth/throttle.go` | `RouterLimiter` (`/var/run/keenloom/router-login.json`) — защита от блокировки учётной записи на самом роутере при неверных паролях |
| `internal/accounts/vault.go`, `types.go` | Хранилище аккаунтов: метаданные в `index.json`, секреты в `<id>.enc` (AES-256-GCM с AAD `keenloom-account-v1:<id>`), ключ в `vault.key` (`0600`) |
| `internal/turnbroker/broker.go`, `okcalls.go`, `types.go` | Координатор TURN-лизов с кэшем (`90s`, порог обновления за `20s`, сериализация по `accountID`), единый клиент `calls.okcdn.ru` (`anonymLogin` / `vchat.*`), авто-ротация токена и сохранение `ConversationID` |
| `internal/turnbroker/vk.go`, `vk_qr.go` | Клиент VK (`remixsid` → `web_token` → `messages.getCallToken` → `calls.okcdn.ru`), создание VK Call Hash и QR-авторизация |
| `internal/turnbroker/max_ws.go` | Клиент MAX (`wss://api.oneme.ru/websocket`, бинарный протокол + адаптивный LZ4 буфер → `calls.okcdn.ru`) |
| `internal/turnbroker/vkteams.go` | Анонимный гостевой клиент VK Teams (получение TURN без учётной записи VK/MAX) |

## Как это работает

### 1. Вход в Web UI (`internal/auth/`)
- `keenloom` не хранит собственные пароли администратора — логин и пароль проверяются напрямую через `/auth` роутера Keenetic.
- `KeeneticClient` определяет IP интерфейса `br0` и HTTP-порт веб-интерфейса (по умолчанию `80`), использует `directRouterTransport()` (`Proxy: nil`), чтобы учётные данные никогда не уходили через системный прокси.
- Поддерживаются обе схемы KeeneticOS: классическая `x-ndw2` (OS 4.x–5.1) и 3-фазная `x-ndw4-interactive` (OS 5.2+, Argon2id + HMAC-SHA3-512).
- `RouterLimiter` отслеживает неудачные попытки и возвращает `retryAfter`, не давая брутфорсу заблокировать самого администратора в NDMS.

### 2. Зашифрованное хранилище (`internal/accounts/vault.go`)
- Располагается в `modules/vk-turn/accounts/` (ключ `vault.key` — 32 случайных байта в base64 с правами `0600`).
- Метаданные аккаунтов лежат в `index.json`, а каждый секрет (`Token`, `Cookies`, `ConversationID`) шифруется отдельно в `<id>.enc` алгоритмом **AES-256-GCM** с AAD `keenloom-account-v1:<id>` (нельзя подменить файл одного аккаунта файлом другого).
- Все записи выполняются атомарно через `config.WriteFileAtomic`.

### 3. Получение TURN-лизов (`internal/turnbroker/`)
- Поддерживаются 3 способа получения TURN:
  1. **VK Teams (`AuthVKTeams`, sentinel `__vkteams__`)** — гостевой звонок без аккаунта.
  2. **VK (`transport="vk"`)** — обмен `remixsid` на `web_token` (с автообновлением при `ErrAccountExpired`), получение `callToken` и TURN-кредов на `calls.okcdn.ru`; также используется для создания `vkHash` (VK Creator).
  3. **MAX (`transport="max"`)** — бинарный WebSocket к `api.oneme.ru` с адаптивной декомпрессией LZ4 и ротацией токена обратно в `Vault`.
- `Broker.AcquireForAccount` кэширует лиз в памяти и переиспользует его, пока до `ExpiresAt` остаётся больше 20 секунд (если не передан `bypassCache=true`).

## Инварианты и грабли (Gotchas)

1. **Никакого прокси для `/auth`:** `directRouterTransport` обязан иметь `Proxy: nil`, иначе при включённом глобальном прокси логин на роутер сломается или утекут креды.
2. **AAD в `Vault`:** формат `keenloom-account-v1:<id>` — контракт расшифровки. Изменение префикса сломает чтение существующих `.enc` у пользователей.
3. **Секреты не отдаются в API и логи:** `List` возвращает только `AccountMeta`, а `diagnostics.go` санитизирует логи перед экспортом.
4. **Fuzz-тесты на внешний ввод:** декодер тела MAX (`FuzzDecodeMAXAppBody`) покрыт Go native fuzz-тестом — сохраняйте защиту от zip-bomb / чрезмерного размера LZ4-буфера.
