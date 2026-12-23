---
name: green-api-max
description: Message people and groups in the MAX messenger with the GREEN-API MAX MCP server - send texts, files, polls and locations, read chat history, calls and incoming messages, manage groups and contacts. Use when the user works with a MAX account connected to GREEN-API.
license: MIT
compatibility: Needs the GREEN-API MAX MCP server (https://mcp-max.green-api.com/mcp) connected in the agent's MCP client and a MAX instance from console.green-api.com.
---

# MAX by GREEN-API

GREEN-API links a MAX messenger account to an **instance** with an instance ID, an API token and an API URL from [console.green-api.com](https://console.green-api.com). The GREEN-API MAX MCP server exposes it as `max_*` tools.

## Connect the MCP server

Skip this section if `max_*` tools are already available.

- Server URL: `https://mcp-max.green-api.com/mcp` (Streamable HTTP).
- Claude Code: `claude mcp add --transport http green-api-max https://mcp-max.green-api.com/mcp`
- Sign-in: on first use the client opens a GREEN-API sign-in page in the browser. If a tool answers with a link from `max_connect`, ask the user to open it and attach the instance there (instance ID and API token). With one instance attached, leave `instance_id` out of tool calls.
- Do not ask the user to paste the API token into the chat.

## Check the account first

Call `max_get_state`. `authorized` means ready.

- `notAuthorized`: link the account. Show the image from `max_get_qr`; the user scans it in the MAX app under Profile > Devices > Sign in by QR code. The code expires within seconds, so fetch a new one if the scan fails.
- `pendingPassword`: ask the user for the account's cloud password and call `max_send_authorization_password`.
- `starting`: wait a few minutes.
- `suspended`: only saved contacts can be messaged. With `suspendedType: shadow` it lifts after 24 hours or with `max_reboot`.

## Chat IDs

Chat IDs are numeric strings: positive for people (`10000000`) and negative for groups and channels (`-10000000000000`).

- To message a phone number, call `max_check_account` first and use the returned `chatId`. Only Russian (7…) and Belarusian (375…) numbers can be checked, and checks are limited.
- Find known people with `max_get_contacts` and existing chats with `max_get_chats`.

## Send

| Task | Tool | Notes |
|---|---|---|
| Text | `max_send_message` | Up to 4000 characters; `*bold*`, `_italic_`, `~strike~`, `^underline^`; reply with `quoted_message_id` |
| File from a URL | `max_send_file` | Up to 100 MB; `file_name` needs an extension; audio without a caption arrives as a voice message |
| Local file | `max_send_file_by_upload` | base64 contents |
| Poll | `max_send_poll` | 1 to 12 options |
| Location, contact | `max_send_location`, `max_send_contact` | The shared contact must be in the account's contacts |
| Forward | `max_forward_messages` | |

A returned `idMessage` means queued. Delivery shows up in `max_last_outgoing_messages` and in notifications. Message IDs are unique only within their chat, so always pass `chat_id` with them. `max_edit_message` and `max_delete_message` work only on the account's own messages; edits must be text and within 24 hours.

Before messaging more than a few chats, show the user the text and the recipient list and get a clear yes. MAX suspends accounts that open too many new chats. On the free Developer plan only 3 chats can be messaged a month.

## Read

- Recent messages: `max_last_incoming_messages` and `max_last_outgoing_messages` (`minutes`, default 60). Calls: `max_last_incoming_calls` and `max_last_outgoing_calls`.
- One chat: `max_get_chat_history` (`count`, default 50). One message: `max_get_message`. Files: `max_download_file`.
- Notification queue: `max_receive_notification`, handle the notification, then `max_delete_notification` with its `receiptId`. This works only while the webhook URL is empty.

## Groups, contacts and profile

- `max_get_group_data` returns members only with `include_participants`. Admin changes need admin rights.
- `max_add_contact`, `max_edit_contact` and `max_delete_contact` manage the account's MAX contact list.
- `max_update_profile` changes the account's name and "About me" text.
- `max_get_state_history` shows when the account was linked, unlinked or blocked.
- Confirm with the user before `max_leave_group`, `max_remove_group_participant`, `max_delete_message`, `max_clear_messages_queue` or `max_logout`.

## Cloud password

`max_get_authorization_password_status` tells whether the account has a cloud password. `max_set_authorization_password`, `max_edit_authorization_password` and `max_delete_authorization_password` manage it. Setting or changing it logs out every other session of the account, and MAX refuses a new password in the first 24 hours after linking. Confirm with the user before changing it.

## Partner accounts

`max_get_instances`, `max_create_instance` and `max_delete_instance` manage instances of a GREEN-API partner account. They take `partner_token` instead of `instance_id`. Creating an instance is billed to the partner; deleting one does not log out the linked MAX session, so call `max_logout` on it first.
