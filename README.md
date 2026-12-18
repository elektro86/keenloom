<p align="center">
  <img src="docs/assets/banner.jpg" alt="keenloom — Tunnels, Hub & Modular Networking for KeeneticOS" width="100%" />
</p>

# keenloom

keenloom — веб-панель для роутеров Keenetic и Netcraze. Модуль **VK TURN** позволяет запустить на роутере собственный сервер или подключить роутер к внешнему серверу в качестве клиента. К своему серверу можно подключить смартфон, другой роутер или любое устройство с совместимым клиентом. **Хаб** объединяет сети нескольких роутеров и даёт доступ к их панелям управления.

## Установка

Нужны KeeneticOS 5.x и Entware для `aarch64-3.10`, `mipsel-3.4` или `mips-3.4`. Выполните в SSH-сессии Entware следующие команды.

```sh
opkg update && opkg install ca-certificates wget-ssl
wget -qO- https://nikpsov.github.io/keenloom/install.sh | sh
```

Откройте `http://<IP-роутера>:7780` в домашней сети и войдите с учётной записью администратора роутера.

## Документация

| Задача | Руководство |
|---|---|
| Настроить сервер и выдать клиенту ссылку или QR-код | [Сервер на роутере](docs/guide/quickstart.md#сервер-на-роутере) |
| Направить трафик устройств через внешний сервер | [Клиент на роутере](docs/guide/quickstart.md#клиент-на-роутере) |
| Объединить сети или управлять удалённым роутером | [Хаб и узлы](docs/guide/hub.md) |
| Сохранить настройки, обновить или удалить пакет | [Обслуживание](docs/guide/quickstart.md#обслуживание) |
| Проверить подключение и собрать логи | [Диагностика](docs/guide/troubleshooting.md) |

Для разработчиков — [сборка, тесты и архитектура](DEVELOPMENT.md) и [правила участия](CONTRIBUTING.md).

## Поддержка проекта

[Поддержать разработку через ЮMoney](https://yoomoney.ru/to/4100119711183057)

Помочь проекту можно и через [GitHub Issues](https://github.com/nikpsov/keenloom/issues). Предложите новую функцию или [сообщите об ошибке](docs/guide/troubleshooting.md#логи-и-обращение-в-поддержку).

## Лицензия

Проект распространяется под лицензией **GNU General Public License v3.0** — см. [LICENSE](LICENSE).
