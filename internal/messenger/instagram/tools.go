// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instagram

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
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
	registerPostTools(s)
	registerCommentTools(s)
	registerPartnerTools(s)
}

func chatArg() gw.Arg    { return gw.Str("chat_id", "chatId", chatIDHint).Required() }
func accountArg() gw.Arg { return gw.Str("chat_id", "chatId", accountIDHint).Required() }
func messageIDArg() gw.Arg {
	return gw.Str("id_message", "idMessage", messageIDHint).Required()
}
func quotedArg() gw.Arg  { return gw.Str("quoted_message_id", "quotedMessageId", quotedHint) }
func postArg() gw.Arg    { return gw.Str("post_id", "postId", postIDHint).Required() }
func commentArg() gw.Arg { return gw.Str("comment_id", "commentId", commentIDHint).Required() }
func participantArg() gw.Arg {
	return gw.Str("participant_chat_id", "participantChatId", "The person. "+accountIDHint).Required()
}

func countArg(fallback, upper int) gw.Arg {
	return gw.Int("count", "", "Number of items to return, 1 to "+strconv.Itoa(upper)+", default "+strconv.Itoa(fallback)).Between(1, float64(upper))
}

func registerAccountTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:  ToolGetState,
		Title: "Get Account State",
		Description: "Get the instance state: authorized (ready), notAuthorized (sign in with " + ToolLogin + "), starting (wait up to 5 minutes; reboot if it lasts longer), " +
			"or suspended (Instagram suspended the account: the user disputes it in the Instagram app). Limited to 1 request per second.",
		Method:   MethodGetStateInstance,
		ReadOnly: true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetStateHistory,
		Title:       "Get State History",
		Description: "Get the instance's state changes, newest first, at most 100: the state, the account's @username at the time and a UNIX timestamp.",
		Method:      MethodGetStateInstanceHistory,
		ReadOnly:    true,
		Empty:       `[]`,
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
		Description: "Update instance settings; pass only what changes. They apply within 5 minutes. " +
			ToolReceiveNotification + " works only while webhook_url is empty.",
		Method:      MethodSetSettings,
		Destructive: true,
		AtLeastOne:  true,
		Args:        settingsArgs(),
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetAccountInfo,
		Title:       "Get Account Info",
		Description: "Get the signed-in Instagram account: its numeric ID, @username, avatar URL, state and chat history sync progress (0 to 100).",
		Method:      MethodGetAccountSettings,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:  ToolLogin,
		Title: "Sign In to Instagram",
		Description: "Sign the instance in to an Instagram account with its login and password. Use it only when the user asks to sign in and gives the password for this. " +
			"The answer's type: authorized or alreadyLogged (done); confirmFromDevice (the user taps Yes in the Instagram app where the account is open, then call again with the same data); " +
			"twoFactorRequired (ask for the code message names, then call " + ToolSendAuthorizationCode + "); passkeyRequired (not possible through the API: turn the passkey off in Instagram or sign in with the browser extension); " +
			"timeout, rejected or error (see message). Never repeat a login after rejected, timeout or a 429: repeated attempts get the account blocked, and Instagram answers a wrong password and an unfamiliar sign-in location the same way.",
		Method: MethodLogin,
		Args: []gw.Arg{
			gw.Str("login", "login", "The account's username (with or without @), phone number with country code, or email").Required(),
			gw.Str("password", "password", "The account's password").Required(),
			gw.Str("verification_type", "verificationType", "How to confirm the login if Instagram asks: confirm_from_device (tap Yes in the app), phone_number (SMS code), email (emailed code) or otp (authenticator app). Instagram picks when absent").OneOf(verificationTypes...),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendAuthorizationCode,
		Title:       "Send Login Code",
		Description: "Finish a login with the confirmation code Instagram sent after " + ToolLogin + " answered twoFactorRequired. status true means the code was accepted; check " + ToolGetState + ".",
		Method:      MethodSendAuthorizationCode,
		Args: []gw.Arg{
			gw.Str("code", "code", "Confirmation code, up to 20 characters").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:  ToolLogout,
		Title: "Log Out",
		Description: "Sign the instance out of the Instagram account and delete the instance's chats, contacts and messages (the state history stays). " +
			"Signing in again needs " + ToolLogin + " and reloads the history from Instagram. Confirm with the user first.",
		Method:      MethodLogout,
		Destructive: true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolReboot,
		Title:       "Reboot Instance",
		Description: "Restart the instance. A suspended account's state is checked with Instagram again on restart.",
		Method:      MethodReboot,
		Destructive: true,
	})

	s.AddTool(
		mcp.NewTool(ToolSetProfilePicture,
			mcp.WithDescription("Replace the account's profile picture with a JPEG or PNG image (each side at least 320 px), or remove it with remove set to true. Returns the new picture's URL."),
			s.InstanceArg(),
			mcp.WithString("file_base64", mcp.Description("JPEG or PNG image encoded as base64")),
			mcp.WithBoolean("remove", mcp.Description("Remove the profile picture instead of replacing it; pass no file")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := s.ResolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			args := req.GetArguments()
			encoded, _ := args["file_base64"].(string)
			remove, _ := args["remove"].(bool)
			var data []byte
			switch {
			case remove && encoded != "":
				return mcp.NewToolResultError("pass either file_base64 or remove, not both"), nil
			case remove:
			case encoded == "":
				return mcp.NewToolResultError("file_base64 is required; pass remove: true to remove the picture"), nil
			default:
				if data, err = gw.DecodeBase64(encoded); err != nil {
					return mcp.NewToolResultError("file_base64: " + err.Error()), nil
				}
			}
			raw, err := s.Client().Upload(ctx, instanceID, MethodSetProfilePicture, nil, imageName(data), data)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(string(raw)), nil
		},
		gw.ChangingTool("Set Profile Picture", true),
	)
}

