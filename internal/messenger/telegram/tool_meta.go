// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package telegram

const (
	chatIDHint = "Chat ID: a numeric string, positive for a person (for example 10000000) and negative for a group, supergroup or channel (for example -1001234567890). Get it from " +
		ToolGetChats + " or " + ToolCheckAccount
	sendChatIDHint = chatIDHint + ". Sending tools also accept phone@c.us, for example 79876543210@c.us"

	messageIDHint  = "Message ID (idMessage). It is unique only within its chat"
	quotedHint     = "ID of a message in the same chat to reply to"
	typingTimeHint = "Show the typing status for this many milliseconds before sending, 1000 to 20000"

	doneResult = `{"ok": true}`

	serverInstructions = `GREEN-API Telegram gateway: sends and reads messages of a Telegram account linked to a GREEN-API instance.

- Chat IDs are numeric strings: positive for people, negative for groups, supergroups and channels. There is no @c.us suffix except as a phone@c.us shortcut in sending tools.
- Before the first message to someone new, resolve their phone number or @username to a chat ID with ` + ToolCheckAccount + `. Sending to a person the account has never talked to can fail with "chatId unresolvable on this session".
- Telegram does not deliver polls to private chats with people: send polls to groups, channels or bots.
- Messages are queued and sent one by one; a returned idMessage means accepted, not delivered. Delivery statuses arrive as notifications and in ` + ToolLastOutgoingMessages + `.
- If ` + ToolGetState + ` is not "authorized", link the Telegram account: show the QR code from ` + ToolGetQR + ` (scanned in Telegram under Settings > Devices > Link Desktop Device), or use ` + ToolStartAuthorization + ` and ` + ToolSendAuthorizationCode + ` with the code Telegram sends. In state pendingPassword, ask the user for the 2FA password and call ` + ToolSendAuthorizationPassword + `.
- Ask the user before sending to many chats, leaving groups, removing people or deleting messages.`
)

var groupAdminPermissions = []string{
	"canManageChat", "canChangeInfo", "canPostMessages", "canEditMessages", "canDeleteMessages",
	"canInviteUsers", "canRestrictMembers", "canPinMessages", "canManageTopics", "canPromoteMembers",
	"canManageVideoChats", "canPostStories", "canEditStories", "canDeleteStories", "isAnonymous",
}

var groupSettings = []struct{ arg, field, desc string }{
	{"allow_send_messages", "allowParticipantsSendMessages", "Members can send text messages"},
	{"allow_send_media", "allowParticipantsSendMedia", "Members can send photos, videos, files and voice messages"},
	{"allow_send_polls", "allowParticipantsSendPolls", "Members can send polls"},
	{"allow_send_other_messages", "allowParticipantsSendOtherMessages", "Members can send stickers, GIFs, games and inline bot results"},
	{"allow_add_web_page_previews", "allowParticipantsAddWebPagePreviews", "Members can attach link previews"},
	{"allow_edit_group_settings", "allowParticipantsEditGroupSettings", "Members can change the group name, photo and description"},
	{"allow_add_members", "allowParticipantsAddMembers", "Members can add new members"},
	{"allow_pin_messages", "allowParticipantsPinMessages", "Members can pin messages"},
}

var typingTypes = []string{
	"text", "record_voice_note", "upload_voice_note", "record_video_note", "upload_video_note",
	"record_video", "upload_video", "upload_photo", "upload_document", "choose_sticker",
	"choose_location", "choose_contact",
}
