// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package telegram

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
		Description: "Get the instance state: authorized (ready), notAuthorized (link the Telegram account with " + ToolGetQR + ", or " + ToolStartAuthorization + " and " + ToolSendAuthorizationCode + "), pendingPassword (send the 2FA password with " + ToolSendAuthorizationPassword + "), " +
			"starting (wait up to 5 minutes), blocked, or suspended with suspendedType (real: frozen by Telegram; shadow: paused by GREEN-API after a spam rejection, lifts after 24 hours or a reboot) and suspendedUntil. Limited to 1 request per second.",
		Method:   MethodGetStateInstance,
		ReadOnly: true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetSettings,
		Title:       "Get Settings",
		Description: "Get the instance settings: account ID (wid), webhook URL and token, send interval, read marks, online status and which notification types are enabled.",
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
		Description: "Get the linked Telegram account: phone number, @username, avatar URL, own chat ID, state and history sync progress.",
		Method:      MethodGetAccountSettings,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolUpdateAPIToken,
		Title:       "Rotate API Token",
		Description: "Replace the instance's API token with a new one and return it. The old token stops working at once: a session signed in with it must sign in again with the new token, and config files must be updated. Confirm with the user first.",
		Method:      MethodUpdateAPIToken,
		Destructive: true,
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
		gw.YesNo("outgoing_message_webhook", "outgoingMessageWebhook", "Notify about messages sent from the Telegram apps"),
		gw.YesNo("outgoing_api_message_webhook", "outgoingAPIMessageWebhook", "Notify about messages sent through the API"),
		gw.YesNo("incoming_webhook", "incomingWebhook", "Notify about incoming messages and files"),
		gw.YesNo("state_webhook", "stateWebhook", "Notify about instance state changes"),
		gw.YesNo("keep_online_status", "keepOnlineStatus", "Keep the account shown as online"),
		gw.YesNo("edited_message_webhook", "editedMessageWebhook", "Notify about edited messages"),
		gw.YesNo("deleted_message_webhook", "deletedMessageWebhook", "Notify about deleted messages"),
	}
}

