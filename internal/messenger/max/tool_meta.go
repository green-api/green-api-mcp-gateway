// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package max

const (
	chatIDHint = "Chat ID: a numeric string, positive for a person (for example 10000000) and negative for a group or channel (for example -10000000000000). Get it from " +
		ToolGetChats + ", " + ToolGetContacts + " or " + ToolCheckAccount
	sendChatIDHint = chatIDHint + ". Sending tools also accept phone@c.us for Russian and Belarusian numbers, for example 79876543210@c.us"

	messageIDHint  = "Message ID (idMessage). It is unique only within its chat"
	quotedHint     = "ID of a message in the same chat to reply to"
	typingTimeHint = "Show the typing status for this many milliseconds before sending, 1000 to 20000"

	doneResult = `{"ok": true}`

	serverInstructions = `GREEN-API MAX gateway: sends and reads messages of a MAX messenger account linked to a GREEN-API instance.

- Chat IDs are numeric strings: positive for people, negative for groups and channels. There is no @c.us suffix except as a phone@c.us shortcut for Russian and Belarusian numbers in sending tools.
- Before the first message to someone new, turn their phone number into a chat ID with ` + ToolCheckAccount + ` (Russian and Belarusian numbers only) or find them with ` + ToolGetContacts + `.
- Messages are queued and sent one by one; a returned idMessage means accepted, not delivered. Delivery statuses arrive as notifications and in ` + ToolLastOutgoingMessages + `.
- Only messages the account sent can be edited (within 24 hours, text only) or deleted.
- If ` + ToolGetState + ` is not "authorized", link the MAX account: show the QR code from ` + ToolGetQR + ` (scanned in the MAX app under Profile > Devices > Sign in by QR code). In state pendingPassword, ask the user for the account's cloud password and call ` + ToolSendAuthorizationPassword + `.
- Ask the user before sending to many chats, leaving groups, removing people or deleting messages.`
)

var groupSettings = []struct{ arg, field, desc string }{
	{"allow_edit_group_settings", "allowParticipantsEditGroupSettings", "Members can change the name, picture, description and other group settings"},
	{"allow_pin_messages", "allowParticipantsPinMessages", "Members can pin messages"},
	{"allow_add_members", "allowParticipantsAddMembers", "Members can add new members"},
	{"allow_copy_messages", "allowParticipantsCopyMessages", "Members can copy and forward messages"},
	{"allow_change_avatar", "allowParticipantsChangeAvatar", "Members can change the group picture"},
	{"allow_call", "allowParticipantsCall", "Members can start calls"},
}

var typingTypes = []string{"text", "recording", "video", "image", "file"}
