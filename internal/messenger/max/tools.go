// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package max

import (
	"context"
	"errors"
	"fmt"
	"strings"

	gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"
	"github.com/mark3labs/mcp-go/mcp"
)

func registerTools(s *gw.Server) {
	registerAccountTools(s)
	registerSendingTools(s)
	registerReceivingTools(s)
	registerJournalTools(s)
	registerQueueTools(s)
	registerGroupTools(s)
	registerServiceTools(s)
	registerContactTools(s)
	registerPartnerTools(s)
}

func chatArg() gw.Arg     { return gw.Str("chat_id", "chatId", chatIDHint).Required() }
func sendChatArg() gw.Arg { return gw.Str("chat_id", "chatId", sendChatIDHint).Required() }
func messageIDArg() gw.Arg {
	return gw.Str("id_message", "idMessage", messageIDHint).Required()
}
func quotedArg() gw.Arg { return gw.Str("quoted_message_id", "quotedMessageId", quotedHint) }
func typingArg() gw.Arg {
	return gw.Int("typing_time", "typingTime", typingTimeHint).Between(1000, 20000)
}

func registerAccountTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:  ToolGetState,
		Title: "Get Account State",
		Description: "Get the instance state: authorized (ready), notAuthorized (link the MAX account with " + ToolGetQR + "), pendingPassword (send the cloud password with " + ToolSendAuthorizationPassword + "), " +
			"starting (wait up to 5 minutes), blocked, or suspended with suspendedType (shadow: paused by GREEN-API after MAX refused messages to new chats, lifts after 24 hours or a reboot; real: imposed by MAX) and suspendedUntil. " +
			"While suspended, only saved contacts can be messaged. Limited to 1 request per second.",
		Method:   MethodGetStateInstance,
		ReadOnly: true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetSettings,
		Title:       "Get Settings",
		Description: "Get the instance settings: account ID (wid), webhook URL and token, send interval, read marks and which notification types are enabled.",
		Method:      MethodGetSettings,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:  ToolSetSettings,
		Title: "Update Settings",
		Description: "Update instance settings; pass only what changes. The instance restarts and applies them within 5 minutes. " +
			ToolReceiveNotification + " works only while webhook_url is empty.",
		Method:      MethodSetSettings,
		Destructive: true,
		AtLeastOne:  true,
		Args:        settingsArgs(),
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetAccountInfo,
		Title:       "Get Account Info",
		Description: "Get the linked MAX account: phone number, avatar URL, own chat ID, invite link, state and history sync progress.",
		Method:      MethodGetAccountSettings,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetStateHistory,
		Title:       "Get State History",
		Description: "List the instance's past authorization states (authorized, notAuthorized, blocked) with times and the account's phone number, newest first. Useful to find when and why the account disconnected.",
		Method:      MethodGetStateHistory,
		ReadOnly:    true,
		Args: []gw.Arg{
			gw.Int("count", "", "Number of records, 1 to 100, default 20").Between(1, 100),
		},
		Filter: gw.LimitedBy("count", 20, 100),
		Empty:  `[]`,
	})

	registerAuthorizationTools(s)
	registerAccountAdminTools(s)
}

