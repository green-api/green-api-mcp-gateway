// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package telegram

import "github.com/green-api/green-api-mcp-gateway/internal/apimethod"

var (
	MethodGetSettings        = apimethod.GetSettings
	MethodSetSettings        = apimethod.Post("setSettings")
	MethodGetStateInstance   = apimethod.GetStateInstance
	MethodGetAccountSettings = apimethod.Get("getAccountSettings")
	MethodReboot             = apimethod.Get("reboot")
	MethodLogout             = apimethod.Get("logout")
	MethodSetProfilePicture  = apimethod.Post("setProfilePicture")
	MethodUpdateAPIToken     = apimethod.Get("updateApiToken")

	MethodQR                        = apimethod.Get("qr")
	MethodStartAuthorization        = apimethod.Post("startAuthorization")
	MethodSendAuthorizationCode     = apimethod.Post("sendAuthorizationCode")
	MethodSendAuthorizationPassword = apimethod.Post("sendAuthorizationPassword")

	MethodSendMessage      = apimethod.Post("sendMessage")
	MethodSendFileByURL    = apimethod.Post("sendFileByUrl")
	MethodSendFileByUpload = apimethod.Post("sendFileByUpload")
	MethodUploadFile       = apimethod.UploadFile
	MethodSendLocation     = apimethod.Post("sendLocation")
	MethodSendContact      = apimethod.Post("sendContact")
	MethodSendPoll         = apimethod.Post("sendPoll")
	MethodForwardMessages  = apimethod.Post("forwardMessages")

	MethodReceiveNotification = apimethod.ReceiveNotification
	MethodDeleteNotification  = apimethod.DeleteNotification
	MethodDownloadFile        = apimethod.Post("downloadFile")

	MethodGetChatHistory       = apimethod.Post("getChatHistory")
	MethodGetMessage           = apimethod.Post("getMessage")
	MethodLastIncomingMessages = apimethod.Get("lastIncomingMessages")
	MethodLastOutgoingMessages = apimethod.Get("lastOutgoingMessages")

	MethodGetMessagesCount   = apimethod.Get("getMessagesCount")
	MethodShowMessagesQueue  = apimethod.Get("showMessagesQueue")
	MethodClearMessagesQueue = apimethod.Get("clearMessagesQueue")
	MethodGetWebhooksCount   = apimethod.Get("getWebhooksCount")
	MethodClearWebhooksQueue = apimethod.Method{Name: "clearWebhooksQueue", Verb: apimethod.VerbDelete}

	MethodCreateGroup            = apimethod.Post("createGroup")
	MethodUpdateGroupName        = apimethod.Post("updateGroupName")
	MethodGetGroupData           = apimethod.Post("getGroupData")
	MethodUpdateGroupSettings    = apimethod.Post("updateGroupSettings")
	MethodAddGroupParticipant    = apimethod.Post("addGroupParticipant")
	MethodRemoveGroupParticipant = apimethod.Post("removeGroupParticipant")
	MethodSetGroupAdmin          = apimethod.Post("setGroupAdmin")
	MethodRemoveAdmin            = apimethod.Post("removeAdmin")
	MethodSetGroupPicture        = apimethod.Post("setGroupPicture")
	MethodLeaveGroup             = apimethod.Post("leaveGroup")

	MethodReadChat = apimethod.Post("readChat")

	MethodCheckAccount        = apimethod.Post("checkAccount")
	MethodGetChats            = apimethod.Get("getChats")
	MethodGetContacts         = apimethod.Get("getContacts")
	MethodGetContactInfo      = apimethod.Post("getContactInfo")
	MethodGetAvatar           = apimethod.Post("getAvatar")
	MethodEditMessage         = apimethod.Post("editMessage")
	MethodDeleteMessage       = apimethod.Post("deleteMessage")
	MethodSendTyping          = apimethod.Post("sendTyping")
	MethodArchiveChat         = apimethod.Post("archiveChat")
	MethodUnarchiveChat       = apimethod.Post("unarchiveChat")
	MethodSendReaction        = apimethod.Post("sendReaction")
	MethodGetAllowedReactions = apimethod.Post("getAllowedReactions")

	MethodAddContact    = apimethod.Post("addContact")
	MethodEditContact   = apimethod.Post("editContact")
	MethodDeleteContact = apimethod.Post("deleteContact")

	MethodPartnerGetInstances          = apimethod.Get("getInstances")
	MethodPartnerCreateInstance        = apimethod.Post("createInstance")
	MethodPartnerDeleteInstanceAccount = apimethod.Post("deleteInstanceAccount")
)
