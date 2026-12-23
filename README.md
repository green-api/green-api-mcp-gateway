# green-api-mcp-gateway

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/github/go-mod/go-version/green-api/green-api-mcp-gateway/main)](https://go.dev/)
[![release](https://img.shields.io/github/v/release/green-api/green-api-mcp-gateway)](https://github.com/green-api/green-api-mcp-gateway/releases)
[![Protocol: MCP](https://img.shields.io/badge/Protocol-MCP-orange.svg)](https://modelcontextprotocol.io)
[![Go Report Card](https://goreportcard.com/badge/github.com/green-api/green-api-mcp-gateway)](https://goreportcard.com/report/github.com/green-api/green-api-mcp-gateway)

- [Документация на русском](README_RU.md) 

## Support Links

[![Support](https://img.shields.io/badge/support@green--api.com-D14836?style=for-the-badge&logo=gmail&logoColor=white)](mailto:support@green-api.com)
[![Support](https://img.shields.io/badge/Telegram-2CA5E0?style=for-the-badge&logo=telegram&logoColor=white)](https://t.me/greenapi_support_eng_bot)
[![Support](https://img.shields.io/badge/WhatsApp-25D366?style=for-the-badge&logo=whatsapp&logoColor=white)](https://wa.me/77780739095)

## Guides & News

[![Guides](https://img.shields.io/badge/YouTube-%23FF0000.svg?style=for-the-badge&logo=YouTube&logoColor=white)](https://www.youtube.com/@greenapi-en)
[![News](https://img.shields.io/badge/Telegram-2CA5E0?style=for-the-badge&logo=telegram&logoColor=white)](https://t.me/green_api)
[![News](https://img.shields.io/badge/WhatsApp-25D366?style=for-the-badge&logo=whatsapp&logoColor=white)](https://whatsapp.com/channel/0029VaLj6J4LNSa2B5Jx6s3h)

---

MCP gateway for GREEN-API WhatsApp, Telegram, MAX and Instagram. Lets AI agents (Claude Desktop, OpenClaw, Cursor, and others) send messages, manage instances, and receive notifications using the [Model Context Protocol](https://modelcontextprotocol.io).

## What it does

Send text messages, files by URL, locations, contacts, polls. Forward and edit messages. Manage groups (create, fetch data, add/remove participants). Check phone numbers for WhatsApp, fetch contacts and their info. Get instance state and settings, QR code for authorization. Download the original files of messages. Make and answer voice calls. Receive incoming notifications. Partner API for creating/deleting instances. Multi-instance support in a single gateway. Prompt templates for common scenarios (customer support, broadcasts). Prometheus metrics and OpenTelemetry.

## Hosted servers

GREEN-API runs this gateway for each messenger (Streamable HTTP). No installation is needed:

| Messenger | Address |
|---|---|
| WhatsApp | `https://mcp.green-api.com/mcp` |
| Telegram | `https://mcp-telegram.green-api.com/mcp` |
| MAX | `https://mcp-max.green-api.com/mcp` |
| Instagram | `https://mcp-instagram.green-api.com/mcp` |

1. Add the address to your AI client as a remote MCP server or custom connector. Leave the OAuth Client ID empty.
2. Sign in with your GREEN-API account.
3. Ask the assistant to connect your instance. It returns a link where you enter the instance ID and API token once.

See also the [setup guide](https://green-api.com/en/docs/integration/mcp/integration-setup/). Agent skills: [WhatsApp](skills/green-api-whatsapp/SKILL.md), [Telegram](skills/green-api-telegram/SKILL.md), [MAX](skills/green-api-max/SKILL.md).

## Telegram, MAX and Instagram

The same binary also serves the GREEN-API [Telegram](https://green-api.com/en/telegram/docs/api/), [MAX](https://green-api.com/v3/docs/api/) and [Instagram](https://green-api.com/en/instagram/docs/api/) (beta) APIs. The `messenger` setting (`GREEN_API_MESSENGER`) picks one tool set per running server:

| `messenger` | Tools |
|---|---|
| `whatsapp` (default) | the WhatsApp tools below |
| `telegram` | 61 tools, prefix `telegram_` |
| `max` | 64 tools, prefix `max_` |
| `instagram` | 63 tools, prefix `instagram_` |

```bash
export GREEN_API_MESSENGER=telegram
export GREEN_API_INSTANCE_ID=4100000001
export GREEN_API_TOKEN=your_token
export GREEN_API_URL=https://4100.api.green-api.com   # apiUrl from the instance page
./green-api-mcp-gateway
```

- **Telegram and MAX:** linking the account, messages, files, polls, reactions, chat history, notifications, groups, contacts, settings and the Partner API.
- **Instagram:** Direct chats, posts, carousels and Reels, comments and likes. The account signs in with its login and password or through GREEN-API's browser extension; there is no QR code.

## Architecture

Clean Architecture (Ports & Adapters):

```
cmd/server/main.go                    — entry point, DI wiring
internal/
  domain/                             — business entities, errors, constants (zero dependencies)
  application/                        — ports (interfaces)
  infrastructure/
    auth.go                           — CredentialManager (in-memory credential store)
    config/config.go                  — YAML + env configuration
    greenapi/client.go                — WhatsApp client via Go SDK
    mcp/
      server.go                       — MCP server (stdio/sse)
      tools.go                        — MCP tools registration
      resources.go                    — MCP resources
      prompts.go                      — MCP prompts
    webhook/
      bridge.go                       — polling bridge (off by default)
      receiver.go                     — HTTP receiver
    keycloak/                         — Keycloak sign-in and the instances page
    instancestore/                    — attached instances in Redis
    callvoice/                        — audio for voice calls
  messenger/                          — Telegram, MAX and Instagram tool sets
```

## Build

```bash
go build -o green-api-mcp-gateway ./cmd/server
```

Requires Go 1.26+.

## Transports & endpoints

The server supports four transports, selected via `server.transport` (or the `GREEN_API_TRANSPORT` env var):

| Transport | Endpoints (relative to `host:port`)             | Use case                                                   |
|-----------|--------------------------------------------------|------------------------------------------------------------|
| `stdio`   | stdin/stdout                                     | Local CLIs (Claude Desktop, Cursor) launching the binary.  |
| `sse`     | `GET /` (stream) + `POST /message`               | Legacy MCP clients (SSE only).                             |
| `http`    | `POST/GET /mcp`                                  | Streamable HTTP (MCP 2025-03-26+) — preferred for new clients. |
| `hybrid`  | `/sse` + `/message` **and** `/mcp` on one port   | Public server: serves both legacy SSE and Streamable HTTP. |

All HTTP-based transports also expose:

- `GET /health`, `GET /healthz` — health probes (no auth)
- `GET /favicon.ico`, `GET /favicon.png` — GREEN-API icon

When `auth.mode: proxy` is enabled, the OAuth 2.0 PKCE endpoints are added too:

- `GET /.well-known/oauth-authorization-server` — RFC 8414 metadata
- `GET /.well-known/oauth-protected-resource` — RFC 9728 metadata
- `GET /authorize` — browser-facing authorization form
- `POST /token` — token exchange

With `auth.mode: keycloak` the gateway is a protected resource of the Keycloak MCP realm instead of an OAuth server of its own (see Keycloak mode):

- `GET /.well-known/oauth-protected-resource` (and `/.well-known/oauth-protected-resource/mcp`) — RFC 9728 metadata naming the MCP realm
- `/instances` — the instances page, opened through the link `whatsapp_connect` returns

## Configuration

### Via YAML

```yaml
server:
  transport: stdio   # stdio | sse | http | hybrid
  port: 8090

auth:
  mode: config       # config | proxy | keycloak
  cache_ttl: 300     # seconds (proxy mode only)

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

### Via environment variables

Environment variables take precedence over the YAML config:

The variables below cover both deployment modes. Credentials variables (`GREEN_API_INSTANCE_ID`, `GREEN_API_TOKEN`, `GREEN_API_URL`) apply only to local stdio runs with `auth.mode: config`. For HTTP transports (`sse` on `/sse` + `/message`, `http` on `/mcp`, or `hybrid`) use `auth.mode: proxy` instead — credentials arrive in HTTP headers or via the built-in OAuth flow and the env credentials are ignored.

- `GREEN_API_INSTANCE_ID` — instance ID
- `GREEN_API_TOKEN` — API token
- `GREEN_API_URL` — API base URL (defaults to `https://api.green-api.com`)
- `GREEN_API_TRANSPORT` — transport: `stdio`, `sse`, `http`, or `hybrid`
- `GREEN_API_PORT` — HTTP port (defaults to `8090`)
- `GREEN_API_BASE_URL` — public base URL (used for OAuth issuer/redirects, e.g. `https://mcp.example.com`)
- `GREEN_API_WIDGET_DOMAIN` — unique widget origin for ChatGPT Apps submission metadata (defaults to `GREEN_API_BASE_URL`, then `https://mcp.green-api.com`)
- `GREEN_API_AUTH_MODE` — `config`, `proxy` or `keycloak`
- `GREEN_API_AUTH_CACHE_TTL` — proxy-auth credential cache TTL (seconds)
- `GREEN_API_WEBHOOK_MODE` — `disabled` (default), `polling` or `receiver`. `polling` deletes every notification from the instance queue after logging it, so `whatsapp_receive_notification` and other programs reading the queue will not get them
- `GREEN_API_MESSENGER` — `whatsapp` (default), `telegram`, `max` or `instagram`
- `GREEN_API_PARTNER_URL` — Partner API host for the Telegram, MAX and Instagram partner tools (defaults to `https://api.green-api.com`)
- `LOG_LEVEL` — log level
- `LOG_FORMAT` — `text` or `json`
- keycloak mode: `KEYCLOAK_ISSUER`, `KEYCLOAK_JWKS_URL`, `KEYCLOAK_TOKEN_URL`, `MCP_RESOURCE_URL`, `MCP_CONNECT_CLIENT_ID`, `MCP_CONNECT_CLIENT_SECRET`, `MCP_SESSION_KEY` (base64, 32 bytes), `MCP_PAGE_SESSION_LIFETIME` (default `30m`), `MCP_SCOPES` (default `mcp-gateway`), `INSTANCE_REDIS_URL` (`redis://` or `rediss://`), `INSTANCE_REDIS_CLUSTER` (`true` for Redis Cluster, see below), `INSTANCE_ENCRYPTION_KEYS` (`id:base64-32-bytes[,older...]`, the first seals), `INSTANCE_ALLOWED_API_HOSTS` (comma-separated), `INSTANCE_DEFAULT_API_URL` (default `https://api.green-api.com`)

### Keycloak mode

Set `auth.mode: keycloak` to authenticate MCP requests with access tokens issued by the Keycloak MCP realm. Keycloak mode serves Streamable HTTP at `/mcp` only.

Instance credentials are entered on a browser page, not in the AI client. Attachments belong to the signed-in account and are shared by its AI clients:

- `whatsapp_connect` returns an instance management link;
- `whatsapp_list_instances` lists the attached instances;
- `whatsapp_disconnect` removes an attachment.

Credentials are stored in Redis with encrypted API tokens. Configured `green_api.instances` are ignored in this mode. The rate limit applies to the attached instance a call uses; config and proxy modes are unchanged.

Configuration: the Keycloak issuer, the MCP resource URL (the tokens' audience), the browser client `mcp-connect` and its secret, the session key, Redis and the instance encryption keys; `config/config.example.yaml` lists every setting and its default. The browser client needs these gateway URLs:

- redirect URI: `{gateway}/instances/callback`
- post-logout redirect URI: `{gateway}/instances/resume`

Attached API URLs must be on `instances.allowed_api_hosts`; an empty one means `instances.default_api_url`. The page session lasts 30 minutes by default (`MCP_PAGE_SESSION_LIFETIME`).

Redis must use persistent storage (AOF and RDB, `maxmemory-policy noeviction`). For Redis Cluster, `INSTANCE_REDIS_URL` names a node or discovery endpoint, `rediss://user:password@redis-cluster.redis:6379`; more seed nodes are optional, `?addr=redis-1.redis:6379&addr=redis-2.redis:6379`. Every node's TLS certificate is checked against the URL's host; when each node has its own certificate, add `tls_verify_node_host=true`. Replica reads are refused. Back up the instance encryption keys separately from Redis: the stored tokens cannot be read without them. Access tokens and page sessions already issued stay valid until they expire.

In every mode, the GREEN-API client redacts the request's API token from error text: a failed request keeps its cause and an error answer its upstream message, without the URL.

## Run

```bash
# With environment variables
export GREEN_API_INSTANCE_ID=1101000001
export GREEN_API_TOKEN=your_token
./green-api-mcp-gateway

# With a config file
./green-api-mcp-gateway --config config.yaml
```

## Integration

### Claude Desktop (local stdio)

Add to `claude_desktop_config.json`:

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

## MCP Tools

### Messaging

[*Link to documentation*](https://green-api.com/en/docs/integration/mcp/tools/#sending-messages)

- `whatsapp_send_message` — text message
- `whatsapp_send_file` — file by URL
- `whatsapp_send_location` — location
- `whatsapp_send_contact` — contact (vCard)
- `whatsapp_send_poll` — poll
- `whatsapp_forward_messages` — forward
- `whatsapp_edit_message` — edit
- `whatsapp_delete_message` — delete
- `whatsapp_download_file` — original file of a message at full quality: a fresh link, plus the image itself for images up to 2 MB

### Instance

[*Link to documentation*](https://green-api.com/en/docs/integration/mcp/tools/#instance-management)

- `whatsapp_get_state` — authorization state
- `whatsapp_get_settings` — current settings
- `whatsapp_set_settings` — update settings
- `whatsapp_get_qr` — authorization QR code
- `whatsapp_connect` — connect instance
- `whatsapp_disconnect` — disconnect instance

### Contacts

[*Link to documentation*](https://green-api.com/en/docs/integration/mcp/tools/#contacts)

- `whatsapp_get_contacts` — contact list
- `whatsapp_get_contact_info` — contact information
- `whatsapp_check_whatsapp` — phone number check

### Groups

[*Link to documentation*](https://green-api.com/en/docs/integration/mcp/tools/#groups)

- `whatsapp_create_group` — create a group
- `whatsapp_get_group_data` — group data
- `whatsapp_add_group_participant` — add a participant
- `whatsapp_remove_group_participant` — remove a participant
- `whatsapp_leave_group` — leave a group

### Calls

- `whatsapp_make_call` — start a voice call; with `audio_url` (Ogg/Opus in Opus low-delay mode, for example `ffmpeg -c:a libopus -b:a 32k -application lowdelay`) the server plays that recording when the person answers, then ends the call
- `whatsapp_accept_call` — answer the incoming call
- `whatsapp_reject_call` — decline the incoming call
- `whatsapp_end_call` — end the current call
- `whatsapp_get_call_state` — current call state and why the last call ended
- `whatsapp_last_incoming_calls` — incoming calls journal
- `whatsapp_last_outgoing_calls` — outgoing calls journal
- `whatsapp_get_call_recording` — recording of a finished call

### Notifications

[*Link to documentation*](https://green-api.com/en/docs/integration/mcp/tools/#notification-queue)

- `whatsapp_receive_notification` — receive an incoming notification (long-poll)
- `whatsapp_delete_notification` — remove a handled notification from the queue

### Partner API

[*Link to documentation*](https://green-api.com/en/docs/integration/mcp/tools/#partner-api)

- `whatsapp_create_instance` — create an instance
- `whatsapp_delete_instance` — delete an instance
- `whatsapp_get_instances` — list instances

## MCP Resources

- `whatsapp://instance/{id}/state` — instance state
- `whatsapp://instance/{id}/settings` — instance settings

## MCP Prompts

- `whatsapp_customer_support` — template for customer support
- `whatsapp_broadcast` — template for broadcast messaging

## Dependencies

- [mcp-go](https://github.com/mark3labs/mcp-go) — MCP SDK
- [whatsapp-api-client-golang](https://github.com/green-api/whatsapp-api-client-golang) — GREEN-API Go SDK

## Development

```bash
go test ./...
gofmt -w .
GOOS=linux GOARCH=amd64 go build -o green-api-mcp-gateway-linux ./cmd/server
```

## License

MIT — see [LICENSE](LICENSE).
