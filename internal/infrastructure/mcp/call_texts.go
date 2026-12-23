// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

const (
	callChatIDHint   = "Chat ID of the person to call: phone number in international format followed by @c.us, for example 79001234567@c.us. Group calls are not supported"
	callIDHint       = "Call ID: callId from whatsapp_make_call, or idMessage from whatsapp_last_incoming_calls, whatsapp_last_outgoing_calls or a call notification"
	callMinutesHint  = "Time window in minutes (default 1440 = 24 hours)"
	callAudioURLHint = "Optional link to an Ogg/Opus audio file, up to 5 MB and 10 minutes, encoded in Opus low-delay mode (for example ffmpeg -c:a libopus -b:a 32k -application lowdelay); files with SILK-mode frames are refused because those are not heard on the call. When the person answers, the server plays it and then ends the call. A local file can be turned into a link with whatsapp_upload_file"
	callAudioNote    = "%s of audio plays when the call is answered, then the call ends"

	callJournalDefaultMinutes = 1440

	makeCallDescription          = "Start a 1:1 WhatsApp voice call from the instance. Calls are possible only to chats that wrote or called the instance in the last 72 hours, and only if the instance plan includes calls. Returns the callId. With audio_url the server plays that recording when the person answers and then ends the call, like a robot call. Without audio_url the server carries no audio: if the person answers, they hear silence. Follow the call with whatsapp_get_call_state and end it with whatsapp_end_call."
	acceptCallDescription        = "Answer the incoming call that is ringing now (call state inc-call). This server carries no audio, so the caller hears silence."
	rejectCallDescription        = "Decline the incoming call that is ringing now (call state inc-call)."
	endCallDescription           = "End the current call, incoming or outgoing, ringing or answered."
	callStateDescription         = "Get the current call of the instance: state idle, inc-call (incoming call ringing), out-call (outgoing call ringing) or on-call, the other party, and after a call ends the reason it ended."
	lastIncomingCallsDescription = "Get incoming calls from the last N minutes: caller, status and time. A call can take up to 2 minutes to appear."
	lastOutgoingCallsDescription = "Get outgoing calls from the last N minutes: callee, status, duration and time. A call can take up to 2 minutes to appear."
	callRecordingDescription     = "Get the recording of a finished call: status ready (with a download link valid for about an hour), processing (try again shortly), notFound or failed. Recording must be enabled for the account."
)

const (
	callErrInvalidChatID    = "INVALID_CHAT_ID"
	callErrCallsNotEnabled  = "CALLS_NOT_ENABLED"
	callErrNotInTariff      = "NOT_IN_TARIFF"
	callErrNoRecentContact  = "NO_RECENT_CONTACT"
	callErrInstanceNotReady = "INSTANCE_NOT_READY"
	callErrAlreadyInCall    = "ALREADY_IN_CALL"
	callErrNoIncomingCall   = "NO_INCOMING_CALL"
	callErrNoActiveCall     = "NO_ACTIVE_CALL"
	callErrCallEnded        = "CALL_ENDED"
	callErrCallRefused      = "CALL_REFUSED"
	callErrTimeout          = "TIMEOUT"
)

const (
	callMatchNoRecentContact = "72 hours"
	callMatchNotInTariff     = "tariff"
	callMatchAlreadyInCall   = "already in a call"
	callMatchNoIncomingCall  = "no incoming call"
	callMatchNoActiveCall    = "no active call"
	callMatchNotInitialized  = "not initialized"
)

var callErrorMessages = map[string]string{
	callErrInvalidChatID:    "Invalid phone number or chat for a call",
	callErrCallsNotEnabled:  "Calls are not enabled for this instance",
	callErrNotInTariff:      "The instance plan does not include calls",
	callErrNoRecentContact:  "Outgoing calls are allowed only to chats that wrote or called in the last 72 hours",
	callErrInstanceNotReady: "The instance is not running yet, try again later",
	callErrAlreadyInCall:    "The instance is already in a call",
	callErrNoIncomingCall:   "There is no incoming call to answer",
	callErrNoActiveCall:     "There is no active call",
	callErrCallEnded:        "The call has already ended",
	callErrCallRefused:      "WhatsApp refused the call",
	callErrTimeout:          "The calls server did not answer in time",
}

var callEndReasonDescriptions = map[string]string{
	"hungUp":             "Call ended",
	"hangup":             "Call ended",
	"timeout":            "No answer",
	"accepted_elsewhere": "Answered on another device",
	"rejected_elsewhere": "Declined on another device",
	"no-media":           "No audio was transmitted",
	"connect-timeout":    "The audio connection could not be established",
	"instance-gone":      "The instance became unavailable",
	"rejected":           "Call declined",
}
