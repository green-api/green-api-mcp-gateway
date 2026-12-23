// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package callvoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/coder/websocket"
)

type callState struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type sdpBody struct {
	Type string `json:"type,omitempty"`
	SDP  string `json:"sdp"`
}

type candidateBody struct {
	Candidate     string  `json:"candidate"`
	SDPMid        *string `json:"sdpMid,omitempty"`
	SDPMLineIndex *uint16 `json:"sdpMLineIndex,omitempty"`
}

type serverFrame struct {
	Type      string         `json:"type"`
	State     *callState     `json:"state,omitempty"`
	Answer    *sdpBody       `json:"answer,omitempty"`
	Candidate *candidateBody `json:"candidate,omitempty"`
	Message   string         `json:"message,omitempty"`
}

type offerFrame struct {
	Type  string  `json:"type"`
	Offer sdpBody `json:"offer"`
}

type candidateFrame struct {
	Type      string        `json:"type"`
	Candidate candidateBody `json:"candidate"`
}

type signaling struct {
	conn    *websocket.Conn
	frames  chan serverFrame
	closed  chan struct{}
	writeMu sync.Mutex
	closeMu sync.Once
	err     error
}

func openSignaling(ctx context.Context, rtcURL string) (*signaling, callState, error) {
	dialCtx, cancel := context.WithTimeout(ctx, signalingTimeout)
	defer cancel()
	conn, resp, err := websocket.Dial(dialCtx, rtcURL, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			return nil, callState{}, fmt.Errorf(errTextSignaling, fmt.Errorf("handshake returned HTTP %d", resp.StatusCode))
		}
		return nil, callState{}, fmt.Errorf(errTextSignaling, errors.New("handshake failed"))
	}
	conn.SetReadLimit(signalingReadLimit)

	s := &signaling{conn: conn, frames: make(chan serverFrame, 64), closed: make(chan struct{})}
	go s.readLoop()

	select {
	case frame := <-s.frames:
		if frame.Type == frameState && frame.State != nil {
			return s, *frame.State, nil
		}
		s.close()
		return nil, callState{}, errors.New(errTextNoFirstState)
	case <-s.closed:
		return nil, callState{}, s.err
	case <-dialCtx.Done():
		s.close()
		return nil, callState{}, errors.New(errTextNoFirstState)
	}
}

func (s *signaling) readLoop() {
	defer s.markClosed()
	for {
		_, data, err := s.conn.Read(context.Background())
		if err != nil {
			code := websocket.CloseStatus(err)
			if code >= permanentCloseMin && code <= permanentCloseMax {
				var closeErr websocket.CloseError
				reason := ""
				if errors.As(err, &closeErr) {
					reason = closeErr.Reason
				}
				s.err = fmt.Errorf(errTextRefused, reason)
			} else {
				s.err = fmt.Errorf(errTextSignaling, err)
			}
			return
		}
		var frame serverFrame
		if json.Unmarshal(data, &frame) != nil {
			continue
		}
		select {
		case s.frames <- frame:
		default:
		}
	}
}

func (s *signaling) markClosed() {
	s.closeMu.Do(func() { close(s.closed) })
}

func (s *signaling) send(frame any) error {
	data, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return s.conn.Write(ctx, websocket.MessageText, data)
}

func (s *signaling) close() {
	_ = s.conn.Close(websocket.StatusNormalClosure, "")
}