func imageName(data []byte) string {
	if len(data) > 0 && http.DetectContentType(data) == "image/png" {
		return "avatar.png"
	}
	return "avatar.jpg"
}

func settingsArgs() []gw.Arg {
	args := append(webhookArgs(),
		gw.YesNo("mark_incoming_messages_read", "markIncomingMessagesReaded", "Mark incoming messages as read when they arrive"),
		gw.YesNo("mark_incoming_messages_read_on_reply", "markIncomingMessagesReadedOnReply", "Mark incoming messages as read when replying through the API; overrides mark_incoming_messages_read"),
	)
	for _, n := range notificationSettings {
		args = append(args, gw.YesNo(n.arg, n.field, n.desc))
	}
	return args
}

func webhookArgs() []gw.Arg {
	return []gw.Arg{
		gw.Str("webhook_url", "webhookUrl", "URL that receives notifications; an empty string turns webhooks off"),
		gw.Str("webhook_url_token", "webhookUrlToken", "Value of the Authorization header sent with every webhook call; an empty string clears it"),
		gw.Int("delay_send_messages_milliseconds", "delaySendMessagesMilliseconds", "Interval between queued messages in milliseconds, 500 to 60000").Between(500, 60000),
	}
}

func registerSendingTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolSendMessage,
		Title:       "Send Message",
		Description: "Send a text message of up to 1000 characters to an Instagram Direct chat. Returns idMessage once queued; delivery is reported later.",
		Method:      MethodSendMessage,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			gw.Str("message", "message", "Message text, up to 1000 characters").Required(),
			quotedArg(),
			gw.Bool("link_preview", "linkPreview", "Show a preview of a link in the text, true by default (ignored on a browser-extension sign-in)"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:  ToolSendFile,
		Title: "Send File by URL",
		Description: "Send an image, a video or a voice message from a public URL. Audio (MP4 or M4A with AAC) is sent as a voice message. " +
			"Instagram Direct cannot send documents. Returns idMessage once queued.",
		Method:      MethodSendFileByURL,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			gw.Str("url", "urlFile", "Direct public http(s) URL of the file").Required(),
			quotedArg(),
			gw.Bool("send_as_voice", "sendAsVoice", "Send as a voice message even if the URL does not look like audio"),
		},
	})

	s.RegisterUpload(gw.ToolSpec{
		Name:  ToolSendFileByUpload,
		Title: "Send File",
		Description: "Send an image, a video or a voice message from base64 contents, no public URL needed. Audio files (MP4 or M4A with AAC) are sent as voice messages; documents cannot be sent. " +
			"Returns idMessage and urlFile, a link to the file kept for 15 days.",
		Method:      MethodSendFileByUpload,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			gw.Base64("file_base64", "File contents encoded as base64").Required(),
			gw.Str("file_name", "", "File name with extension, which sets the type: for example photo.jpg, clip.mp4 or voice.m4a").Required(),
			quotedArg(),
		},
	}, "file_base64", "file_name", "file")

	s.Register(gw.ToolSpec{
		Name:  ToolForwardMessages,
		Title: "Forward Messages",
		Description: "Forward messages from one Direct chat to another. Returns the new message IDs. Polls are not forwarded; " +
			"on a browser-extension sign-in neither are voice messages, stickers, GIFs, stories and locations.",
		Method:      MethodForwardMessages,
		Destructive: true,
		Args: []gw.Arg{
			gw.Str("chat_id", "chatId", "Chat to forward to. "+chatIDHint).Required(),
			gw.Str("from_chat_id", "chatIdFrom", "Chat the messages come from").Required(),
			gw.Strings("message_ids", "messages", "IDs of the messages to forward").Required(),
		},
	})
}

