// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package callvoice

import (
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

type remoteLoss struct {
	reports   int
	totalLost uint32
	lastSeq   uint32
}

type audioLeg struct {
	pc        *webrtc.PeerConnection
	track     *webrtc.TrackLocalStaticSample
	send      func(any) error
	log       *slog.Logger
	connected chan struct{}
	failed    chan struct{}

	mu            sync.Mutex
	offerSent     bool
	remoteSet     bool
	earlyLocal    []webrtc.ICECandidateInit
	pendingRemote []webrtc.ICECandidateInit
	loss          remoteLoss
	connectedOnce sync.Once
	failedOnce    sync.Once
}

func newAudioLeg(iceServers []webrtc.ICEServer, send func(any) error, log *slog.Logger) (*audioLeg, error) {
	engine := &webrtc.MediaEngine{}
	if err := engine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: opusClockRate, Channels: opusChannels},
		PayloadType:        opusPayloadType,
	}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	registry := &interceptor.Registry{}
	if err := webrtc.ConfigureRTCPReports(registry); err != nil {
		return nil, err
	}
	pc, err := webrtc.NewAPI(webrtc.WithMediaEngine(engine), webrtc.WithInterceptorRegistry(registry)).NewPeerConnection(webrtc.Configuration{ICEServers: iceServers, RTPHeaderEncryptionPolicy: webrtc.RTPHeaderEncryptionPolicyDisable})
	if err != nil {
		return nil, err
	}
	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: opusClockRate, Channels: opusChannels}, trackID, trackStreamID)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	transceiver, err := pc.AddTransceiverFromTrack(track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendrecv})
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	leg := &audioLeg{pc: pc, track: track, send: send, log: log, connected: make(chan struct{}), failed: make(chan struct{})}

	go leg.readRTCP(transceiver.Sender())
	transceiver.Sender().Transport().ICETransport().OnSelectedCandidatePairChange(func(pair *webrtc.ICECandidatePair) {
		log.Info("call voice: audio route", slog.String("local", pair.Local.Typ.String()+"/"+pair.Local.Protocol.String()), slog.String("remote", pair.Remote.Typ.String()+"/"+pair.Remote.Protocol.String()))
	})
	pc.OnICEConnectionStateChange(func(state webrtc.ICEConnectionState) {
		log.Info("call voice: ICE state", slog.String("state", state.String()))
	})
	pc.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			if _, _, err := remote.ReadRTP(); err != nil {
				return
			}
		}
	})
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		leg.mu.Lock()
		if !leg.offerSent {
			leg.earlyLocal = append(leg.earlyLocal, init)
			leg.mu.Unlock()
			return
		}
		leg.mu.Unlock()
		_ = leg.sendCandidate(init)
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateConnected:
			leg.connectedOnce.Do(func() { close(leg.connected) })
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			leg.failedOnce.Do(func() { close(leg.failed) })
		}
	})
	return leg, nil
}

func (l *audioLeg) readRTCP(sender *webrtc.RTPSender) {
	for {
		packets, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, p := range packets {
			rr, ok := p.(*rtcp.ReceiverReport)
			if !ok {
				continue
			}
			for _, r := range rr.Reports {
				l.mu.Lock()
				l.loss.reports++
				l.loss.totalLost = r.TotalLost
				l.loss.lastSeq = r.LastSequenceNumber
				l.mu.Unlock()
			}
		}
	}
}

func (l *audioLeg) remoteLoss() remoteLoss {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.loss
}

func (l *audioLeg) offer() error {
	offer, err := l.pc.CreateOffer(nil)
	if err != nil {
		return err
	}
	gathered := webrtc.GatheringCompletePromise(l.pc)
	if err := l.pc.SetLocalDescription(offer); err != nil {
		return err
	}
	select {
	case <-gathered:
	case <-time.After(gatherWait):
	}
	sdp := l.pc.LocalDescription().SDP
	if err := l.send(offerFrame{Type: frameOffer, Offer: sdpBody{Type: sdpTypeOffer, SDP: sdp}}); err != nil {
		return err
	}

	l.mu.Lock()
	l.offerSent = true
	early := l.earlyLocal
	l.earlyLocal = nil
	l.mu.Unlock()
	for _, c := range early {
		if !strings.Contains(sdp, c.Candidate) {
			_ = l.sendCandidate(c)
		}
	}
	return nil
}

func (l *audioLeg) sendCandidate(c webrtc.ICECandidateInit) error {
	return l.send(candidateFrame{Type: frameCandidate, Candidate: candidateBody{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}})
}

func (l *audioLeg) setAnswer(sdp string) error {
	if err := l.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}); err != nil {
		return err
	}
	l.mu.Lock()
	l.remoteSet = true
	pending := l.pendingRemote
	l.pendingRemote = nil
	l.mu.Unlock()
	for _, c := range pending {
		_ = l.pc.AddICECandidate(c)
	}
	return nil
}

func (l *audioLeg) addCandidate(body candidateBody) error {
	init := webrtc.ICECandidateInit{Candidate: body.Candidate, SDPMid: body.SDPMid, SDPMLineIndex: body.SDPMLineIndex}
	if init.SDPMid == nil && init.SDPMLineIndex == nil {
		zero := uint16(0)
		init.SDPMLineIndex = &zero
	}
	l.mu.Lock()
	if !l.remoteSet {
		l.pendingRemote = append(l.pendingRemote, init)
		l.mu.Unlock()
		return nil
	}
	l.mu.Unlock()
	return l.pc.AddICECandidate(init)
}

func (l *audioLeg) writePacket(p opusPacket) error {
	return l.track.WriteSample(media.Sample{Data: p.data, Duration: p.duration})
}

func (l *audioLeg) close() {
	_ = l.pc.Close()
}
