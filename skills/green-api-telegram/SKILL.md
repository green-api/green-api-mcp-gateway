---
name: green-api-telegram
description: Message people, groups and channels on Telegram with the GREEN-API Telegram MCP server - send texts, files, polls and locations, read chat history and incoming messages, manage groups and contacts. Use when the user works with a Telegram account connected to GREEN-API.
license: MIT
compatibility: Needs the GREEN-API Telegram MCP server (https://mcp-telegram.green-api.com/mcp) connected in the agent's MCP client and a Telegram instance from console.green-api.com.
---

# Telegram by GREEN-API

GREEN-API links a Telegram account to an **instance** with an instance ID, an API token and an API URL from [console.green-api.com](https://console.green-api.com). The GREEN-API Telegram MCP server exposes it as `telegram_*` tools.

## Connect the MCP server

Skip this section if `telegram_*` tools are already available.

- Server URL: `https://mcp-telegram.green-api.com/mcp` (Streamable HTTP).
- Claude Code: `claude mcp add --transport http green-api-telegram https://mcp-telegram.green-api.com/mcp`
- Sign-in: on first use the client opens a GREEN-API sign-in page in the browser. If a tool answers with a link from `telegram_connect`, ask the user to open it and attach the instance there (instance ID and API token). With one instance attached, leave `instance_id` out of tool calls.
- Do not ask the user to paste the API token into the chat.

## Check the account first

Call `telegram_get_state`. `authorized` means ready.

- `notAuthorized`: link the account. Show the image from `telegram_get_qr`; the user scans it in Telegram under Settings > Devices > Link Desktop Device. The code expires within seconds, so fetch a new one if the scan fails. Alternatively, call `telegram_start_authorization` with the phone number, then `telegram_send_authorization_code` with the code Telegram sends.
- `pendingPassword`: ask the user for the account's 2FA password and call `telegram_send_authorization_password`.
- `starting`: wait a few minutes.
- `suspended` with `suspendedType: shadow`: sending was paused after Telegram refused messages to strangers. It lifts after 24 hours or with `telegram_reboot`.

## Chat IDs

Chat IDs are numeric strings: positive for people (`10000000`) and negative for groups, supergroups and channels (`-1001234567890`).

- To message a phone number or `@username`, call `telegram_check_account` first and use the returned `chatId`.
- Sending to someone the account never talked to can fail with `chatId unresolvable on this session`.
- Find existing chats with `telegram_get_chats`.

## Send

| Task | Tool | Notes |
|---|---|---|
| Text | `telegram_send_message` | Up to 4096 characters; `*bold*`, `_italic_`, `~strike~`, `` `mono` ``; reply with `quoted_message_id` |
| File from a URL | `telegram_send_file` | Up to 100 MB; `file_name` needs an extension |
| Local file | `telegram_send_file_by_upload` | base64 contents |
| Poll or quiz | `telegram_send_poll` | Groups, channels and bots only: Telegram rejects polls to people |
| Location, contact card | `telegram_send_location`, `telegram_send_contact` | |
| Forward | `telegram_forward_messages` | |

A returned `idMessage` means queued. Delivery shows up in `telegram_last_outgoing_messages` and in notifications. Message IDs are unique only within their chat, so always pass `chat_id` with them.

Before messaging more than a few chats, show the user the text and the recipient list and get a clear yes. On the free Developer plan only 3 chats can be messaged in total.

## Read

- Recent messages: `telegram_last_incoming_messages` and `telegram_last_outgoing_messages` (`minutes`, default 60).
- One chat: `telegram_get_chat_history` (`count`, default 50). One message: `telegram_get_message`. Files: `telegram_download_file`.
- Notification queue: `telegram_receive_notification`, handle the notification, then `telegram_delete_notification` with its `receiptId`. This works only while the webhook URL is empty.

## Groups and contacts

- `telegram_get_group_data` returns members only with `include_participants`. Admin changes need admin rights.
- `telegram_add_contact`, `telegram_edit_contact` and `telegram_delete_contact` manage the account's Telegram contact list.
- Confirm with the user before `telegram_leave_group`, `telegram_remove_group_participant`, `telegram_delete_message`, `telegram_clear_messages_queue`, `telegram_logout` or `telegram_update_api_token` (the old token stops working at once).

## Partner accounts

`telegram_get_instances`, `telegram_create_instance` and `telegram_delete_instance` manage instances of a GREEN-API partner account. They take `partner_token` instead of `instance_id`. Creating an instance is billed to the partner; deleting one does not log out the linked Telegram session, so call `telegram_logout` on it first.
