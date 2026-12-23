// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"
)

type sealer struct {
	aead cipher.AEAD
}

func newSealer(key []byte) (*sealer, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &sealer{aead: aead}, nil
}

func (s *sealer) seal(name string, v any) (string, error) {
	plain, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(nil, nil, plain, []byte(name))), nil
}

func (s *sealer) open(name, value string, v any) bool {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return false
	}
	plain, err := s.aead.Open(nil, nil, raw, []byte(name))
	if err != nil {
		return false
	}
	return json.Unmarshal(plain, v) == nil
}

type cookieJar struct {
	sealer *sealer
	prefix string
	path   string
	secure bool
}

func (c cookieJar) set(w http.ResponseWriter, name string, v any, maxAge time.Duration) error {
	value, err := c.sealer.seal(name, v)
	if err != nil {
		return err
	}
	http.SetCookie(w, c.cookie(name, value, int(maxAge.Seconds())))
	return nil
}

func (c cookieJar) get(r *http.Request, name string, v any) bool {
	ck, err := r.Cookie(c.prefix + name)
	return err == nil && c.sealer.open(name, ck.Value, v)
}

func (c cookieJar) clear(w http.ResponseWriter, name string) {
	http.SetCookie(w, c.cookie(name, "", -1))
}

func (c cookieJar) cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     c.prefix + name,
		Value:    value,
		Path:     c.path,
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
}
