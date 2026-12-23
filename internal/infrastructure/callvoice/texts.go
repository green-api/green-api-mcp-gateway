// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package callvoice

import "time"

const (
	maxAudioBytes    = 5 << 20
	maxAudioDuration = 10 * time.Minute
	maxRedirects     = 3

	fetchTimeout       = 30 * time.Second
	dialTimeout        = 10 * time.Second
	signalingTimeout   = 10 * time.Second
	writeTimeout       = 5 * time.Second
	gatherWait         = time.Second
	playLeadIn         = 1500 * time.Millisecond
	ringTimeout        = 90 * time.Second
	connectTimeout     = 15 * time.Second
	playTail           = time.Second
	hangUpWait         = 10 * time.Second
	sessionMargin      = time.Minute
	signalingReadLimit = 1 << 20

	opusClockRate   = 48000
	opusChannels    = 2
	opusPayloadType = 96
	trackID         = "audio"
	trackStreamID   = "green-api-mcp-gateway"

	callStateIdle   = "idle"
	callStateOnCall = "on-call"

	frameOffer        = "offer"
	frameAnswer       = "answer"
	frameCandidate    = "ice-candidate"
	frameState        = "state"
	frameError        = "error"
	sdpTypeOffer      = "offer"
	permanentCloseMin = 4000
	permanentCloseMax = 4999

	oggCapture      = "OggS"
	oggHeaderSize   = 27
	opusHeadMagic   = "OpusHead"
	opusTagsMagic   = "OpusTags"
	opusFrameCodes  = 0x3
	opusCountMask   = 0x3F
	opusFirstHybrid = 12
)

var (
	silkFrameDurations   = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond, 60 * time.Millisecond}
	hybridFrameDurations = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}
	celtFrameDurations   = []time.Duration{2500 * time.Microsecond, 5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond}
)

const (
	errTextScheme       = "audio_url must be an http or https link"
	errTextPrivate      = "audio_url points to a private or local address, which is not allowed"
	errTextStatus       = "audio_url returned HTTP %d"
	errTextTooLarge     = "the audio file is larger than %d MB"
	errTextTooLong      = "the audio is longer than %s"
	errTextNotOgg       = "the audio file is not Ogg: use an Ogg/Opus file, the format of WhatsApp voice notes"
	errTextNotOpus      = "the audio file is Ogg but not Opus: use an Ogg/Opus file, the format of WhatsApp voice notes"
	errTextTruncated    = "the Ogg file is truncated"
	errTextEmptyAudio   = "the audio file has no audio"
	errTextBadPacket    = "the audio file has a broken Opus packet"
	errTextSilk         = "the audio is encoded in Opus SILK mode, which is not heard on WhatsApp calls through GREEN-API. Re-encode it in Opus low-delay mode, which never uses SILK, for example: ffmpeg -i input -ac 1 -c:a libopus -b:a 32k -application lowdelay output.ogg"
	errTextRefused      = "calls are not available for this instance: %s"
	errTextSignaling    = "could not connect to the calls server: %w"
	errTextNoFirstState = "the calls server did not send the call state"
	errTextRedirects    = "audio_url redirects too many times"
)
