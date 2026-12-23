// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package callvoice

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func oggPage(packets [][]byte) []byte {
	var lacing []byte
	var body []byte
	for _, p := range packets {
		n := len(p)
		for n >= 255 {
			lacing = append(lacing, 255)
			n -= 255
		}
		lacing = append(lacing, byte(n))
		body = append(body, p...)
	}
	header := make([]byte, oggHeaderSize)
	copy(header, oggCapture)
	binary.LittleEndian.PutUint32(header[14:], 1)
	header[26] = byte(len(lacing))
	return append(append(header, lacing...), body...)
}

func celt20ms(size int) []byte {
	p := make([]byte, size)
	p[0] = 31 << 3
	return p
}

func opusStream(audio ...[]byte) []byte {
	head := append([]byte(opusHeadMagic), make([]byte, 11)...)
	tags := append([]byte(opusTagsMagic), make([]byte, 8)...)
	return bytes.Join([][]byte{oggPage([][]byte{head}), oggPage([][]byte{tags}), oggPage(audio)}, nil)
}

func TestParseOggOpusReadsPacketsAndDuration(t *testing.T) {
	audio, err := parseOggOpus(opusStream(celt20ms(40), celt20ms(300), celt20ms(80)))
	if err != nil {
		t.Fatalf("parseOggOpus: %v", err)
	}
	if len(audio.packets) != 3 {
		t.Fatalf("packets = %d, want 3", len(audio.packets))
	}
	if len(audio.packets[1].data) != 300 {
		t.Errorf("packet spanning two lacing values has %d bytes, want 300", len(audio.packets[1].data))
	}
	if audio.Duration != 60*time.Millisecond {
		t.Errorf("duration = %s, want 60ms", audio.Duration)
	}
}

func TestParseOggOpusRejectsOtherFormats(t *testing.T) {
	cases := map[string][]byte{
		"not ogg":    []byte("ID3\x03\x00 this is an mp3"),
		"ogg vorbis": bytes.Join([][]byte{oggPage([][]byte{[]byte("\x01vorbis")}), oggPage([][]byte{[]byte("\x03vorbis")})}, nil),
		"no audio":   opusStream(),
	}
	for name, data := range cases {
		if _, err := parseOggOpus(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestParseOggOpusRefusesSilkFrames(t *testing.T) {
	silk := make([]byte, 40)
	silk[0] = 9 << 3
	hybrid := make([]byte, 40)
	hybrid[0] = 15 << 3
	if _, err := parseOggOpus(opusStream(celt20ms(40), hybrid)); err != nil {
		t.Fatalf("CELT and hybrid frames must be accepted: %v", err)
	}
	_, err := parseOggOpus(opusStream(celt20ms(40), silk, celt20ms(40)))
	if err == nil || !strings.Contains(err.Error(), "SILK") {
		t.Fatalf("err = %v, want the SILK refusal", err)
	}
}

func TestOpusPacketDuration(t *testing.T) {
	cases := []struct {
		packet []byte
		want   time.Duration
	}{
		{[]byte{1 << 3}, 20 * time.Millisecond},
		{[]byte{3 << 3}, 60 * time.Millisecond},
		{[]byte{13 << 3}, 20 * time.Millisecond},
		{[]byte{16 << 3}, 2500 * time.Microsecond},
		{[]byte{31<<3 | 1}, 40 * time.Millisecond},
		{[]byte{31<<3 | 3, 3}, 60 * time.Millisecond},
	}
	for _, c := range cases {
		got, err := opusPacketDuration(c.packet)
		if err != nil || got != c.want {
			t.Errorf("opusPacketDuration(%v) = %s, %v; want %s", c.packet, got, err, c.want)
		}
	}
	if _, err := opusPacketDuration([]byte{31<<3 | 3}); err == nil {
		t.Error("code 3 packet without a frame count must fail")
	}
}

func TestIsPublicIP(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "fc00::1", "0.0.0.0"} {
		if isPublicIP(net.ParseIP(ip)) {
			t.Errorf("%s must not count as public", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "93.184.216.34", "2001:4860:4860::8888"} {
		if !isPublicIP(net.ParseIP(ip)) {
			t.Errorf("%s must count as public", ip)
		}
	}
}

func TestFetchAudioRefusesLocalAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(opusStream(celt20ms(40)))
	}))
	defer srv.Close()
	_, err := fetchAudio(context.Background(), newFetchClient(), srv.URL)
	if !errors.Is(err, errPrivateAddress) {
		t.Fatalf("err = %v, want the private address error", err)
	}
}

func TestFetchAudioRequiresHTTP(t *testing.T) {
	for _, u := range []string{"file:///etc/passwd", "ftp://example.com/a.ogg", "not a url"} {
		if _, err := fetchAudio(context.Background(), newFetchClient(), u); err == nil || !strings.Contains(err.Error(), "http") {
			t.Errorf("%s: err = %v", u, err)
		}
	}
}

func TestSignalingFramesMatchTheServerFormat(t *testing.T) {
	offer, _ := json.Marshal(offerFrame{Type: frameOffer, Offer: sdpBody{Type: sdpTypeOffer, SDP: "v=0"}})
	if string(offer) != `{"type":"offer","offer":{"type":"offer","sdp":"v=0"}}` {
		t.Errorf("offer frame = %s", offer)
	}
	idx := uint16(0)
	candidate, _ := json.Marshal(candidateFrame{Type: frameCandidate, Candidate: candidateBody{Candidate: "candidate:1 1 udp 1 1.2.3.4 5 typ host", SDPMLineIndex: &idx}})
	if string(candidate) != `{"type":"ice-candidate","candidate":{"candidate":"candidate:1 1 udp 1 1.2.3.4 5 typ host","sdpMLineIndex":0}}` {
		t.Errorf("candidate frame = %s", candidate)
	}
	var frame serverFrame
	if err := json.Unmarshal([]byte(`{"type":"state","state":{"state":"on-call","info":{"id":"X"}}}`), &frame); err != nil || frame.State == nil || frame.State.State != callStateOnCall {
		t.Errorf("state frame parsed as %+v, %v", frame, err)
	}
}

func TestICEServerURLsAcceptStringOrList(t *testing.T) {
	var servers []iceServer
	if err := json.Unmarshal([]byte(`[{"urls":"stun:a:3478"},{"urls":["turn:b:3478","turns:b:5349"],"username":"u","credential":"c"}]`), &servers); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(servers[0].URLs) != 1 || len(servers[1].URLs) != 2 || servers[1].Username != "u" {
		t.Errorf("servers = %+v", servers)
	}
}