func settingsArgs() []gw.Arg {
	return []gw.Arg{
		gw.Str("webhook_url", "webhookUrl", "URL that receives notifications; an empty string turns webhooks off"),
		gw.Str("webhook_url_token", "webhookUrlToken", "Value of the Authorization header sent with every webhook call; an empty string clears it"),
		gw.Int("delay_send_messages_milliseconds", "delaySendMessagesMilliseconds", "Interval between queued messages in milliseconds, 500 to 600000").Between(500, 600000),
		gw.YesNo("mark_incoming_messages_read", "markIncomingMessagesReaded", "Mark incoming messages as read when they arrive"),
		gw.YesNo("mark_incoming_messages_read_on_reply", "markIncomingMessagesReadedOnReply", "Mark incoming messages as read when replying through the API; overrides mark_incoming_messages_read"),
		gw.YesNo("outgoing_webhook", "outgoingWebhook", "Notify about delivery statuses of sent messages"),
		gw.YesNo("outgoing_message_webhook", "outgoingMessageWebhook", "Notify about messages sent from the MAX apps"),
		gw.YesNo("outgoing_api_message_webhook", "outgoingAPIMessageWebhook", "Notify about messages sent through the API"),
		gw.YesNo("incoming_webhook", "incomingWebhook", "Notify about incoming messages and files"),
		gw.YesNo("state_webhook", "stateWebhook", "Notify about instance state changes"),
		gw.YesNo("edited_message_webhook", "editedMessageWebhook", "Notify about edited messages"),
		gw.YesNo("deleted_message_webhook", "deletedMessageWebhook", "Notify about deleted messages"),
		gw.YesNo("poll_message_webhook", "pollMessageWebhook", "Notify about polls"),
		gw.YesNo("incoming_call_webhook", "incomingCallWebhook", "Notify about incoming calls"),
		gw.YesNo("outgoing_call_webhook", "outgoingCallWebhook", "Notify about outgoing calls"),
		gw.YesNo("incoming_message_status_webhook", "incomingMessageStatusWebhook", "Notify when incoming messages are read on another device"),
		gw.YesNo("download_url_jpeg", "downloadUrlJpeg", "Add a JPEG link to received images and stickers"),
	}
}

