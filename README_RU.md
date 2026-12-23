# green-api-mcp-gateway

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/github/go-mod/go-version/green-api/green-api-mcp-gateway/main)](https://go.dev/)
[![GitHub tag (latest by date)](https://img.shields.io/github/v/tag/green-api/green-api-mcp-gateway?label=release)](https://github.com/green-api/green-api-mcp-gateway/tags)
[![Protocol: MCP](https://img.shields.io/badge/Protocol-MCP-orange.svg)](https://modelcontextprotocol.io)
[![Go Report Card](https://goreportcard.com/badge/github.com/green-api/green-api-mcp-gateway)](https://goreportcard.com/report/github.com/green-api/green-api-mcp-gateway)

## Поддержка

[![Support](https://img.shields.io/badge/support@green--api.com-D14836?style=for-the-badge&logo=gmail&logoColor=white)](mailto:support@green-api.com)
[![Support](https://img.shields.io/badge/Telegram-2CA5E0?style=for-the-badge&logo=telegram&logoColor=white)](https://t.me/greenapi_support_ru_bot)
[![Support](https://img.shields.io/badge/WhatsApp-25D366?style=for-the-badge&logo=whatsapp&logoColor=white)](https://wa.me/77780739095)

## Руководства и новости

[![Guides](https://img.shields.io/badge/YouTube-%23FF0000.svg?style=for-the-badge&logo=YouTube&logoColor=white)](https://www.youtube.com/@green-api)
[![News](https://img.shields.io/badge/Telegram-2CA5E0?style=for-the-badge&logo=telegram&logoColor=white)](https://t.me/green_api)
[![News](https://img.shields.io/badge/WhatsApp-25D366?style=for-the-badge&logo=whatsapp&logoColor=white)](https://whatsapp.com/channel/0029VaHUM5TBA1f7cG29nO1C)

---

MCP-шлюз для GREEN-API WhatsApp, Telegram, MAX и Instagram. Позволяет агентам ИИ (Claude Desktop, OpenClaw, Cursor и другие) отправлять сообщения, управлять инстансами и получать уведомления, используя [Model Context Protocol](https://modelcontextprotocol.io).

## Функциональные возможности

Отправка текстовых сообщений, файлов по URL, геолокаций, контактов и опросов. Пересылка и редактирование сообщений. Создание групп, получение данных о группах, добавление и удаление участников. Проверка номеров телефонов на наличие WhatsApp, получение списка контактов и информации о них. Получение статуса и настроек инстанса, генерация QR-кода для авторизации. Скачивание оригиналов файлов из сообщений. Голосовые звонки: совершение и приём. Получение входящих уведомлений. Создание и удаление инстансов. Поддержка работы с несколькими инстансами в рамках одного шлюза. Готовые шаблоны для распространенных сценариев (клиентская поддержка, рассылки). Метрики Prometheus и интеграция с OpenTelemetry.

## Готовые серверы

GREEN-API держит этот шлюз для каждого мессенджера (Streamable HTTP). Устанавливать ничего не нужно:

| Мессенджер | Адрес |
|---|---|
| WhatsApp | `https://mcp.green-api.com/mcp` |
| Telegram | `https://mcp-telegram.green-api.com/mcp` |
| MAX | `https://mcp-max.green-api.com/mcp` |
| Instagram | `https://mcp-instagram.green-api.com/mcp` |

1. Добавьте адрес в ИИ-клиент как удалённый MCP-сервер или пользовательский коннектор. Поле OAuth Client ID оставьте пустым.
2. Войдите в свой аккаунт GREEN-API.
3. Попросите ассистента подключить инстанс. Он даст ссылку, по которой один раз нужно ввести ID инстанса и API-токен.

См. также [инструкцию по подключению](https://green-api.com/docs/integration/mcp/integration-setup/). Скиллы для ИИ-агентов: [WhatsApp](skills/green-api-whatsapp/SKILL.md), [Telegram](skills/green-api-telegram/SKILL.md), [MAX](skills/green-api-max/SKILL.md).

## Telegram, MAX и Instagram

Тот же бинарный файл работает с API GREEN-API для [Telegram](https://green-api.com/telegram/docs/api/), [MAX](https://green-api.com/v3/docs/api/) и [Instagram](https://green-api.com/instagram/docs/api/) (бета). Параметр `messenger` (`GREEN_API_MESSENGER`) выбирает набор инструментов для запущенного сервера:

| `messenger` | Инструменты |
|---|---|
| `whatsapp` (по умолчанию) | инструменты WhatsApp, перечислены ниже |
| `telegram` | 61 инструмент с префиксом `telegram_` |
| `max` | 64 инструмента с префиксом `max_` |
| `instagram` | 63 инструмента с префиксом `instagram_` |

```bash
export GREEN_API_MESSENGER=telegram
export GREEN_API_INSTANCE_ID=4100000001
export GREEN_API_TOKEN=your_token
export GREEN_API_URL=https://4100.api.green-api.com   # apiUrl со страницы инстанса
./green-api-mcp-gateway
```

- **Telegram и MAX:** привязка аккаунта, сообщения, файлы, опросы, реакции, история чатов, уведомления, группы, контакты, настройки и партнёрские методы.
- **Instagram:** чаты Direct, посты, карусели и Reels, комментарии и лайки. Вход в аккаунт по логину и паролю или через браузерное расширение GREEN-API, QR-кода нет.

## Архитектура

Чистая Архитектура (Порты и Адаптеры):

```
cmd/server/main.go           — точка входа, связывание зависимостей (DI)
internal/
  domain/                    — бизнес-сущности, ошибки, константы (ноль зависимостей)
  application/               — порты (интерфейсы)
  infrastructure/
    auth.go                  — CredentialManager (хранилище учетных данных в оперативной памяти)
    config/config.go         — конфигурация YAML + env
    greenapi/client.go       — WhatsApp-клиент через Go SDK
    mcp/
      server.go              — MCP-сервер (stdio/sse)
      tools.go               — регистрация инструментов (tools) MCP
      resources.go           — ресурсы MCP
      prompts.go             — промпты MCP
    webhook/
      bridge.go              — мост для длинных опросов (polling), по умолчанию выключен
      receiver.go            — HTTP-приемник (receiver)
    keycloak/                — вход через Keycloak и страница инстансов
    instancestore/           — подключённые инстансы в Redis
    callvoice/               — звук для голосовых звонков
  messenger/                 — наборы инструментов Telegram, MAX и Instagram
```

## Сборка

```bash
go build -o green-api-mcp-gateway ./cmd/server
```

Требуется Go 1.26+.

## Транспорты и эндпоинты

Сервер поддерживает четыре транспорта, выбираемых через параметр `server.transport` (или переменную окружения `GREEN_API_TRANSPORT`):

| Транспорт | Эндпоинты (относительно `host:port`)            | Сценарий использования                                                   |
|-----------|--------------------------------------------------|--------------------------------------------------------------------------|
| `stdio`   | stdin/stdout                                     | Локальные CLI (Claude Desktop, Cursor), запускающие бинарный файл.       |
| `sse`     | `GET /` (stream) + `POST /message`               | Устаревшие MCP-клиенты (только SSE).                                     |
| `http`    | `POST/GET /mcp`                                  | Streamable HTTP (MCP 2025-03-26+) — предпочтительно для новых клиентов.  |
| `hybrid`  | `/sse` + `/message` **и** `/mcp` на одном порту  | Public server: serves both legacy SSE and Streamable HTTP.               |

Все транспорты на базе HTTP также предоставляют:

- `GET /health`, `GET /healthz` — проверки работоспособности (без авторизации)
- `GET /favicon.ico`, `GET /favicon.png` — иконка GREEN-API

Когда включен режим `auth.mode: proxy`, также добавляются эндпоинты OAuth 2.0 PKCE:

- `GET /.well-known/oauth-authorization-server` — метаданные RFC 8414
- `GET /.well-known/oauth-protected-resource` — метаданные RFC 9728
- `GET /authorize` — форма авторизации для браузера
- `POST /token` — обмен токенов

В режиме `auth.mode: keycloak` шлюз проверяет токены Keycloak вместо собственного OAuth-сервера (см. «Режим Keycloak»):

- `GET /.well-known/oauth-protected-resource` (и `/.well-known/oauth-protected-resource/mcp`) — метаданные RFC 9728 с адресом Keycloak
- `/instances` — страница инстансов, открывается по ссылке из `whatsapp_connect`

## Конфигурация

### Через YAML

```yaml
server:
  transport: stdio   # stdio | sse | http | hybrid
  port: 8090

auth:
  mode: config       # config | proxy | keycloak
  cache_ttl: 300     # секунды (только для режима proxy)

green_api:
  instances:
    - id: 1101000001
      api_token: "YOUR_TOKEN"
      api_url: "https://api.green-api.com"

webhook:
  mode: disabled     # disabled | polling | receiver

rate_limit:
  requests_per_second: 10
  burst: 20

logging:
  level: info
  format: text
```

### Через переменные окружения

Переменные окружения имеют приоритет над конфигурацией из YAML:

Переменные ниже охватывают оба режима развертывания. Переменные учетных данных (`GREEN_API_INSTANCE_ID`, `GREEN_API_TOKEN`, `GREEN_API_URL`) применяются только при локальном запуске через `stdio` с режимом `auth.mode: config`. Для HTTP-транспортов (`sse` на `/sse` + `/message`, `http` на `/mcp` или `hybrid`) используйте режим `auth.mode: proxy` — в этом случае учетные данные передаются в HTTP-заголовках или через встроенный процесс OAuth, а переменные окружения для учетных данных игнорируются.

- `GREEN_API_INSTANCE_ID` — ID инстанса
- `GREEN_API_TOKEN` — API-токен
- `GREEN_API_URL` — базовый URL API (по умолчанию `https://api.green-api.com`)
- `GREEN_API_TRANSPORT` — транспорт: `stdio`, `sse`, `http` или `hybrid`
- `GREEN_API_PORT` — HTTP-порт (по умолчанию `8090`)
- `GREEN_API_BASE_URL` — публичный базовый URL (используется для эмиттера/редиректов OAuth, например, `https://mcp.example.com`)
- `GREEN_API_AUTH_MODE` — `config`, `proxy` или `keycloak`
- `GREEN_API_AUTH_CACHE_TTL` — время жизни (TTL) кэша учетных данных для proxy-авторизации (в секундах)
- `GREEN_API_WEBHOOK_MODE` — `disabled` (по умолчанию), `polling` или `receiver`. Режим `polling` удаляет каждое уведомление из очереди инстанса после записи в лог, поэтому `whatsapp_receive_notification` и другие программы, читающие очередь, их не получат
- `GREEN_API_MESSENGER` — `whatsapp` (по умолчанию), `telegram`, `max` или `instagram`
- `GREEN_API_PARTNER_URL` — адрес партнёрского API для инструментов Telegram, MAX и Instagram (по умолчанию `https://api.green-api.com`)
- `LOG_LEVEL` — уровень логирования
- `LOG_FORMAT` — `text` или `json`

### Режим Keycloak

`auth.mode: keycloak` включает вход через ваш сервер Keycloak. Работает только Streamable HTTP на `/mcp`. Данные инстанса пользователь вводит на странице в браузере, а не в ИИ-клиенте, и они доступны всем его ИИ-клиентам:

- `whatsapp_connect` возвращает ссылку на страницу инстансов;
- `whatsapp_list_instances` показывает подключённые инстансы;
- `whatsapp_disconnect` отключает инстанс.

API-токены хранятся в Redis в зашифрованном виде. Redis должен быть постоянным (AOF и RDB, `maxmemory-policy noeviction`), а ключи шифрования нужно хранить отдельно: без них сохранённые токены не прочитать. `green_api.instances` в этом режиме не используется. Все настройки перечислены в `config/config.example.yaml`, переменные окружения и адреса для клиента Keycloak описаны в [английской версии](README.md#keycloak-mode).

## Запуск

```bash
# С переменными окружения
export GREEN_API_INSTANCE_ID=1101000001
export GREEN_API_TOKEN=your_token
./green-api-mcp-gateway

# С файлом конфигурации
./green-api-mcp-gateway --config config.yaml
```

## Интеграция

### Claude Desktop (локальный stdio)

Добавьте в `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "whatsapp": {
      "command": "/path/to/green-api-mcp-gateway",
      "args": ["--config", "/path/to/config.yaml"]
    }
  }
}
```

### OpenClaw

```yaml
mcp:
  servers:
    - name: whatsapp
      command: /path/to/green-api-mcp-gateway
      args: ["--config", "/path/to/config.yaml"]
```

### Docker

```bash
docker build -t green-api-mcp-gateway .

docker run --rm -i \
  -e GREEN_API_INSTANCE_ID=1101000001 \
  -e GREEN_API_TOKEN=your_token \
  green-api-mcp-gateway
```


## Инструменты MCP

### Сообщения

[*Ссылка на документацию*](https://green-api.com/docs/integration/mcp/tools/#_3)

- `whatsapp_send_message` — текстовое сообщение
- `whatsapp_send_file` — файл по URL
- `whatsapp_send_location` — геолокация
- `whatsapp_send_contact` — контакт (vCard)
- `whatsapp_send_poll` — опрос
- `whatsapp_forward_messages` — пересылка сообщений
- `whatsapp_edit_message` — редактирование сообщения
- `whatsapp_delete_message` — удаление сообщения
- `whatsapp_download_file` — оригинал файла из сообщения: свежая ссылка, а для изображений до 2 МБ ещё и само изображение

### Инстанс

[*Ссылка на документацию*](https://green-api.com/docs/integration/mcp/tools/#_2)

- `whatsapp_get_state` — статус авторизации
- `whatsapp_get_settings` — текущие настройки
- `whatsapp_set_settings` — обновление настроек
- `whatsapp_get_qr` — QR-код для авторизации
- `whatsapp_connect` — подключение инстанса
- `whatsapp_disconnect` — отключение инстанса

### Контакты

[*Ссылка на документацию*](https://green-api.com/docs/integration/mcp/tools/#_7)

- `whatsapp_get_contacts` — список контактов
- `whatsapp_get_contact_info` — информация о контакте
- `whatsapp_check_whatsapp` — проверка номера телефона на наличие WhatsApp

### Группы

[*Ссылка на документацию*](https://green-api.com/docs/integration/mcp/tools/#_9)

- `whatsapp_create_group` — создание группы
- `whatsapp_get_group_data` — данные группы
- `whatsapp_add_group_participant` — добавление участника в группу
- `whatsapp_remove_group_participant` — удаление участника из группы
- `whatsapp_leave_group` — выход из группы

### Звонки

- `whatsapp_make_call` — голосовой звонок; если передать `audio_url` (Ogg/Opus в режиме Opus low-delay), сервер проиграет запись после ответа и завершит звонок
- `whatsapp_accept_call` — принять входящий звонок
- `whatsapp_reject_call` — отклонить входящий звонок
- `whatsapp_end_call` — завершить текущий звонок
- `whatsapp_get_call_state` — состояние текущего звонка и причина завершения последнего
- `whatsapp_last_incoming_calls` — журнал входящих звонков
- `whatsapp_last_outgoing_calls` — журнал исходящих звонков
- `whatsapp_get_call_recording` — запись завершённого звонка

### Уведомления

[*Ссылка на документацию*](https://green-api.com/docs/integration/mcp/tools/#_6)

- `whatsapp_receive_notification` — получение входящего уведомления (long-poll)
- `whatsapp_delete_notification` — удаление обработанного уведомления из очереди

### Партнёрские методы

[*Ссылка на документацию*](https://green-api.com/docs/integration/mcp/tools/#api)

- `whatsapp_create_instance` — создание инстанса
- `whatsapp_delete_instance` — удаление инстанса
- `whatsapp_get_instances` — список инстансов


## Ресурсы MCP

- `whatsapp://instance/{id}/state` — статус инстанса
- `whatsapp://instance/{id}/settings` — настройки инстанса


## Промпты MCP

- `whatsapp_customer_support` — шаблон для клиентской поддержки
- `whatsapp_broadcast` — шаблон для массовых рассылок


## Зависимости (Dependencies)

- [mcp-go](https://github.com/mark3labs/mcp-go) — MCP SDK
- [whatsapp-api-client-golang](https://github.com/green-api/whatsapp-api-client-golang) — GREEN-API Go SDK


## Разработка (Development)

```bash
go test ./...
gofmt -w .
GOOS=linux GOARCH=amd64 go build -o green-api-mcp-gateway-linux ./cmd/server

```


## Лицензия (License)

MIT — см. [LICENSE](LICENSE).