func registerAuthorizationTools(s *gw.Server) {
	s.AddTool(
		mcp.NewTool(ToolGetQR,
			mcp.WithDescription("Get a QR code that links a Telegram account to the instance. Show the image to the user: they scan it in Telegram under Settings > Devices > Link Desktop Device. "+
				"The code expires within seconds, so call again for a fresh one. If the account has a 2FA password, the state turns to pendingPassword: then call "+ToolSendAuthorizationPassword+". "+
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
			return gw.QRResult(raw, "Scan this QR code in Telegram: Settings > Devices > Link Desktop Device."), nil
		},
		gw.ReadOnlyTool("Get QR Code"),
	)

	s.Register(gw.ToolSpec{
		Name:  ToolStartAuthorization,
		Title: "Start Phone Login",
		Description: "Start linking a Telegram account by phone number: Telegram sends a login code to the account's Telegram app or by SMS. Then call " + ToolSendAuthorizationCode + " with it. " +
			"The code is valid for 5 minutes and no new code is sent during that time. Telegram may not deliver the code; " + ToolGetQR + " is more reliable.",
		Method: MethodStartAuthorization,
		Args: []gw.Arg{
			gw.Phone("phone_number", "phoneNumber", "Phone number of the Telegram account in international format, for example 79876543210").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendAuthorizationCode,
		Title:       "Send Login Code",
		Description: "Finish a phone login with the code Telegram sent after " + ToolStartAuthorization + ". If the answer's reason is 2fa_required, call " + ToolSendAuthorizationPassword + " or pass password here.",
		Method:      MethodSendAuthorizationCode,
		Args: []gw.Arg{
			gw.Str("code", "code", "Login code from Telegram").Required(),
			gw.Str("password", "password", "The account's 2FA cloud password, when it has one"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendAuthorizationPassword,
		Title:       "Send 2FA Password",
		Description: "Send the account's 2FA cloud password to finish linking when the state is pendingPassword (after a QR scan or a login code).",
		Method:      MethodSendAuthorizationPassword,
		Args: []gw.Arg{
			gw.Str("password", "password", "The account's 2FA cloud password").Required(),
		},
	})
}

func registerAccountAdminTools(s *gw.Server) {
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
		Description: "Unlink the Telegram account from the instance. Linking it again needs a new QR scan or login code. Confirm with the user first.",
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
		Description: "Send a text message of up to 4096 characters. Formatting: *bold*, _italic_, ~strikethrough~, `monospace`, ```code```, > quote. " +
			"Returns idMessage once queued; delivery is reported later.",
		Method:      MethodSendMessage,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Str("message", "message", "Message text, up to 4096 characters").Required(),
			quotedArg(),
			typingArg(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendFile,
		Title:       "Send File by URL",
		Description: "Send an image, video, audio file or document from a public URL, up to 100 MB. The file name's extension sets how it is sent.",
		Method:      MethodSendFileByURL,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Str("url", "urlFile", "Direct public http(s) URL of the file").Required(),
			gw.Str("file_name", "fileName", "File name with extension, for example invoice.pdf").Required(),
			gw.Str("caption", "caption", "Caption, up to 1024 characters"),
			quotedArg(),
		},
	})

	s.RegisterUpload(gw.ToolSpec{
		Name:        ToolSendFileByUpload,
		Title:       "Send File",
		Description: "Send a file from base64 contents, no public URL needed. Returns idMessage and urlFile, a link to the file kept for 24 hours.",
		Method:      MethodSendFileByUpload,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Base64("file_base64", "File contents encoded as base64").Required(),
			gw.Str("file_name", "fileName", "File name with extension, for example photo.jpg").Required(),
			gw.Str("caption", "caption", "Caption, up to 1024 characters"),
			quotedArg(),
		},
	}, "file_base64", "file_name", "file")

	s.AddTool(
		mcp.NewTool(ToolUploadFile,
			mcp.WithDescription("Store a file from base64 contents in GREEN-API storage and return urlFile, a link kept for 24 hours. Send it to several chats with "+ToolSendFile+"."),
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
		Description: "Send a contact card.",
		Method:      MethodSendContact,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Phone("phone_number", "", "Contact's phone number in international format, for example 79876543210").Required(),
			gw.Str("first_name", "", "Contact's first name").Required(),
			gw.Str("last_name", "", "Contact's last name"),
			gw.Str("company", "", "Contact's company"),
			quotedArg(),
		},
		Build: buildContact,
	})

	s.Register(gw.ToolSpec{
		Name:  ToolSendPoll,
		Title: "Send Poll",
		Description: "Send a poll or a quiz to a group, channel or bot chat. Telegram does not deliver polls to private chats with people: they end with status failed. " +
			"Non-anonymous polls cannot be sent to channels.",
		Method:      MethodSendPoll,
		Destructive: true,
		Args: []gw.Arg{
			sendChatArg(),
			gw.Str("question", "message", "Poll question, 1 to 255 characters").Required(),
			gw.Strings("options", "", "2 to 12 distinct answer options, each 1 to 100 characters").Required(),
			gw.Str("type", "type", "regular (default) or quiz, which has one correct answer").OneOf("regular", "quiz"),
			gw.Bool("multiple_answers", "multipleAnswers", "Allow choosing several options, regular polls only"),
			gw.Bool("is_anonymous", "isAnonymous", "Hide who voted, true by default"),
			gw.Int("correct_option_id", "correctOptionId", "Quiz only: 0-based index of the correct option").Between(0, 11),
			quotedArg(),
		},
		Build: buildPoll,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolForwardMessages,
		Title:       "Forward Messages",
		Description: "Forward messages from one chat to another. The messages must be known to the instance (see " + ToolGetMessage + "). Returns the new message IDs.",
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
			mcp.WithDescription("Take one pending notification from the queue: incoming messages, sent-message statuses, state changes. Returns notification null when the queue is empty. "+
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
		Description: "Get a download link for the file of a received or sent message. Files are kept for 24 hours. Images up to 2 MB also come back as the image itself, at full size.",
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
		Description: "Get the latest messages of a chat, newest first. Keep count small.",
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
		Description: "Get outgoing messages of all chats from the last N minutes with their status: delivered, read or suspended.",
		Method:      MethodLastOutgoingMessages,
		ReadOnly:    true,
		Args:        []gw.Arg{minutesArg()},
		Filter:      gw.Dropping(gw.ThumbnailKeys...),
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
		Description: "Drop every notification waiting to be delivered. They cannot be received afterwards.",
		Method:      MethodClearWebhooksQueue,
		Destructive: true,
	})
}

func registerGroupTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolCreateGroup,
		Title:       "Create Group",
		Description: "Create a group with the given people. Returns its chat ID and invite link.",
		Method:      MethodCreateGroup,
		Args: []gw.Arg{
			gw.Str("group_name", "groupName", "Group name, up to 100 characters").Required(),
			gw.Strings("chat_ids", "chatIds", "Chat IDs of the people to add (people only, no groups)").Required(),
			gw.Str("type", "type", "group (default) or supergroup").OneOf("group", "supergroup"),
			gw.Int("auto_delete_days", "messageAutoDeleteTime", "Delete messages automatically after this many days, 1 to 365; 0 or absent keeps them").Between(0, 365),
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
		Description: "Get a group, supergroup or channel: name, description, owner, size, invite link, member permissions and the members with their chat IDs, names and admin flags.",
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
		Description: "Add a person to a group.",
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

	permissions := map[string]any{}
	for _, p := range groupAdminPermissions {
		permissions[p] = map[string]any{"type": "boolean"}
	}
	s.Register(gw.ToolSpec{
		Name:        ToolSetGroupAdmin,
		Title:       "Make Group Admin",
		Description: "Make a member an admin of a group, optionally with specific Telegram admin rights.",
		Method:      MethodSetGroupAdmin,
		Args: []gw.Arg{
			chatArg(),
			participantArg(),
			gw.Object("permissions", "permissions", "Admin rights to grant, each true or false; Telegram defaults apply when absent", permissions),
		},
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
		Description: "Mark all messages of a chat as read. Needs incoming notifications turned on in the settings.",
		Method:      MethodReadChat,
		Args:        []gw.Arg{chatArg()},
	})
}

func participantArg() gw.Arg {
	return gw.Str("participant_chat_id", "participantChatId", "Chat ID of the person").Required()
}

func registerServiceTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:  ToolCheckAccount,
		Title: "Find Telegram Account",
		Description: "Find the Telegram account of a phone number or @username: whether it exists, its chat ID, @username and phone number. Use it before messaging someone new. Pass exactly one of phone_number and username. " +
			"Checks are limited (100 a month on the free plan) and frequent checks of unknown numbers can get the account restricted by Telegram.",
		Method:   MethodCheckAccount,
		ReadOnly: true,
		Args: []gw.Arg{
			gw.Phone("phone_number", "phoneNumber", "Phone number in international format, for example 79876543210"),
			gw.Str("username", "username", "Telegram @username"),
			gw.Bool("force", "force", "Ask Telegram instead of the cache"),
			gw.Bool("safe_check", "safeCheck", "Use only the cache and never ask Telegram; overrides force"),
		},
		Build: buildCheckAccount,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetChats,
		Title:       "List Chats",
		Description: "List the account's chats, most recently active first, with chat ID, name, type (user, group, supergroup, channel, bot), @username and phone number (0 when hidden).",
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
		Description: "List the account's Telegram contacts with chat ID, names, @username and phone number (0 when hidden).",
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
		Description: "Get details of one person: name, contact name, @username, phone number (when visible), avatar, last seen time, bio and premium, verified or scam marks. Not for groups: use " + ToolGetGroupData + ".",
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
		Description: "Change the text of a text message the account sent, usually within 48 hours.",
		Method:      MethodEditMessage,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			messageIDArg(),
			gw.Str("message", "message", "New text, up to 4096 characters").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteMessage,
		Title:       "Delete Message",
		Description: "Delete a message the account sent (in groups where the account is admin, also others' messages). Deleted for everyone unless only_for_me is set. Confirm with the user first.",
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
		Description: "Show a typing (or recording, uploading, choosing) status in a chat for a while.",
		Method:      MethodSendTyping,
		Args: []gw.Arg{
			chatArg(),
			gw.Int("typing_time", "typingTime", "Duration in milliseconds, 1000 to 20000").Required().Between(1000, 20000),
			gw.Str("typing_type", "typingType", "What the status shows, text by default").OneOf(typingTypes...),
		},
		Empty: doneResult,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolArchiveChat,
		Title:       "Archive Chat",
		Description: "Move a chat to the archive. The chat needs at least one incoming message.",
		Method:      MethodArchiveChat,
		Args:        []gw.Arg{chatArg()},
		Empty:       doneResult,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolUnarchiveChat,
		Title:       "Unarchive Chat",
		Description: "Move a chat out of the archive.",
		Method:      MethodUnarchiveChat,
		Args:        []gw.Arg{chatArg()},
		Empty:       doneResult,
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
		Description: "List the reaction emoji a chat allows, or every reaction Telegram supports when chat_id is absent.",
		Method:      MethodGetAllowedReactions,
		ReadOnly:    true,
		Args:        []gw.Arg{gw.Str("chat_id", "chatId", chatIDHint)},
	})
}

func registerContactTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolAddContact,
		Title:       "Add Contact",
		Description: "Add a person to the account's Telegram contacts.",
		Method:      MethodAddContact,
		Args:        contactArgs(),
	})

	s.Register(gw.ToolSpec{
		Name:        ToolEditContact,
		Title:       "Edit Contact",
		Description: "Rename a person in the account's Telegram contacts.",
		Method:      MethodEditContact,
		Destructive: true,
		Args:        contactArgs(),
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteContact,
		Title:       "Delete Contact",
		Description: "Remove a person from the account's Telegram contacts. The chat stays.",
		Method:      MethodDeleteContact,
		Destructive: true,
		Args:        []gw.Arg{sendChatArg()},
	})
}

func registerPartnerTools(s *gw.Server) {
	s.RegisterPartner(gw.ToolSpec{
		Name:        ToolGetInstances,
		Title:       "List Partner Instances",
		Description: "List every instance of a GREEN-API partner account (Partner API) with its ID, name, type, tariff, expiry, API URL, media URL and API token.",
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
		AtLeastOne:  false,
	})

	s.RegisterPartner(gw.ToolSpec{
		Name:        ToolDeleteInstance,
		Title:       "Delete Partner Instance",
		Description: "Delete an instance of a GREEN-API partner account (Partner API). The linked Telegram session stays active: call " + ToolLogout + " on the instance first. Confirm with the user first.",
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
	phone, err := gw.PhoneNumber(args["phone_number"])
	if err != nil {
		return nil, fmt.Errorf("phone_number: %w", err)
	}
	contact := map[string]any{"phoneContact": phone, "firstName": args["first_name"]}
	for arg, field := range map[string]string{"last_name": "lastName", "company": "company"} {
		if v, ok := args[arg].(string); ok && v != "" {
			contact[field] = v
		}
	}
	body := map[string]any{"chatId": args["chat_id"], "contact": contact}
	if v, ok := args["quoted_message_id"].(string); ok && v != "" {
		body["quotedMessageId"] = v
	}
	return body, nil
}

func buildPoll(args map[string]any) (any, error) {
	list, _ := args["options"].([]any)
	if len(list) < 2 || len(list) > 12 {
		return nil, errors.New("options must have 2 to 12 items")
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
	for arg, field := range map[string]string{"type": "type", "multiple_answers": "multipleAnswers", "is_anonymous": "isAnonymous", "quoted_message_id": "quotedMessageId"} {
		if v, ok := args[arg]; ok && v != nil {
			body[field] = v
		}
	}
	if args["type"] == "quiz" {
		correct, err := gw.ToInt(args["correct_option_id"])
		if err != nil {
			return nil, errors.New("correct_option_id is required for a quiz")
		}
		if correct < 0 || int(correct) >= len(options) {
			return nil, errors.New("correct_option_id must be the index of one of the options")
		}
		body["correctOptionId"] = correct
	}
	return body, nil
}

func buildCheckAccount(args map[string]any) (any, error) {
	username, _ := args["username"].(string)
	_, hasPhone := args["phone_number"]
	switch {
	case hasPhone && username != "":
		return nil, errors.New("pass either phone_number or username, not both")
	case hasPhone:
		phone, err := gw.PhoneNumber(args["phone_number"])
		if err != nil {
			return nil, fmt.Errorf("phone_number: %w", err)
		}
		return map[string]any{"phoneNumber": phone}, nil
	case username != "":
		if username[0] != '@' {
			username = "@" + username
		}
		return map[string]any{"username": username}, nil
	}
	return nil, errors.New("phone_number or username is required")
}