func registerAuthorizationTools(s *gw.Server) {
	s.AddTool(
		mcp.NewTool(ToolGetQR,
			mcp.WithDescription("Get a QR code that links a MAX account to the instance. Show the image to the user: they scan it in the MAX app under Profile > Devices > Sign in by QR code. "+
				"The code expires within seconds, so call again for a fresh one. If the account has a cloud password, the state turns to pendingPassword: then call "+ToolSendAuthorizationPassword+". "+
				"Returns alreadyLogged when the instance is already linked."),
			s.InstanceArg(),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := s.ResolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			raw, err := s.Client().Call(ctx, instanceID, MethodQR, nil, nil)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return gw.QRResult(raw, "Scan this QR code in the MAX app: Profile > Devices > Sign in by QR code."), nil
		},
		gw.ReadOnlyTool("Get QR Code"),
	)

	s.Register(gw.ToolSpec{
		Name:        ToolSendAuthorizationPassword,
		Title:       "Send Cloud Password",
		Description: "Send the account's cloud password to finish linking when the state is pendingPassword after a QR scan. Too many wrong attempts lock linking for a while.",
		Method:      MethodSendAuthorizationPassword,
		Args: []gw.Arg{
			gw.Str("password", "password", "The account's cloud password").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetAuthorizationPasswordStatus,
		Title:       "Get Cloud Password Status",
		Description: "Check whether the linked account has a cloud password, and its hint. In the first 24 hours after linking MAX always reports none.",
		Method:      MethodGetAuthorizationPasswordStatus,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSetAuthorizationPassword,
		Title:       "Set Cloud Password",
		Description: "Set a cloud password on an account that has none. MAX refuses it in the first 24 hours after linking. All other sessions of the account are logged out. Confirm with the user first.",
		Method:      MethodSetAuthorizationPassword,
		Destructive: true,
		Args: []gw.Arg{
			gw.Str("password", "password", "New password, 6 to 64 characters").Required(),
			gw.Str("hint", "hint", "Password hint, up to 30 characters"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolEditAuthorizationPassword,
		Title:       "Change Cloud Password",
		Description: "Change the account's cloud password. All other sessions of the account are logged out. Confirm with the user first.",
		Method:      MethodEditAuthorizationPassword,
		Destructive: true,
		Args: []gw.Arg{
			gw.Str("old_password", "oldPassword", "Current password").Required(),
			gw.Str("new_password", "newPassword", "New password, 6 to 64 characters").Required(),
			gw.Str("hint", "hint", "New hint, up to 30 characters; an empty string removes it, absent keeps it"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteAuthorizationPassword,
		Title:       "Remove Cloud Password",
		Description: "Remove the account's cloud password. Confirm with the user first.",
		Method:      MethodDeleteAuthorizationPassword,
		Destructive: true,
		Args: []gw.Arg{
			gw.Str("password", "password", "Current password").Required(),
		},
	})
}

func registerAccountAdminTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolUpdateProfile,
		Title:       "Update Profile",
		Description: "Change the account's name or \"About me\" text; pass only what changes. MAX refuses names changed too often.",
		Method:      MethodSetAccountSettings,
		Destructive: true,
		AtLeastOne:  true,
		Args: []gw.Arg{
			gw.Str("first_name", "firstName", "First name, 1 to 59 characters"),
			gw.Str("last_name", "lastName", "Last name, up to 59 characters; an empty string removes it"),
			gw.Str("description", "description", "About me, up to 400 characters; an empty string removes it"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolReboot,
		Title:       "Reboot Instance",
		Description: "Restart the instance. Also lifts a shadow suspension.",
		Method:      MethodReboot,
		Destructive: true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLogout,
		Title:       "Log Out",
		Description: "Unlink the MAX account from the instance. Linking it again needs a new QR scan. Confirm with the user first.",
		Method:      MethodLogout,
		Destructive: true,
	})

	s.RegisterUpload(gw.ToolSpec{
		Name:        ToolSetProfilePicture,
		Title:       "Set Profile Picture",
		Description: "Replace the account's profile picture with a JPEG image. At most one change per 10 seconds.",
		Method:      MethodSetProfilePicture,
		Destructive: true,
		Args:        []gw.Arg{gw.Base64("file_base64", "JPEG image encoded as base64").Required()},
	}, "file_base64", "", "avatar.jpg")
}

func registerSendingTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:  ToolSendMessage,
		Title: "Send Message",
		Description: "Send a text message of up to 4000 characters. Formatting: *bold*, _italic_, ~strikethrough~, ^underline^, `monospace`, ```code```, > quote. " +
			"Returns idMessage once queued; delivery is reported later.",
		Method:      MethodSendMessage,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Str("message", "message", "Message text, up to 4000 characters").Required(),
			quotedArg(),
			typingArg(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendFile,
		Title:       "Send File by URL",
		Description: "Send an image, video, audio file or document from a public URL, up to 100 MB. The file name's extension sets how it is sent; audio without a caption arrives as a voice message.",
		Method:      MethodSendFileByURL,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Str("url", "urlFile", "Direct public http(s) URL of the file").Required(),
			gw.Str("file_name", "fileName", "File name with extension, for example invoice.pdf").Required(),
			gw.Str("caption", "caption", "Caption, up to 4000 characters"),
			quotedArg(),
		},
	})

	s.RegisterUpload(gw.ToolSpec{
		Name:        ToolSendFileByUpload,
		Title:       "Send File",
		Description: "Send a file from base64 contents, no public URL needed; audio without a caption arrives as a voice message. Returns idMessage and urlFile, a link to the file kept for 15 days.",
		Method:      MethodSendFileByUpload,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Base64("file_base64", "File contents encoded as base64").Required(),
			gw.Str("file_name", "fileName", "File name with extension, for example photo.jpg").Required(),
			gw.Str("caption", "caption", "Caption, up to 4000 characters"),
			quotedArg(),
		},
	}, "file_base64", "file_name", "file")

	s.AddTool(
		mcp.NewTool(ToolUploadFile,
			mcp.WithDescription("Store a file from base64 contents in GREEN-API storage and return urlFile, a link kept for 15 days. Send it to several chats with "+ToolSendFile+"."),
			s.InstanceArg(),
			mcp.WithString("file_base64", mcp.Required(), mcp.Description("File contents encoded as base64")),
			mcp.WithString("file_name", mcp.Required(), mcp.Description("File name with extension, for example price.pdf")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := s.ResolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			name, _ := req.GetArguments()["file_name"].(string)
			if strings.TrimSpace(name) == "" {
				return mcp.NewToolResultError("file_name is required"), nil
			}
			encoded, _ := req.GetArguments()["file_base64"].(string)
			data, err := gw.DecodeBase64(encoded)
			if err != nil {
				return mcp.NewToolResultError("file_base64: " + err.Error()), nil
			}
			raw, err := s.Client().StoreFile(ctx, instanceID, name, data)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(string(raw)), nil
		},
		gw.ChangingTool("Upload File", false),
	)

	s.Register(gw.ToolSpec{
		Name:        ToolSendLocation,
		Title:       "Send Location",
		Description: "Send a location pin.",
		Method:      MethodSendLocation,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Num("latitude", "latitude", "Latitude, -90 to 90").Required().Between(-90, 90),
			gw.Num("longitude", "longitude", "Longitude, -180 to 180").Required().Between(-180, 180),
			quotedArg(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendContact,
		Title:       "Send Contact",
		Description: "Share a MAX contact card. The contact must be in the account's contacts (see " + ToolGetContacts + ").",
		Method:      MethodSendContact,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Str("contact_chat_id", "", "Chat ID of the contact to share").Required(),
			quotedArg(),
		},
		Build: buildContact,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendPoll,
		Title:       "Send Poll",
		Description: "Send a poll.",
		Method:      MethodSendPoll,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Str("question", "message", "Poll question, up to 200 characters").Required(),
			gw.Strings("options", "", "1 to 12 distinct answer options, each up to 100 characters").Required(),
			gw.Bool("allow_to_change_answer", "allowToChangeAnswer", "Let people change their vote, true by default"),
			quotedArg(),
		},
		Build: buildPoll,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolForwardMessages,
		Title:       "Forward Messages",
		Description: "Forward messages from one chat to another. The messages must be known to the instance (see " + ToolGetMessage + "); forwarding one attachment of an album forwards the whole album. Returns the new message IDs.",
		Method:      MethodForwardMessages,
		Destructive: true,
		Args: []gw.Arg{
			gw.Str("chat_id", "chatId", "Chat ID to forward to. "+sendChatIDHint).Required(),
			gw.Str("from_chat_id", "chatIdFrom", "Chat ID the messages come from").Required(),
			gw.Strings("message_ids", "messages", "IDs of the messages to forward").Required(),
		},
	})
}

