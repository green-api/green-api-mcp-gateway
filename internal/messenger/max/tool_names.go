// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package max

const (
	ServerName = "green-api-mcp-gateway-max"
	ToolPrefix = "max_"

	ToolGetState          = "max_get_state"
	ToolGetSettings       = "max_get_settings"
	ToolSetSettings       = "max_set_settings"
	ToolGetAccountInfo    = "max_get_account_info"
	ToolUpdateProfile     = "max_update_profile"
	ToolReboot            = "max_reboot"
	ToolLogout            = "max_logout"
	ToolSetProfilePicture = "max_set_profile_picture"
	ToolGetStateHistory   = "max_get_state_history"

	ToolGetQR                          = "max_get_qr"
	ToolSendAuthorizationPassword      = "max_send_authorization_password"
	ToolGetAuthorizationPasswordStatus = "max_get_authorization_password_status"
	ToolSetAuthorizationPassword       = "max_set_authorization_password"
	ToolEditAuthorizationPassword      = "max_edit_authorization_password"
	ToolDeleteAuthorizationPassword    = "max_delete_authorization_password"

	ToolSendMessage      = "max_send_message"
	ToolSendFile         = "max_send_file"
	ToolSendFileByUpload = "max_send_file_by_upload"
	ToolUploadFile       = "max_upload_file"
	ToolSendLocation     = "max_send_location"
	ToolSendContact      = "max_send_contact"
	ToolSendPoll         = "max_send_poll"
	ToolForwardMessages  = "max_forward_messages"

	ToolReceiveNotification = "max_receive_notification"
	ToolDeleteNotification  = "max_delete_notification"
	ToolDownloadFile        = "max_download_file"

	ToolGetChatHistory       = "max_get_chat_history"
	ToolGetMessage           = "max_get_message"
	ToolLastIncomingMessages = "max_last_incoming_messages"
	ToolLastOutgoingMessages = "max_last_outgoing_messages"
	ToolLastIncomingCalls    = "max_last_incoming_calls"
	ToolLastOutgoingCalls    = "max_last_outgoing_calls"

	ToolGetMessagesCount   = "max_get_messages_count"
	ToolShowMessagesQueue  = "max_show_messages_queue"
	ToolClearMessagesQueue = "max_clear_messages_queue"
	ToolGetWebhooksCount   = "max_get_webhooks_count"
	ToolClearWebhooksQueue = "max_clear_webhooks_queue"

	ToolCreateGroup            = "max_create_group"
	ToolUpdateGroupName        = "max_update_group_name"
	ToolGetGroupData           = "max_get_group_data"
	ToolUpdateGroupSettings    = "max_update_group_settings"
	ToolAddGroupParticipant    = "max_add_group_participant"
	ToolRemoveGroupParticipant = "max_remove_group_participant"
	ToolSetGroupAdmin          = "max_set_group_admin"
	ToolRemoveGroupAdmin       = "max_remove_group_admin"
	ToolSetGroupPicture        = "max_set_group_picture"
	ToolLeaveGroup             = "max_leave_group"

	ToolReadChat = "max_read_chat"

	ToolCheckAccount        = "max_check_account"
	ToolGetChats            = "max_get_chats"
	ToolGetContacts         = "max_get_contacts"
	ToolGetContactInfo      = "max_get_contact_info"
	ToolGetAvatar           = "max_get_avatar"
	ToolEditMessage         = "max_edit_message"
	ToolDeleteMessage       = "max_delete_message"
	ToolSendTyping          = "max_send_typing"
	ToolSendReaction        = "max_send_reaction"
	ToolGetAllowedReactions = "max_get_allowed_reactions"

	ToolAddContact    = "max_add_contact"
	ToolEditContact   = "max_edit_contact"
	ToolDeleteContact = "max_delete_contact"

	ToolGetInstances   = "max_get_instances"
	ToolCreateInstance = "max_create_instance"
	ToolDeleteInstance = "max_delete_instance"

	PromptCustomerSupport = "max_customer_support"
	PromptBroadcast       = "max_broadcast"

	ResourceInstanceState    = "max://instance/{id}/state"
	ResourceInstanceSettings = "max://instance/{id}/settings"
)
