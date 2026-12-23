// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package telegram

const (
	ServerName = "green-api-mcp-gateway-telegram"
	ToolPrefix = "telegram_"

	ToolGetState          = "telegram_get_state"
	ToolGetSettings       = "telegram_get_settings"
	ToolSetSettings       = "telegram_set_settings"
	ToolGetAccountInfo    = "telegram_get_account_info"
	ToolReboot            = "telegram_reboot"
	ToolLogout            = "telegram_logout"
	ToolSetProfilePicture = "telegram_set_profile_picture"
	ToolUpdateAPIToken    = "telegram_update_api_token"

	ToolGetQR                     = "telegram_get_qr"
	ToolStartAuthorization        = "telegram_start_authorization"
	ToolSendAuthorizationCode     = "telegram_send_authorization_code"
	ToolSendAuthorizationPassword = "telegram_send_authorization_password"

	ToolSendMessage      = "telegram_send_message"
	ToolSendFile         = "telegram_send_file"
	ToolSendFileByUpload = "telegram_send_file_by_upload"
	ToolUploadFile       = "telegram_upload_file"
	ToolSendLocation     = "telegram_send_location"
	ToolSendContact      = "telegram_send_contact"
	ToolSendPoll         = "telegram_send_poll"
	ToolForwardMessages  = "telegram_forward_messages"

	ToolReceiveNotification = "telegram_receive_notification"
	ToolDeleteNotification  = "telegram_delete_notification"
	ToolDownloadFile        = "telegram_download_file"

	ToolGetChatHistory       = "telegram_get_chat_history"
	ToolGetMessage           = "telegram_get_message"
	ToolLastIncomingMessages = "telegram_last_incoming_messages"
	ToolLastOutgoingMessages = "telegram_last_outgoing_messages"

	ToolGetMessagesCount   = "telegram_get_messages_count"
	ToolShowMessagesQueue  = "telegram_show_messages_queue"
	ToolClearMessagesQueue = "telegram_clear_messages_queue"
	ToolGetWebhooksCount   = "telegram_get_webhooks_count"
	ToolClearWebhooksQueue = "telegram_clear_webhooks_queue"

	ToolCreateGroup            = "telegram_create_group"
	ToolUpdateGroupName        = "telegram_update_group_name"
	ToolGetGroupData           = "telegram_get_group_data"
	ToolUpdateGroupSettings    = "telegram_update_group_settings"
	ToolAddGroupParticipant    = "telegram_add_group_participant"
	ToolRemoveGroupParticipant = "telegram_remove_group_participant"
	ToolSetGroupAdmin          = "telegram_set_group_admin"
	ToolRemoveGroupAdmin       = "telegram_remove_group_admin"
	ToolSetGroupPicture        = "telegram_set_group_picture"
	ToolLeaveGroup             = "telegram_leave_group"

	ToolReadChat = "telegram_read_chat"

	ToolCheckAccount        = "telegram_check_account"
	ToolGetChats            = "telegram_get_chats"
	ToolGetContacts         = "telegram_get_contacts"
	ToolGetContactInfo      = "telegram_get_contact_info"
	ToolGetAvatar           = "telegram_get_avatar"
	ToolEditMessage         = "telegram_edit_message"
	ToolDeleteMessage       = "telegram_delete_message"
	ToolSendTyping          = "telegram_send_typing"
	ToolArchiveChat         = "telegram_archive_chat"
	ToolUnarchiveChat       = "telegram_unarchive_chat"
	ToolSendReaction        = "telegram_send_reaction"
	ToolGetAllowedReactions = "telegram_get_allowed_reactions"

	ToolAddContact    = "telegram_add_contact"
	ToolEditContact   = "telegram_edit_contact"
	ToolDeleteContact = "telegram_delete_contact"

	ToolGetInstances   = "telegram_get_instances"
	ToolCreateInstance = "telegram_create_instance"
	ToolDeleteInstance = "telegram_delete_instance"

	PromptCustomerSupport = "telegram_customer_support"
	PromptBroadcast       = "telegram_broadcast"

	ResourceInstanceState    = "telegram://instance/{id}/state"
	ResourceInstanceSettings = "telegram://instance/{id}/settings"
)
