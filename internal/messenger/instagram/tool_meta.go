// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instagram

const (
	chatIDHint = "Chat ID: digits only, the numeric ID of an account (for example 49547665464) or of a group chat; an @username such as @green_api works too. Get IDs from " +
		ToolGetChats + " or " + ToolCheckAccount
	accountIDHint = "Account: its numeric ID (for example 49547665464) or @username"

	messageIDHint = "Message ID (idMessage), digits only"
	quotedHint    = "ID of a message in the same chat to reply to"
	postIDHint    = "Post or Reel: its numeric ID, short code (ChZkhT4cQH7) or link (https://www.instagram.com/p/ChZkhT4cQH7/)"
	commentIDHint = "Comment ID, digits only, from " + ToolGetComments
	captionHint   = "Caption, up to 2200 characters"
	cursorHint    = "cursor from the previous page's answer, to get the next page"

	doneResult = `{"ok": true}`

	serverInstructions = `GREEN-API Instagram gateway (beta API): Instagram Direct chats, posts, Reels and comments of an Instagram account signed in to a GREEN-API instance.

- Chat IDs are digits only: a person's account ID or a group chat's ID, never negative and without @c.us. Tools also take an @username. On the free Developer plan only 3 chats can be used, and a person's @username and numeric ID count as two: resolve people with ` + ToolCheckAccount + ` and keep to the numeric ID.
- There is no phone-number addressing and no QR code. If ` + ToolGetState + ` is not "authorized", the account signs in with ` + ToolLogin + ` (its username, phone or email and password; only with the user's go-ahead) or through the green-api-connector browser extension. Never repeat a login Instagram rejected or answered with 429 or timeout: repeated attempts get the account blocked.
- Direct sends text (up to 1000 characters), images, videos and voice messages (MP4 or M4A audio). Documents, polls, locations and contact cards cannot be sent, only received.
- Messages are queued; a returned idMessage means accepted, not delivered. Statuses arrive as notifications and in ` + ToolLastOutgoingMessages + `.
- Posts, Reels and comments are public. Show the user the media and text and get a clear yes before publishing, commenting, or deleting.
- Instagram restricts accounts that send the same text to many people, message strangers, or post identical comments or likes in a row. Write to people who expect it, vary the wording and keep a slow pace. A 429 "action rate-limited by Instagram" suspends that kind of action: stop it, do not retry.
- An instance signed in through the browser extension cannot send voice messages, publish Reels or edit comments (422); ` + ToolLogout + ` and ` + ToolLogin + ` lift that.
- Ask the user before messaging many chats, leaving groups, removing people, deleting messages or logging out.`
)

var notificationSettings = []struct{ arg, field, desc string }{
	{"outgoing_webhook", "outgoingWebhook", "Notify about delivery statuses of sent messages"},
	{"outgoing_message_webhook", "outgoingMessageWebhook", "Notify about messages sent from the Instagram apps"},
	{"outgoing_api_message_webhook", "outgoingAPIMessageWebhook", "Notify about messages sent through the API"},
	{"outgoing_comment_webhook", "outgoingCommentWebhook", "Notify about comments left from the Instagram apps"},
	{"outgoing_api_comment_webhook", "outgoingAPICommentWebhook", "Notify about comments sent through the API"},
	{"outgoing_comment_status_webhook", "outgoingCommentStatusWebhook", "Notify about the results of sending, editing, deleting and liking comments through the API (failures always arrive)"},
	{"outgoing_api_post_webhook", "outgoingAPIPostWebhook", "Notify about posts created through the API"},
	{"outgoing_post_status_webhook", "outgoingPostStatusWebhook", "Notify about the results of publishing, editing and deleting posts through the API (failures always arrive)"},
	{"incoming_webhook", "incomingWebhook", "Notify about incoming messages"},
	{"incoming_comment_webhook", "incomingCommentWebhook", "Notify about new comments on the account's posts"},
	{"incoming_like_webhook", "incomingLikeWebhook", "Notify about likes on the account's posts, Reels and comments"},
	{"incoming_message_status_webhook", "incomingMessageStatusWebhook", "Notify when incoming messages are read"},
	{"state_webhook", "stateWebhook", "Notify about instance state changes"},
	{"edited_message_webhook", "editedMessageWebhook", "Notify about edited messages"},
	{"deleted_message_webhook", "deletedMessageWebhook", "Notify about deleted messages"},
	{"poll_message_webhook", "pollMessageWebhook", "Notify about polls and votes"},
}

var partnerSettings = []string{
	"outgoing_webhook", "outgoing_message_webhook", "outgoing_api_message_webhook",
	"incoming_webhook", "incoming_message_status_webhook", "state_webhook",
}

var verificationTypes = []string{"confirm_from_device", "phone_number", "email", "otp"}
