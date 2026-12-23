// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package callvoice

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/pion/webrtc/v4"
)

type Announcer struct {
	client application.WhatsAppClient
	logger *slog.Logger
	http   *http.Client
}

func NewAnnouncer(client application.WhatsAppClient, logger *slog.Logger) *Announcer {
	return &Announcer{client: client, logger: logger, http: newFetchClient()}
}

func (a *Announcer) Load(ctx context.Context, audioURL string) (*Audio, error) {
	return fetchAudio(ctx, a.http, audioURL)
}

func (a *Announcer) Call(ctx context.Context, instanceID uint64, chatID string, audio *Audio) (json.RawMessage, error) {
	rtcURL, err := a.client.CallsRtcURL(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	sig, _, err := openSignaling(ctx, rtcURL)
	if err != nil {
		return nil, err
	}
	result, err := a.client.CallMethod(ctx, instanceID, domain.MethodCallsDial, map[string]string{"chatId": chatID})
	if err != nil {
		sig.close()
		return nil, err
	}
	go a.play(context.WithoutCancel(ctx), instanceID, sig, audio)
	return result, nil
}

type iceServer struct {
	URLs       iceURLs `json:"urls"`
	Username   string  `json:"username"`
	Credential string  `json:"credential"`
}

type iceURLs []string

func (u *iceURLs) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*u = iceURLs{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*u = many
	return nil
}

func (a *Announcer) iceServers(ctx context.Context, instanceID uint64) ([]webrtc.ICEServer, error) {
	raw, err := a.client.GetMethod(ctx, instanceID, domain.MethodCallsGetIceServers)
	if err != nil {
		return nil, err
	}
	var servers []iceServer
	if err := json.Unmarshal(raw, &servers); err != nil {
		return nil, err
	}
	out := make([]webrtc.ICEServer, 0, len(servers))
	for _, s := range servers {
		out = append(out, webrtc.ICEServer{URLs: s.URLs, Username: s.Username, Credential: s.Credential})
	}
	return out, nil
}

func (a *Announcer) play(ctx context.Context, instanceID uint64, sig *signaling, audio *Audio) {
	ctx, cancel := context.WithTimeout(ctx, ringTimeout+audio.Duration+sessionMargin)
	defer cancel()
	defer sig.close()
	log := a.logger.With(slog.Uint64("instance_id", instanceID), slog.String("component", "call_voice"))

	servers, err := a.iceServers(ctx, instanceID)
	if err != nil {
		log.Warn("call voice: ICE servers", slog.String("error", err.Error()))
		return
	}
	leg, err := newAudioLeg(servers, sig.send, log)
	if err != nil {
		log.Warn("call voice: audio leg", slog.String("error", err.Error()))
		return
	}
	defer leg.close()
	defer func() {
		loss := leg.remoteLoss()
		log.Info("call voice: remote reports", slog.Int("reports", loss.reports), slog.Uint64("total_lost", uint64(loss.totalLost)), slog.Uint64("last_seq", uint64(loss.lastSeq)))
	}()
	if err := leg.offer(); err != nil {
		log.Warn("call voice: offer", slog.String("error", err.Error()))
		return
	}

	ring := time.NewTimer(ringTimeout)
	defer ring.Stop()
	var connectDeadline <-chan time.Time
	connectedCh := leg.connected
	answered, connected, playing, active := false, false, false, false
	playDone := make(chan struct{})

	start := func() {
		if playing || !answered || !connected {
			return
		}
		playing = true
		go func() {
			defer close(playDone)
			select {
			case <-ctx.Done():
				return
			case <-time.After(playLeadIn):
			}
			log.Info("call voice: playback started", slog.Int("packets", len(audio.packets)))
			sent := a.stream(ctx, leg, audio)
			log.Info("call voice: playback finished", slog.Int("sent", sent))
		}()
	}

	for {
		select {
		case <-ctx.Done():
			a.hangUp(ctx, instanceID, log)
			return
		case <-sig.closed:
			if sig.err != nil {
				log.Warn("call voice: signaling closed", slog.String("error", sig.err.Error()))
			}
			return
		case <-leg.failed:
			if !answered {
				log.Info("call voice: call ended before it was answered")
				return
			}
			log.Warn("call voice: audio connection failed")
			a.hangUp(ctx, instanceID, log)
			return
		case <-connectedCh:
			connected = true
			connectedCh = nil
			log.Info("call voice: audio connected")
			start()
		case <-ring.C:
			if !answered {
				log.Info("call voice: no answer")
				a.hangUp(ctx, instanceID, log)
				return
			}
		case <-connectDeadline:
			if !connected {
				log.Warn("call voice: audio did not connect after the answer")
				a.hangUp(ctx, instanceID, log)
				return
			}
		case <-playDone:
			time.Sleep(playTail)
			a.hangUp(ctx, instanceID, log)
			return
		case frame := <-sig.frames:
			switch frame.Type {
			case frameAnswer:
				if frame.Answer != nil {
					if err := leg.setAnswer(frame.Answer.SDP); err != nil {
						log.Warn("call voice: answer", slog.String("error", err.Error()))
					}
				}
			case frameCandidate:
				if frame.Candidate != nil {
					_ = leg.addCandidate(*frame.Candidate)
				}
			case frameError:
				log.Warn("call voice: server error", slog.String("message", frame.Message))
			case frameState:
				if frame.State == nil {
					continue
				}
				switch frame.State.State {
				case callStateIdle:
					if active {
						log.Info("call voice: call ended", slog.String("reason", frame.State.Reason))
						return
					}
				case callStateOnCall:
					active = true
					if !answered {
						answered = true
						log.Info("call voice: answered")
						connectDeadline = time.After(connectTimeout)
						start()
					}
				default:
					active = true
				}
			}
		}
	}
}

func (a *Announcer) stream(ctx context.Context, leg *audioLeg, audio *Audio) int {
	next := time.Now()
	sent := 0
	for _, p := range audio.packets {
		if err := leg.writePacket(p); err != nil {
			return sent
		}
		sent++
		next = next.Add(p.duration)
		select {
		case <-ctx.Done():
			return sent
		case <-time.After(time.Until(next)):
		}
	}
	return sent
}

func (a *Announcer) hangUp(session context.Context, instanceID uint64, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(session), hangUpWait)
	defer cancel()
	if _, err := a.client.CallMethod(ctx, instanceID, domain.MethodCallsHangUp, nil); err != nil {
		log.Info("call voice: hang up", slog.String("error", err.Error()))
	}
}
