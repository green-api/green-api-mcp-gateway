---
name: green-api-whatsapp
description: Send and read WhatsApp messages, files, polls and voice calls, manage groups and contacts, and link a WhatsApp number by QR code through the GREEN-API MCP server. Use when the user wants to do anything on WhatsApp with a GREEN-API instance - message a phone number or a group, check whether a number is on WhatsApp, read chat history or new incoming messages, make or answer a call, or connect and check an instance.
license: MIT
compatibility: Needs the GREEN-API MCP server (https://mcp.green-api.com/mcp) connected in the agent's MCP client and a GREEN-API instance from console.green-api.com.
---

# WhatsApp by GREEN-API

GREEN-API links a regular WhatsApp number to an API, the same way WhatsApp Web links a browser. Each linked number is an **instance** with an instance ID and an API token from [console.green-api.com](https://console.green-api.com). The GREEN-API MCP server exposes the instance as `whatsapp_*` tools.

## Connect the MCP server

Skip this section if `whatsapp_*` tools are already available.

- Server URL: `https://mcp.green-api.com/mcp` (Streamable HTTP).
- Claude Code: `claude mcp add --transport http green-api https://mcp.green-api.com/mcp`
- Clients configured with JSON: `{"mcpServers": {"green-api": {"url": "https://mcp.green-api.com/mcp"}}}`
- Sign-in: on first use the client opens a GREEN-API page in the browser, where the user signs in to GREEN-API.
- Attach an instance once: `whatsapp_connect` returns a link, and the user enters the instance ID and API token on that page. The instance then stays attached for all AI clients signed in to the same account. If a tool answers that no instance is attached, call `whatsapp_connect` and give the user the link.
- `whatsapp_list_instances` shows the attached instances, `whatsapp_disconnect` detaches one. With one instance attached, leave `instance_id` out of tool calls; with several, pass it.
- Do not ask the user to paste the API token into the chat.

## Check the instance first

Call `whatsapp_get_state` before the first send in a session:

| State | Meaning | What to do |
|---|---|---|
| `authorized` | Ready | Go ahead |
| `notAuthorized` | No WhatsApp number linked | Link one (next section) |
| `starting` | Instance is starting up | Wait up to 5 minutes; if it stays, `whatsapp_reboot` |
| `sleepMode` | The phone is offline | Ask the user to turn the phone on and open WhatsApp |
| `suspended` or `yellowCard` | Temporary restrictions from WhatsApp | Stop bulk sending |
| `blocked` | The number is banned by WhatsApp | Nothing to fix through the API |

`whatsapp_get_state` is limited to one request per second per instance. Do not call it in a tight loop.

## Link a number

1. `whatsapp_get_qr` returns the QR image and a `qrLink`. Always give the user the `qrLink` as a clickable link.
2. The user scans it in WhatsApp: Settings > Linked devices > Link a device.
3. The QR changes every 20 seconds. If the user is too slow, call `whatsapp_get_qr` again.
4. Confirm with `whatsapp_get_state` that the state is `authorized`.

Without a camera: `whatsapp_get_authorization_code` with the phone number in international format, digits only. The user enters the code in WhatsApp: Linked devices > Link a device > Link with phone number instead. The code is valid for about 2.5 minutes.

A QR is only issued to an instance with no linked number. Call `whatsapp_logout` first only if the user wants to replace the linked number.

## Chat IDs

- Person: international phone number, digits only, plus `@c.us`. `+7 (987) 654-32-10` becomes `79876543210@c.us`.
- Group: ends in `@g.us`, for example `120363043968066561@g.us`. Group IDs are issued by WhatsApp: take them from `whatsapp_create_group`, `whatsapp_get_contacts` or an incoming message. Never build one by hand.
- Not sure a number has WhatsApp: `whatsapp_check_whatsapp`. Do not run it over long lists: mass checks raise the risk of a ban.

## Send

| Task | Tool | Limits |
|---|---|---|
| Text | `whatsapp_send_message` | Up to 20000 characters |
| File from a public URL | `whatsapp_send_file` | Up to 100 MB; `file_name` must include the extension; caption up to 1024 characters |
| Local file | `whatsapp_send_file_by_upload` | Up to 100 MB; or `whatsapp_upload_file` to get a URL you can reuse |
| Poll | `whatsapp_send_poll` | Question up to 255 characters; 2 to 12 distinct options, each up to 100 characters |
| Location, contact card | `whatsapp_send_location`, `whatsapp_send_contact` | |
| Forward, edit, delete | `whatsapp_forward_messages`, `whatsapp_edit_message`, `whatsapp_delete_message` | Need the `id_message` of the original |

A returned `idMessage` means the message entered the instance's send queue, not that it was delivered. The queue sends one message at a time with the interval set by `delay_message` in `whatsapp_set_settings` (milliseconds, minimum 500).

## Avoid getting the number banned

- Message people who expect it: they wrote first, agreed to receive messages, or have the number saved.
- No more than about 200 messages a day to customers from one number. Warm up a new number for at least 10 days before sending in bulk.
- For bulk sending set `delay_message` to 15000 (15 seconds).
- Keep messages short and personal, and add a way to opt out.

Before sending the same message to more than a few people, show the user the recipient list and the text and get a clear yes. Stop if `whatsapp_get_state` stops returning `authorized`.

## Read messages

- Recent messages: `whatsapp_last_incoming_messages` and `whatsapp_last_outgoing_messages` (`minutes`, default 60, max 1440).
- One chat: `whatsapp_get_chat_history` with a small `count` (default 50, max 100). One message: `whatsapp_get_message`.
- Original file of a message: `whatsapp_download_file` returns a fresh download link, and for images up to 2 MB also the image itself.
- Mark as read: `whatsapp_read_chat`.
- Contacts: `whatsapp_get_contacts`, `whatsapp_get_contact_info`, `whatsapp_get_contact_avatar`.

### Notification queue

1. `whatsapp_receive_notification` waits about 5 seconds and returns one notification, or nothing if the queue is empty.
2. Handle it, then call `whatsapp_delete_notification` with its `receiptId`. Until then the same notification stays first in the queue.
3. Repeat until the queue is empty. Notifications are kept for 24 hours.

The queue only works while no webhook URL is set: otherwise the call fails with "custom webhook url is set". Incoming messages are queued only when `incoming_webhook` is on. Check with `whatsapp_get_settings`, and ask the user before clearing a webhook URL: another system may depend on it.

## Groups

- `whatsapp_create_group` with a name and participant chat IDs.
- `whatsapp_get_group_data` returns members, name and invite link.
- `whatsapp_add_group_participant`, `whatsapp_remove_group_participant`, `whatsapp_set_group_admin` and `whatsapp_remove_group_admin` need the linked number to be a group admin.
- `whatsapp_leave_group` to leave.

## Calls

- `whatsapp_make_call` places a 1:1 voice call. It works only to chats that wrote or called the instance in the last 72 hours, and only if the instance plan includes calls. Group calls are not supported.
- The server carries no live audio. Without `audio_url` an answered call is silent. With `audio_url` the server plays the recording when the person answers, then ends the call. The file must be Ogg/Opus, up to 5 MB and 10 minutes, encoded in Opus low-delay mode (for example `ffmpeg -c:a libopus -b:a 32k -application lowdelay`).
- Follow the call with `whatsapp_get_call_state` (`idle`, `inc-call`, `out-call`, `on-call`) and end it with `whatsapp_end_call`.
- Incoming call: `whatsapp_accept_call` or `whatsapp_reject_call`.
- History: `whatsapp_last_incoming_calls`, `whatsapp_last_outgoing_calls`. A call can take up to 2 minutes to appear.
- `whatsapp_get_call_recording` works only when recording is enabled for the account.

## Partner tools

`whatsapp_create_instance`, `whatsapp_delete_instance` and `whatsapp_get_instances` need a partner token and are only for GREEN-API partners. Deleting an instance cannot be undone: confirm with the user first.

## Errors

- HTTP 429: too many requests for this instance. Sending methods allow 50 per second; state, settings, reboot and logout allow 1 per second. Wait a second and retry once.
- Errors mentioning an unauthorized instance: check `whatsapp_get_state` and link the number.

## Links

- [MCP server setup](https://green-api.com/en/docs/integration/mcp/integration-setup/)
- [API documentation](https://green-api.com/en/docs/api/)
- [How to protect a number from a ban](https://green-api.com/en/docs/faq/how-to-protect-number-from-ban/)
