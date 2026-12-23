// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instagram

import "github.com/green-api/green-api-mcp-gateway/internal/apimethod"

var (
	MethodGetSettings             = apimethod.GetSettings
	MethodSetSettings             = apimethod.Post("setSettings")
	MethodGetStateInstance        = apimethod.GetStateInstance
	MethodGetStateInstanceHistory = apimethod.Get("getStateInstanceHistory")
	MethodGetAccountSettings      = apimethod.Get("getAccountSettings")
	MethodLogin                   = apimethod.Post("login")
	MethodSendAuthorizationCode   = apimethod.Post("sendAuthorizationCode")
	MethodLogout                  = apimethod.Get("logout")
	MethodReboot                  = apimethod.Get("reboot")
	MethodSetProfilePicture       = apimethod.Post("setProfilePicture")

	MethodSendMessage      = apimethod.Post("sendMessage")
	MethodSendFileByURL    = apimethod.Post("sendFileByUrl")
	MethodSendFileByUpload = apimethod.Post("sendFileByUpload")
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

	MethodReadChat = apimethod.Post("readChat")

	MethodCreateGroup            = apimethod.Post("createGroup")
	MethodUpdateGroupName        = apimethod.Post("updateGroupName")
	MethodGetGroupData           = apimethod.Post("getGroupData")
	MethodUpdateGroupSettings    = apimethod.Post("updateGroupSettings")
	MethodAddGroupParticipant    = apimethod.Post("addGroupParticipant")
	MethodRemoveGroupParticipant = apimethod.Post("removeGroupParticipant")
	MethodSetGroupAdmin          = apimethod.Post("setGroupAdmin")
	MethodRemoveAdmin            = apimethod.Post("removeAdmin")
	MethodLeaveGroup             = apimethod.Post("leaveGroup")

	MethodCheckAccount        = apimethod.Post("checkAccount")
	MethodGetChats            = apimethod.Get("getChats")
	MethodGetContacts         = apimethod.Get("getContacts")
	MethodGetContactInfo      = apimethod.Post("getContactInfo")
	MethodGetAvatar           = apimethod.Post("getAvatar")
	MethodEditMessage         = apimethod.Post("editMessage")
	MethodDeleteMessage       = apimethod.Post("deleteMessage")
	MethodSendTyping          = apimethod.Post("sendTyping")
	MethodGetAllowedReactions = apimethod.Post("getAllowedReactions")
	MethodSendReaction        = apimethod.Post("sendReaction")

	MethodSendPostByURL      = apimethod.Post("sendPostByUrl")
	MethodSendAlbumPostByURL = apimethod.Post("sendAlbumPostByUrl")
	MethodSendReelByURL      = apimethod.Post("sendReelByUrl")
	MethodEditPost           = apimethod.Post("editPost")
	MethodEditReel           = apimethod.Post("editReel")
	MethodDeletePost         = apimethod.Post("deletePost")
	MethodDeleteReel         = apimethod.Post("deleteReel")
	MethodGetPostInfo        = apimethod.Post("getPostInfo")
	MethodGetUserPosts       = apimethod.Post("getUserPosts")

	MethodGetComments       = apimethod.Post("getComments")
	MethodSendComment       = apimethod.Post("sendComment")
	MethodEditComment       = apimethod.Post("editComment")
	MethodSendLikeToComment = apimethod.Post("sendLikeToComment")
	MethodDeleteComment     = apimethod.Post("deleteComment")

	MethodPartnerGetInstances          = apimethod.Get("getInstances")
	MethodPartnerCreateInstance        = apimethod.Post("createInstance")
	MethodPartnerDeleteInstanceAccount = apimethod.Post("deleteInstanceAccount")
)
