// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package callvoice

import (
	"bytes"
	"errors"
	"time"
)

type opusPacket struct {
	data     []byte
	duration time.Duration
}

type Audio struct {
	packets  []opusPacket
	Duration time.Duration
}

func parseOggOpus(data []byte) (*Audio, error) {
	var packets [][]byte
	var partial []byte
	for len(data) > 0 {
		if len(data) < oggHeaderSize || string(data[:4]) != oggCapture {
			if len(packets) == 0 && partial == nil {
				return nil, errors.New(errTextNotOgg)
			}
			return nil, errors.New(errTextTruncated)
		}
		segments := int(data[oggHeaderSize-1])
		if len(data) < oggHeaderSize+segments {
			return nil, errors.New(errTextTruncated)
		}
		lacing := data[oggHeaderSize : oggHeaderSize+segments]
		bodyLen := 0
		for _, l := range lacing {
			bodyLen += int(l)
		}
		bodyStart := oggHeaderSize + segments
		if len(data) < bodyStart+bodyLen {
			return nil, errors.New(errTextTruncated)
		}
		body := data[bodyStart : bodyStart+bodyLen]
		offset := 0
		for _, l := range lacing {
			partial = append(partial, body[offset:offset+int(l)]...)
			offset += int(l)
			if l < 255 {
				packets = append(packets, partial)
				partial = nil
			}
		}
		data = data[bodyStart+bodyLen:]
	}

	if len(packets) < 2 || !bytes.HasPrefix(packets[0], []byte(opusHeadMagic)) || !bytes.HasPrefix(packets[1], []byte(opusTagsMagic)) {
		return nil, errors.New(errTextNotOpus)
	}

	audio := &Audio{}
	for _, p := range packets[2:] {
		if len(p) == 0 {
			continue
		}
		d, err := opusPacketDuration(p)
		if err != nil {
			return nil, err
		}
		audio.packets = append(audio.packets, opusPacket{data: p, duration: d})
		audio.Duration += d
	}
	if len(audio.packets) == 0 {
		return nil, errors.New(errTextEmptyAudio)
	}
	for _, p := range audio.packets {
		if int(p.data[0]>>3) < opusFirstHybrid {
			return nil, errors.New(errTextSilk)
		}
	}
	return audio, nil
}

func opusPacketDuration(p []byte) (time.Duration, error) {
	if len(p) == 0 {
		return 0, errors.New(errTextBadPacket)
	}
	config := int(p[0] >> 3)
	var frame time.Duration
	switch {
	case config < 12:
		frame = silkFrameDurations[config%len(silkFrameDurations)]
	case config < 16:
		frame = hybridFrameDurations[config%len(hybridFrameDurations)]
	default:
		frame = celtFrameDurations[config%len(celtFrameDurations)]
	}
	switch p[0] & opusFrameCodes {
	case 0:
		return frame, nil
	case 1, 2:
		return 2 * frame, nil
	default:
		if len(p) < 2 || p[1]&opusCountMask == 0 {
			return 0, errors.New(errTextBadPacket)
		}
		return frame * time.Duration(p[1]&opusCountMask), nil
	}
}