func registerReceivingTools(s *gw.Server) {
	s.AddTool(
		mcp.NewTool(ToolReceiveNotification,
			mcp.WithDescription("Take one pending notification from the queue: incoming messages, sent-message statuses, calls, state changes. Returns notification null when the queue is empty. "+
				"Acknowledge each one with "+ToolDeleteNotification+" using its receiptId, otherwise it comes back. Notifications wait up to 24 hours. Works only while the webhook URL is empty."),
			s.InstanceArg(),
			mcp.WithNumber("receive_timeout", mcp.Description("Seconds to wait for a notification, 5 to 60, default 5"), mcp.Min(5), mcp.Max(60), gw.IntegerType),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := s.ResolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			timeout := gw.CountArg(req.GetArguments(), "receive_timeout", 0, 60)
			if timeout > 0 && timeout < 5 {
				timeout = 5
			}
			n, err := s.Client().NextNotification(ctx, instanceID, timeout)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if n == nil {
				return mcp.NewToolResultText(`{"notification": null}`), nil
			}
			body, err := gw.RemoveKeys(n.Body, gw.ThumbnailKeys...)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return gw.JSONResult(map[string]any{"receiptId": n.ReceiptID, "body": body})
		},
		gw.ReadOnlyTool("Receive Notification"),
	)

	s.AddTool(
		mcp.NewTool(ToolDeleteNotification,
			mcp.WithDescription("Acknowledge a notification and remove it from the queue."),
			s.InstanceArg(),
			mcp.WithNumber("receipt_id", mcp.Required(), mcp.Description("receiptId from "+ToolReceiveNotification), gw.IntegerType),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := s.ResolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			receiptID, err := gw.ToInt(req.GetArguments()["receipt_id"])
			if err != nil || receiptID <= 0 {
				return mcp.NewToolResultError("receipt_id must be a positive integer"), nil
			}
			if err := s.Client().AckNotification(ctx, instanceID, int(receiptID)); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(`{"deleted": true}`), nil
		},
		gw.ChangingTool("Delete Notification", true),
	)

	s.Register(gw.ToolSpec{
		Name:        ToolDownloadFile,
		Title:       "Download File",
		Description: "Get a download link for the file of a received or sent message. Files are kept for 15 days. Images up to 2 MB also come back as the image itself, at full size.",
		Method:      MethodDownloadFile,
		ReadOnly:    true,
		AttachImage: true,
		Args:        []gw.Arg{chatArg(), messageIDArg()},
	})
}

func registerJournalTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolGetChatHistory,
		Title:       "Get Chat History",
		Description: "Get the latest messages of a chat, newest first. MAX keeps at most 5000 messages or 3 months. Keep count small.",
		Method:      MethodGetChatHistory,
		ReadOnly:    true,
		Args: []gw.Arg{
			chatArg(),
			gw.Int("count", "count", "Number of messages, 1 to 100, default 50").Between(1, 100).Default(50),
		},
		Filter: gw.Dropping(gw.ThumbnailKeys...),
		Empty:  `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetMessage,
		Title:       "Get Message",
		Description: "Get one message of a chat by its ID.",
		Method:      MethodGetMessage,
		ReadOnly:    true,
		Args:        []gw.Arg{chatArg(), messageIDArg()},
		Filter:      gw.Dropping(gw.ThumbnailKeys...),
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLastIncomingMessages,
		Title:       "Get Recent Incoming Messages",
		Description: "Get incoming messages of all chats from the last N minutes.",
		Method:      MethodLastIncomingMessages,
		ReadOnly:    true,
		Args:        []gw.Arg{minutesArg()},
		Filter:      gw.Dropping(gw.ThumbnailKeys...),
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLastOutgoingMessages,
		Title:       "Get Recent Outgoing Messages",
		Description: "Get outgoing messages of all chats from the last N minutes with their status: sent, delivered, read or suspended.",
		Method:      MethodLastOutgoingMessages,
		ReadOnly:    true,
		Args:        []gw.Arg{minutesArg()},
		Filter:      gw.Dropping(gw.ThumbnailKeys...),
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLastIncomingCalls,
		Title:       "Get Recent Incoming Calls",
		Description: "Get incoming calls from the last N minutes: chat, duration, video or not, status (offer, pickUp, hungUp, declined). The server cannot place or answer calls.",
		Method:      MethodLastIncomingCalls,
		ReadOnly:    true,
		Args:        []gw.Arg{minutesArg()},
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLastOutgoingCalls,
		Title:       "Get Recent Outgoing Calls",
		Description: "Get outgoing calls made from the MAX apps in the last N minutes: chat, duration, video or not, status (pickUp, hungUp, invalid).",
		Method:      MethodLastOutgoingCalls,
		ReadOnly:    true,
		Args:        []gw.Arg{minutesArg()},
		Empty:       `[]`,
	})
}

func minutesArg() gw.Arg {
	return gw.Int("minutes", "minutes", "Time window in minutes, 1 to 1440, default 60").Between(1, 1440).Default(60).InQuery()
}

func registerQueueTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolGetMessagesCount,
		Title:       "Count Queued Messages",
		Description: "Count the messages waiting in the outgoing queue. Updated every 10 seconds.",
		Method:      MethodGetMessagesCount,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolShowMessagesQueue,
		Title:       "Show Messages Queue",
		Description: "List the messages waiting in the outgoing queue (first 500).",
		Method:      MethodShowMessagesQueue,
		ReadOnly:    true,
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolClearMessagesQueue,
		Title:       "Clear Messages Queue",
		Description: "Drop every message waiting in the outgoing queue. They will not be sent.",
		Method:      MethodClearMessagesQueue,
		Destructive: true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetWebhooksCount,
		Title:       "Count Queued Notifications",
		Description: "Count the notifications waiting to be delivered. Updated every 10 seconds.",
		Method:      MethodGetWebhooksCount,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolClearWebhooksQueue,
		Title:       "Clear Notifications Queue",
		Description: "Drop every notification waiting to be delivered. They cannot be received afterwards. Allowed once a minute.",
		Method:      MethodClearWebhooksQueue,
		Destructive: true,
	})
}

func registerGroupTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolCreateGroup,
		Title:       "Create Group",
		Description: "Create a group with the given people. Returns its chat ID and invite link. Create at most one group every few minutes: MAX bans fast group creation.",
		Method:      MethodCreateGroup,
		Args: []gw.Arg{
			gw.Str("group_name", "groupName", "Group name, up to 100 characters").Required(),
			gw.Strings("chat_ids", "chatIds", "Chat IDs of the people to add (people only, no groups)").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolUpdateGroupName,
		Title:       "Rename Group",
		Description: "Change a group's name. Needs admin rights.",
		Method:      MethodUpdateGroupName,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			gw.Str("group_name", "groupName", "New name, up to 100 characters").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetGroupData,
		Title:       "Get Group Info",
		Description: "Get a group or channel: name, description, owner, size, avatar, invite link, member permissions and the members with their chat IDs and admin flags.",
		Method:      MethodGetGroupData,
		ReadOnly:    true,
		Args:        []gw.Arg{chatArg()},
	})

	settingsArgs := []gw.Arg{chatArg()}
	for _, g := range groupSettings {
		settingsArgs = append(settingsArgs, gw.Bool(g.arg, g.field, g.desc))
	}
	s.Register(gw.ToolSpec{
		Name:        ToolUpdateGroupSettings,
		Title:       "Update Group Permissions",
		Description: "Change what members of a group may do; pass only what changes. Needs admin rights.",
		Method:      MethodUpdateGroupSettings,
		Destructive: true,
		AtLeastOne:  true,
		Args:        settingsArgs,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolAddGroupParticipant,
		Title:       "Add Group Member",
		Description: "Add a person to a group. Needs admin rights; adding works best when the person is in the account's contacts.",
		Method:      MethodAddGroupParticipant,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolRemoveGroupParticipant,
		Title:       "Remove Group Member",
		Description: "Remove a person from a group. Needs admin rights.",
		Method:      MethodRemoveGroupParticipant,
		Destructive: true,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSetGroupAdmin,
		Title:       "Make Group Admin",
		Description: "Make a member an admin of a group.",
		Method:      MethodSetGroupAdmin,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolRemoveGroupAdmin,
		Title:       "Remove Group Admin",
		Description: "Take admin rights away from a group member.",
		Method:      MethodRemoveAdmin,
		Destructive: true,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.RegisterUpload(gw.ToolSpec{
		Name:        ToolSetGroupPicture,
		Title:       "Set Group Picture",
		Description: "Replace a group's picture with a JPEG image. Needs admin rights.",
		Method:      MethodSetGroupPicture,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			gw.Base64("file_base64", "JPEG image encoded as base64").Required(),
		},
	}, "file_base64", "", "group.jpg")

	s.Register(gw.ToolSpec{
		Name:        ToolLeaveGroup,
		Title:       "Leave Group",
		Description: "Leave a group. Coming back needs an invitation. Confirm with the user first.",
		Method:      MethodLeaveGroup,
		Destructive: true,
		Args:        []gw.Arg{chatArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolReadChat,
		Title:       "Mark Chat Read",
		Description: "Mark the messages of a chat as read: all of them, or one message and everything before it. Needs incoming notifications turned on in the settings.",
		Method:      MethodReadChat,
		Args: []gw.Arg{
			chatArg(),
			gw.Str("id_message", "idMessage", "Mark this message and all earlier ones; leave out to mark the whole chat"),
		},
	})
}

func participantArg() gw.Arg {
	return gw.Str("participant_chat_id", "participantChatId", "Chat ID of the person").Required()
}

func registerServiceTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:  ToolCheckAccount,
		Title: "Find MAX Account",
		Description: "Find the MAX account of a phone number and get its chat ID. Use it before messaging someone new. Only Russian (7…) and Belarusian (375…) numbers can be checked. " +
			"Checks are limited (100 a month on the free plan) and frequent checks of unknown numbers can get the account restricted by MAX for a few hours.",
		Method:   MethodCheckAccount,
		ReadOnly: true,
		Args: []gw.Arg{
			gw.Phone("phone_number", "phoneNumber", "Phone number in international format, 11 or 12 digits, for example 79876543210").Required(),
			gw.Bool("force", "force", "Ask MAX instead of the cache"),
			gw.Bool("safe_check", "safeCheck", "Use only the cache and never ask MAX; overrides force"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetChats,
		Title:       "List Chats",
		Description: "List the account's chats, most recently active first, with chat ID, name, type (user, group, channel, bot), phone number (0 when hidden) and unread count.",
		Method:      MethodGetChats,
		ReadOnly:    true,
		Args: []gw.Arg{
			gw.Int("count", "count", "Number of chats, 1 to 500, default 50").Between(1, 500).Default(50).InQuery(),
		},
		Filter: gw.ListWithoutThumbnails("count", 50, 500),
		Empty:  `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetContacts,
		Title:       "List Contacts",
		Description: "List the account's MAX contacts with chat ID, names and phone number (0 when hidden).",
		Method:      MethodGetContacts,
		ReadOnly:    true,
		Args: []gw.Arg{
			gw.Int("count", "count", "Number of contacts, 1 to 500, default 50").Between(1, 500).Default(50).InQuery(),
		},
		Filter: gw.LimitedBy("count", 50, 500),
		Empty:  `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetContactInfo,
		Title:       "Get Contact Info",
		Description: "Get details of one person: MAX profile name, contact name, chat type, phone number (when visible), avatar and last seen time. Not for groups: use " + ToolGetGroupData + ".",
		Method:      MethodGetContactInfo,
		ReadOnly:    true,
		Args:        []gw.Arg{chatArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetAvatar,
		Title:       "Get Avatar",
		Description: "Get the avatar URL of a person or group; empty when there is none or privacy hides it. Pass the account's own chat ID for its own avatar.",
		Method:      MethodGetAvatar,
		ReadOnly:    true,
		Args:        []gw.Arg{chatArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolEditMessage,
		Title:       "Edit Message",
		Description: "Change the text of a text message the account sent, within 24 hours. Always pass the original message ID, also for later edits.",
		Method:      MethodEditMessage,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			messageIDArg(),
			gw.Str("message", "message", "New text, up to 4000 characters").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteMessage,
		Title:       "Delete Message",
		Description: "Delete a message the account sent. Deleted for everyone unless only_for_me is set. Confirm with the user first.",
		Method:      MethodDeleteMessage,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			messageIDArg(),
			gw.Bool("only_for_me", "onlySenderDelete", "Delete only on this account's side"),
		},
		Empty: `{"deleted": true}`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendTyping,
		Title:       "Show Typing",
		Description: "Show a typing (or recording, sending a file) status in a chat. MAX shows it for at least 6 seconds.",
		Method:      MethodSendTyping,
		Args: []gw.Arg{
			chatArg(),
			gw.Int("typing_time", "typingTime", "Duration in milliseconds, 1000 to 20000").Required().Between(1000, 20000),
			gw.Str("typing_type", "typingType", "What the status shows, text by default").OneOf(typingTypes...),
		},
		Empty: doneResult,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendReaction,
		Title:       "Send Reaction",
		Description: "React to a message with an emoji. Which emoji a chat allows: " + ToolGetAllowedReactions + ".",
		Method:      MethodSendReaction,
		Args: []gw.Arg{
			chatArg(),
			messageIDArg(),
			gw.Str("reaction", "reaction", "Emoji, for example 👍").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetAllowedReactions,
		Title:       "Get Allowed Reactions",
		Description: "List the reaction emoji a chat allows, or every reaction MAX supports when chat_id is absent.",
		Method:      MethodGetAllowedReactions,
		ReadOnly:    true,
		Args:        []gw.Arg{gw.Str("chat_id", "chatId", chatIDHint)},
	})
}

func registerContactTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolAddContact,
		Title:       "Add Contact",
		Description: "Add a person to the account's MAX contacts.",
		Method:      MethodAddContact,
		Args:        contactArgs(),
	})

	s.Register(gw.ToolSpec{
		Name:        ToolEditContact,
		Title:       "Edit Contact",
		Description: "Rename a person in the account's MAX contacts.",
		Method:      MethodEditContact,
		Destructive: true,
		Args:        contactArgs(),
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteContact,
		Title:       "Delete Contact",
		Description: "Remove a person from the account's MAX contacts. The chat stays.",
		Method:      MethodDeleteContact,
		Destructive: true,
		Args:        []gw.Arg{sendChatArg()},
	})
}

func registerPartnerTools(s *gw.Server) {
	s.RegisterPartner(gw.ToolSpec{
		Name:        ToolGetInstances,
		Title:       "List Partner Instances",
		Description: "List every instance of a GREEN-API partner account (Partner API) with its ID, name, type, tariff, expiry and API token.",
		Method:      MethodPartnerGetInstances,
		ReadOnly:    true,
		Args:        []gw.Arg{gw.PartnerTokenArg()},
	})

	s.RegisterPartner(gw.ToolSpec{
		Name:        ToolCreateInstance,
		Title:       "Create Partner Instance",
		Description: "Create a new instance on a GREEN-API partner account (Partner API), billed to the partner. Returns its idInstance, apiTokenInstance, apiUrl and mediaUrl. Settings are optional.",
		Method:      MethodPartnerCreateInstance,
		Args:        append([]gw.Arg{gw.PartnerTokenArg(), gw.Str("name", "name", "Instance name")}, settingsArgs()...),
	})

	s.RegisterPartner(gw.ToolSpec{
		Name:        ToolDeleteInstance,
		Title:       "Delete Partner Instance",
		Description: "Delete an instance of a GREEN-API partner account (Partner API). The linked MAX session stays active: call " + ToolLogout + " on the instance first. Confirm with the user first.",
		Method:      MethodPartnerDeleteInstanceAccount,
		Destructive: true,
		Args: []gw.Arg{
			gw.PartnerTokenArg(),
			gw.Int("id_instance", "idInstance", "ID of the instance to delete").Required(),
		},
	})
}

func contactArgs() []gw.Arg {
	return []gw.Arg{
		sendChatArg(),
		gw.Str("first_name", "firstName", "First name").Required(),
		gw.Str("last_name", "lastName", "Last name"),
	}
}

func buildContact(args map[string]any) (any, error) {
	body := map[string]any{"chatId": args["chat_id"], "contact": map[string]any{"chatId": args["contact_chat_id"]}}
	if v, ok := args["quoted_message_id"].(string); ok && v != "" {
		body["quotedMessageId"] = v
	}
	return body, nil
}

func buildPoll(args map[string]any) (any, error) {
	if q, _ := args["question"].(string); len([]rune(q)) > 200 {
		return nil, errors.New("question must have at most 200 characters")
	}
	list, _ := args["options"].([]any)
	if len(list) < 1 || len(list) > 12 {
		return nil, errors.New("options must have 1 to 12 items")
	}
	options := make([]map[string]string, 0, len(list))
	seen := map[string]bool{}
	for _, item := range list {
		name, _ := item.(string)
		if name == "" || len([]rune(name)) > 100 {
			return nil, errors.New("each option must have 1 to 100 characters")
		}
		if seen[name] {
			return nil, fmt.Errorf("option %q appears twice", name)
		}
		seen[name] = true
		options = append(options, map[string]string{"optionName": name})
	}
	body := map[string]any{"chatId": args["chat_id"], "message": args["question"], "options": options}
	for arg, field := range map[string]string{"allow_to_change_answer": "allowToChangeAnswer", "quoted_message_id": "quotedMessageId"} {
		if v, ok := args[arg]; ok && v != nil {
			body[field] = v
		}
	}
	return body, nil
}
