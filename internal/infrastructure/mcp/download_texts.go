// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

const (
	downloadFileDescription   = "Get the original file of a received or sent message at full quality. Returns a fresh download link, and for images up to %d MB also the image itself so it can be viewed. Use it when a message's downloadUrl is missing or expired, or when the jpegThumbnail preview is not enough."
	downloadChatIDHint        = "Chat ID of the message, for example 79001234567@c.us or 120363XXX@g.us"
	downloadMessageIDHint     = "idMessage of the message that contains the file"
	downloadImageAttachedNote = "The image is attached at its original resolution"
	downloadImageTooLargeNote = "The image is larger than %d MB, so only the link is returned"
	downloadPreviewFailedNote = "The file could not be loaded for viewing; the link still works"

	maxInlineImageBytes = 2 << 20
	octetStreamType     = "application/octet-stream"
)

var inlineImageTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}