func registerReceivingTools(s *gw.Server) {
	s.AddTool(
		mcp.NewTool(ToolReceiveNotification,
			mcp.WithDescription("Take one pending notification from the queue: incoming messages, sent-message statuses, comments and likes on the account's posts, post and comment results, state changes. "+
				"Returns notification null when the queue is empty. Acknowledge each one with "+ToolDeleteNotification+" using its receiptId, otherwise it comes back. "+
				"Notifications wait up to 24 hours. Works only while the webhook URL is empty."),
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
		Description: "Get a download link for the image, video, voice message or sticker of a message. The link works for 15 days; files over 100 MB are not stored. Images up to 2 MB also come back as the image itself, at full size.",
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
		Args:        []gw.Arg{chatArg(), countArg(50, 500)},
		Filter:      gw.ListWithoutThumbnails("count", 50, 500),
		Empty:       `[]`,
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
		Description: "Get the latest incoming messages of all chats, newest first (the journal keeps 100).",
		Method:      MethodLastIncomingMessages,
		ReadOnly:    true,
		Args:        []gw.Arg{countArg(50, 100)},
		Filter:      gw.ListWithoutThumbnails("count", 50, 100),
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLastOutgoingMessages,
		Title:       "Get Recent Outgoing Messages",
		Description: "Get the latest sent messages of all chats, newest first, with their status (the journal keeps 100).",
		Method:      MethodLastOutgoingMessages,
		ReadOnly:    true,
		Args:        []gw.Arg{countArg(50, 100)},
		Filter:      gw.ListWithoutThumbnails("count", 50, 100),
		Empty:       `[]`,
	})
}

func registerQueueTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolGetMessagesCount,
		Title:       "Count Queued Messages",
		Description: "Count the messages, posts and comments waiting in the outgoing queue. Updated every 10 seconds.",
		Method:      MethodGetMessagesCount,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolShowMessagesQueue,
		Title:       "Show Messages Queue",
		Description: "List what waits in the outgoing queue (first 500): messages, posts, comments, likes and edits.",
		Method:      MethodShowMessagesQueue,
		ReadOnly:    true,
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolClearMessagesQueue,
		Title:       "Clear Messages Queue",
		Description: "Drop everything waiting in the outgoing queue. It will not be sent.",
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
		Name:  ToolCreateGroup,
		Title: "Create Group",
		Description: "Create an Instagram Direct group chat with at least two other people. Accounts that are not found are left out without notice. " +
			"Returns created, the group's chat ID and its invite link.",
		Method: MethodCreateGroup,
		Args: []gw.Arg{
			gw.Str("group_name", "groupName", "Group name, up to 100 characters").Required(),
			gw.Strings("chat_ids", "chatIds", "At least two people: numeric account IDs or @usernames").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolUpdateGroupName,
		Title:       "Rename Group",
		Description: "Change a group chat's name.",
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
		Description: "Get a group chat: name, invite link, whether members may add people, size and the members with @username and admin flag.",
		Method:      MethodGetGroupData,
		ReadOnly:    true,
		Args:        []gw.Arg{chatArg()},
	})

	s.Register(gw.ToolSpec{
		Name:  ToolUpdateGroupSettings,
		Title: "Update Group Settings",
		Description: "Set whether members may add people without an admin's approval, the only group setting Instagram Direct has. " +
			"Nothing changes on a browser-extension sign-in.",
		Method:      MethodUpdateGroupSettings,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			gw.Bool("allow_add_members", "allowParticipantsAddMembers", "true: members add people themselves; false: an admin approves").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolAddGroupParticipant,
		Title:       "Add Group Member",
		Description: "Add a person to a group chat.",
		Method:      MethodAddGroupParticipant,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolRemoveGroupParticipant,
		Title:       "Remove Group Member",
		Description: "Remove a person from a group chat. Needs admin rights. To leave a group, use " + ToolLeaveGroup + ".",
		Method:      MethodRemoveGroupParticipant,
		Destructive: true,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSetGroupAdmin,
		Title:       "Make Group Admin",
		Description: "Make a member an admin of a group chat.",
		Method:      MethodSetGroupAdmin,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolRemoveGroupAdmin,
		Title:       "Remove Group Admin",
		Description: "Take admin rights away from a member of a group chat.",
		Method:      MethodRemoveAdmin,
		Destructive: true,
		Args:        []gw.Arg{chatArg(), participantArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLeaveGroup,
		Title:       "Leave Group",
		Description: "Leave a group chat. Coming back needs someone to add the account again. Confirm with the user first.",
		Method:      MethodLeaveGroup,
		Destructive: true,
		Args:        []gw.Arg{chatArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolReadChat,
		Title:       "Mark Chat Read",
		Description: "Mark a chat as read, up to a message or entirely. setRead false means the chat has no messages or Instagram refused.",
		Method:      MethodReadChat,
		Args: []gw.Arg{
			chatArg(),
			gw.Str("id_message", "idMessage", "Mark read up to and including this message; the whole chat when absent"),
		},
	})
}

func registerServiceTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:  ToolCheckAccount,
		Title: "Find Instagram Account",
		Description: "Check whether an Instagram account exists and get its numeric ID and @username. Pass exactly one of chat_id and username. " +
			"Use it before messaging someone new, then keep to the numeric ID. Limited to 100 checks a month on the free plan.",
		Method:   MethodCheckAccount,
		ReadOnly: true,
		Args: []gw.Arg{
			gw.Str("chat_id", "", "Numeric account ID"),
			gw.Str("username", "", "Instagram username, with or without @"),
		},
		Build: buildCheckAccount,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetChats,
		Title:       "List Chats",
		Description: "List the account's Direct chats with chat ID, name, @username and type (user, bot for Meta AI, group). A very long chat list may be incomplete.",
		Method:      MethodGetChats,
		ReadOnly:    true,
		Args:        []gw.Arg{countArg(50, 1000)},
		Filter:      gw.LimitedBy("count", 50, 1000),
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetContacts,
		Title:       "List Contacts",
		Description: "List the accounts the instance knows from its chats: chat ID, name, @username and type (user or bot).",
		Method:      MethodGetContacts,
		ReadOnly:    true,
		Args:        []gw.Arg{countArg(50, 1000)},
		Filter:      gw.LimitedBy("count", 50, 1000),
		Empty:       `[]`,
	})

	s.Register(gw.ToolSpec{
		Name:  ToolGetContactInfo,
		Title: "Get Profile",
		Description: "Get an Instagram profile: name, @username, avatar, bio, verified and private flags, and follower, following and post counts. " +
			"Limited to 100 a month on the free plan. Not for group chats: use " + ToolGetGroupData + ".",
		Method:   MethodGetContactInfo,
		ReadOnly: true,
		Args:     []gw.Arg{accountArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetAvatar,
		Title:       "Get Avatar",
		Description: "Get the avatar URL of an account; empty when there is none.",
		Method:      MethodGetAvatar,
		ReadOnly:    true,
		Args:        []gw.Arg{accountArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolEditMessage,
		Title:       "Edit Message",
		Description: "Change the text of a text message the account sent, within the time Instagram allows. Returns the ID of the edit.",
		Method:      MethodEditMessage,
		Destructive: true,
		Args: []gw.Arg{
			chatArg(),
			messageIDArg(),
			gw.Str("message", "message", "New text, up to 1000 characters").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteMessage,
		Title:       "Delete Message",
		Description: "Delete a message the account sent, for both sides. Incoming messages cannot be deleted. Confirm with the user first.",
		Method:      MethodDeleteMessage,
		Destructive: true,
		Args:        []gw.Arg{chatArg(), messageIDArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendTyping,
		Title:       "Show Typing",
		Description: "Show the typing indicator in a chat for a moment.",
		Method:      MethodSendTyping,
		Args:        []gw.Arg{chatArg()},
		Empty:       doneResult,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetAllowedReactions,
		Title:       "Get Quick Reactions",
		Description: "List the quick reactions the Instagram app offers. Any single emoji can be sent with " + ToolSendReaction + ".",
		Method:      MethodGetAllowedReactions,
		ReadOnly:    true,
	})

	s.Register(gw.ToolSpec{
		Name:        ToolSendReaction,
		Title:       "Send Reaction",
		Description: "React to a message with a single emoji, or remove the account's reaction with an empty reaction.",
		Method:      MethodSendReaction,
		Args: []gw.Arg{
			chatArg(),
			messageIDArg(),
			gw.Str("reaction", "", "One emoji, for example 👍; an empty string removes the reaction"),
		},
		Build: buildReaction,
	})
}

func registerPostTools(s *gw.Server) {
	publish := func(name, title, desc string, m apimethod.Method, media gw.Arg) {
		s.Register(gw.ToolSpec{
			Name:        name,
			Title:       title,
			Description: desc,
			Method:      m,
			Destructive: true,
			Args: []gw.Arg{
				media,
				gw.Str("caption", "caption", captionHint),
				gw.Bool("disable_comments", "disableComments", "Publish with comments closed"),
			},
		})
	}
	publish(ToolSendPost, "Publish Post",
		"Publish a photo or a video post to the account's public feed from a public URL. A video of 3 to 60 seconds becomes a Reel; longer ones need "+ToolSendReel+". "+
			"Images outside Instagram's aspect ratios are padded, not cropped. Returns postId; failures arrive later as an outgoingPostStatus notification. "+
			"Limited to 10 posts a month on the free plan. Get the user's yes on the media and caption first.",
		MethodSendPostByURL, gw.Str("url", "urlFile", "Direct public http(s) URL of the image or video").Required())
	publish(ToolSendAlbumPost, "Publish Carousel",
		"Publish a carousel of 2 to 10 photos and videos from public URLs to the account's public feed. The first file sets every frame's aspect ratio. "+
			"Returns postId; failures arrive later as an outgoingPostStatus notification. Limited to 10 posts a month on the free plan. Get the user's yes on the media and caption first.",
		MethodSendAlbumPostByURL, gw.Strings("urls", "urlFiles", "2 to 10 direct public http(s) URLs of images or videos, in order").Required())
	publish(ToolSendReel, "Publish Reel",
		"Publish a Reel from a public MP4 video URL: 3 to 180 seconds, aspect ratio 9:16 to 1.91:1 (1080x1920 recommended); the cover is picked automatically. "+
			"Not available on a browser-extension sign-in (422). Returns postId; failures arrive later as an outgoingPostStatus notification. Get the user's yes on the video and caption first.",
		MethodSendReelByURL, gw.Str("url", "urlFile", "Direct public http(s) URL of the MP4 video").Required())

	edit := func(name, title, desc string, m apimethod.Method) {
		s.Register(gw.ToolSpec{
			Name:        name,
			Title:       title,
			Description: desc,
			Method:      m,
			Destructive: true,
			AtLeastOne:  true,
			Args: []gw.Arg{
				postArg(),
				gw.Str("caption", "caption", "New caption, up to 2200 characters"),
				gw.Bool("disable_comments", "disableComments", "true closes comments, false opens them"),
			},
		})
	}
	edit(ToolEditPost, "Edit Post", "Change a post's caption or whether it takes comments; pass only what changes. The media cannot be replaced. For Reels use "+ToolEditReel+".", MethodEditPost)
	edit(ToolEditReel, "Edit Reel", "Change a Reel's caption or whether it takes comments; pass only what changes. The video and cover cannot be replaced.", MethodEditReel)

	s.Register(gw.ToolSpec{
		Name:        ToolDeletePost,
		Title:       "Delete Post",
		Description: "Delete one of the account's posts for good. Confirm with the user first.",
		Method:      MethodDeletePost,
		Destructive: true,
		Args:        []gw.Arg{postArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteReel,
		Title:       "Delete Reel",
		Description: "Delete one of the account's Reels for good. Confirm with the user first.",
		Method:      MethodDeleteReel,
		Destructive: true,
		Args:        []gw.Arg{postArg()},
	})

	s.Register(gw.ToolSpec{
		Name:  ToolGetPostInfo,
		Title: "Get Post",
		Description: "Get a post: type (image, album, video or reel), caption, time, like and comment counts, media links (valid for a limited time), " +
			"the permanent post URL and whether comments are closed. Takes a post ID, short code or link.",
		Method:   MethodGetPostInfo,
		ReadOnly: true,
		Args:     []gw.Arg{postArg()},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolGetUserPosts,
		Title:       "Get Account Posts",
		Description: "Get an account's posts, newest first, one page at a time: while hasNextPage is true, pass cursor from the answer for the next page. Private profiles are refused.",
		Method:      MethodGetUserPosts,
		ReadOnly:    true,
		Args: []gw.Arg{
			accountArg(),
			gw.Int("count", "count", "Posts per page, 1 to 100, default 12").Between(1, 100),
			gw.Str("cursor", "cursor", cursorHint),
		},
	})
}

func registerCommentTools(s *gw.Server) {
	s.Register(gw.ToolSpec{
		Name:        ToolGetComments,
		Title:       "Get Comments",
		Description: "Get a post's comments, newest first, one page at a time (cursor and hasNextPage); with parent_comment_id, the replies to that comment.",
		Method:      MethodGetComments,
		ReadOnly:    true,
		Args: []gw.Arg{
			postArg(),
			gw.Str("parent_comment_id", "parentCommentId", "Get the replies to this comment instead"),
			gw.Int("count", "count", "Comments per page, 1 to 200, default 20").Between(1, 200),
			gw.Str("cursor", "cursor", cursorHint),
		},
	})

	s.Register(gw.ToolSpec{
		Name:  ToolSendComment,
		Title: "Post Comment",
		Description: "Post a public comment under a post, or a reply to a comment with parent_comment_id. Returns commentId. " +
			"Instagram rejects texts it considers offensive. Get the user's yes on the text first.",
		Method:      MethodSendComment,
		Destructive: true,
		Args: []gw.Arg{
			postArg(),
			gw.Str("message", "message", "Comment text, up to 2200 characters").Required(),
			gw.Str("parent_comment_id", "parentCommentId", "Comment to reply to"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolEditComment,
		Title:       "Edit Comment",
		Description: "Change the text of the account's own comment within 15 minutes of posting it. Not available on a browser-extension sign-in (422).",
		Method:      MethodEditComment,
		Destructive: true,
		Args: []gw.Arg{
			postArg(),
			commentArg(),
			gw.Str("message", "message", "New text, up to 2200 characters").Required(),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolLikeComment,
		Title:       "Like Comment",
		Description: "Like a comment, or remove the account's like with like set to false.",
		Method:      MethodSendLikeToComment,
		Args: []gw.Arg{
			postArg(),
			commentArg(),
			gw.Bool("like", "like", "true likes (default), false removes the like"),
		},
	})

	s.Register(gw.ToolSpec{
		Name:        ToolDeleteComment,
		Title:       "Delete Comment",
		Description: "Delete a comment the account wrote, or any comment under the account's own posts. Its replies are deleted with it. Confirm with the user first.",
		Method:      MethodDeleteComment,
		Destructive: true,
		Args:        []gw.Arg{postArg(), commentArg()},
	})
}

func registerPartnerTools(s *gw.Server) {
	s.RegisterPartner(gw.ToolSpec{
		Name:        ToolGetInstances,
		Title:       "List Partner Instances",
		Description: "List every instance of a GREEN-API partner account (Partner API) with its ID, name, messenger type, tariff, expiry and API token.",
		Method:      MethodPartnerGetInstances,
		ReadOnly:    true,
		Args:        []gw.Arg{gw.PartnerTokenArg()},
	})

	createArgs := append([]gw.Arg{gw.PartnerTokenArg(), gw.Str("name", "name", "Instance name")}, webhookArgs()...)
	createArgs = append(createArgs,
		gw.YesNo("mark_incoming_messages_read", "markIncomingMessagesReaded", "Mark incoming messages as read when they arrive"),
		gw.YesNo("mark_incoming_messages_read_on_reply", "markIncomingMessagesReadedOnReply", "Mark incoming messages as read when replying through the API; overrides mark_incoming_messages_read"),
	)
	for _, n := range notificationSettings {
		for _, p := range partnerSettings {
			if n.arg == p {
				createArgs = append(createArgs, gw.YesNo(n.arg, n.field, n.desc))
			}
		}
	}
	s.RegisterPartner(gw.ToolSpec{
		Name:        ToolCreateInstance,
		Title:       "Create Partner Instance",
		Description: "Create a new instance on a GREEN-API partner account (Partner API), billed to the partner. Returns its idInstance, apiTokenInstance, apiUrl, mediaUrl and typeInstance. Settings are optional.",
		Method:      MethodPartnerCreateInstance,
		Args:        createArgs,
	})

	s.RegisterPartner(gw.ToolSpec{
		Name:  ToolDeleteInstance,
		Title: "Delete Partner Instance",
		Description: "Delete an instance of a GREEN-API partner account (Partner API). Deleting does not sign it out of Instagram: call " + ToolLogout + " on the instance first. " +
			"Confirm with the user first.",
		Method:      MethodPartnerDeleteInstanceAccount,
		Destructive: true,
		Args: []gw.Arg{
			gw.PartnerTokenArg(),
			gw.Int("id_instance", "idInstance", "ID of the instance to delete").Required(),
		},
	})
}

func buildCheckAccount(args map[string]any) (any, error) {
	chatID, _ := args["chat_id"].(string)
	username, _ := args["username"].(string)
	chatID, username = strings.TrimSpace(chatID), strings.TrimSpace(username)
	switch {
	case chatID != "" && username != "":
		return nil, errors.New("pass either chat_id or username, not both")
	case chatID != "":
		return map[string]any{"chatId": chatID}, nil
	case username != "":
		return map[string]any{"username": username}, nil
	}
	return nil, errors.New("chat_id or username is required")
}

func buildReaction(args map[string]any) (any, error) {
	reaction, present := args["reaction"]
	if !present || reaction == nil {
		return nil, errors.New("reaction is required: one emoji, or an empty string to remove the reaction")
	}
	text, ok := reaction.(string)
	if !ok {
		return nil, errors.New("reaction must be a string")
	}
	return map[string]any{"chatId": args["chat_id"], "idMessage": args["id_message"], "reaction": text}, nil
}
