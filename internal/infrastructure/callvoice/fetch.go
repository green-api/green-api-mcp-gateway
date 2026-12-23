// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package callvoice

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"syscall"
)

var (
	errPrivateAddress = errors.New(errTextPrivate)
	cgnatRange        = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}
)

func NewFetchClient() *http.Client { return newFetchClient() }

func newFetchClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: dialTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if !isPublicIP(net.ParseIP(host)) {
				return errPrivateAddress
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: fetchTimeout,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: dialTimeout,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New(errTextRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New(errTextScheme)
			}
			return nil
		},
	}
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	blocked := ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() || cgnatRange.Contains(ip)
	return !blocked
}

func fetchAudio(ctx context.Context, client *http.Client, rawURL string) (*Audio, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New(errTextScheme)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errPrivateAddress) {
			return nil, errPrivateAddress
		}
		return nil, fmt.Errorf("download audio_url: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(errTextStatus, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAudioBytes+1))
	if err != nil {
		return nil, fmt.Errorf("download audio_url: %w", err)
	}
	if len(data) > maxAudioBytes {
		return nil, fmt.Errorf(errTextTooLarge, maxAudioBytes>>20)
	}
	audio, err := parseOggOpus(data)
	if err != nil {
		return nil, err
	}
	if audio.Duration > maxAudioDuration {
		return nil, fmt.Errorf(errTextTooLong, maxAudioDuration)
	}
	return audio, nil
}
