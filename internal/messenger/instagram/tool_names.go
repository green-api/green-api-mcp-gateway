// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instagram

const (
	ServerName = "green-api-mcp-gateway-instagram"
	ToolPrefix = "instagram_"

	ToolGetState              = "instagram_get_state"
	ToolGetStateHistory       = "instagram_get_state_history"
	ToolGetSettings           = "instagram_get_settings"
	ToolSetSettings           = "instagram_set_settings"
	ToolGetAccountInfo        = "instagram_get_account_info"
	ToolLogin                 = "instagram_login"
	ToolSendAuthorizationCode = "instagram_send_authorization_code"
	ToolLogout                = "instagram_logout"
	ToolReboot                = "instagram_reboot"
	ToolSetProfilePicture     = "instagram_set_profile_picture"

	ToolSendMessage      = "instagram_send_message"
	ToolSendFile         = "instagram_send_file"
	ToolSendFileByUpload = "instagram_send_file_by_upload"
	ToolForwardMessages  = "instagram_forward_messages"

	ToolReceiveNotification = "instagram_receive_notification"
	ToolDeleteNotification  = "instagram_delete_notification"
	ToolDownloadFile        = "instagram_download_file"

	ToolGetChatHistory       = "instagram_get_chat_history"
	ToolGetMessage           = "instagram_get_message"
	ToolLastIncomingMessages = "instagram_last_incoming_messages"
	ToolLastOutgoingMessages = "instagram_last_outgoing_messages"

	ToolGetMessagesCount   = "instagram_get_messages_count"
	ToolShowMessagesQueue  = "instagram_show_messages_queue"
	ToolClearMessagesQueue = "instagram_clear_messages_queue"
	ToolGetWebhooksCount   = "instagram_get_webhooks_count"
	ToolClearWebhooksQueue = "instagram_clear_webhooks_queue"

	ToolReadChat = "instagram_read_chat"

	ToolCreateGroup            = "instagram_create_group"
	ToolUpdateGroupName        = "instagram_update_group_name"
	ToolGetGroupData           = "instagram_get_group_data"
	ToolUpdateGroupSettings    = "instagram_update_group_settings"
	ToolAddGroupParticipant    = "instagram_add_group_participant"
	ToolRemoveGroupParticipant = "instagram_remove_group_participant"
	ToolSetGroupAdmin          = "instagram_set_group_admin"
	ToolRemoveGroupAdmin       = "instagram_remove_group_admin"
	ToolLeaveGroup             = "instagram_leave_group"

	ToolCheckAccount        = "instagram_check_account"
	ToolGetChats            = "instagram_get_chats"
	ToolGetContacts         = "instagram_get_contacts"
	ToolGetContactInfo      = "instagram_get_contact_info"
	ToolGetAvatar           = "instagram_get_avatar"
	ToolEditMessage         = "instagram_edit_message"
	ToolDeleteMessage       = "instagram_delete_message"
	ToolSendTyping          = "instagram_send_typing"
	ToolGetAllowedReactions = "instagram_get_allowed_reactions"
	ToolSendReaction        = "instagram_send_reaction"

	ToolSendPost      = "instagram_send_post"
	ToolSendAlbumPost = "instagram_send_album_post"
	ToolSendReel      = "instagram_send_reel"
	ToolEditPost      = "instagram_edit_post"
	ToolEditReel      = "instagram_edit_reel"
	ToolDeletePost    = "instagram_delete_post"
	ToolDeleteReel    = "instagram_delete_reel"
	ToolGetPostInfo   = "instagram_get_post_info"
	ToolGetUserPosts  = "instagram_get_user_posts"

	ToolGetComments   = "instagram_get_comments"
	ToolSendComment   = "instagram_send_comment"
	ToolEditComment   = "instagram_edit_comment"
	ToolLikeComment   = "instagram_like_comment"
	ToolDeleteComment = "instagram_delete_comment"

	ToolGetInstances   = "instagram_get_instances"
	ToolCreateInstance = "instagram_create_instance"
	ToolDeleteInstance = "instagram_delete_instance"

	PromptCustomerSupport = "instagram_customer_support"
	PromptCommentReplies  = "instagram_comment_replies"

	ResourceInstanceState    = "instagram://instance/{id}/state"
	ResourceInstanceSettings = "instagram://instance/{id}/settings"
)
