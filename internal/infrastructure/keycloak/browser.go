// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	sessionCookie = "mcpgw_session"
	loginCookie   = "mcpgw_login"
	resumeCookie  = "mcpgw_resume"
	loginLifetime = 10 * time.Minute
)

type browserAuth struct {
	oauth       oauth2.Config
	idTokens    *oidc.IDTokenVerifier
	cookies     cookieJar
	realmLogout string
	resumeURL   string
	sessionTTL  time.Duration
	logger      *slog.Logger
	now         func() time.Time
}

type browserSession struct {
	Subject string `json:"sub"`
	CSRF    string `json:"csrf"`
	Expires int64  `json:"exp"`
}

type loginTransaction struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Expires  int64  `json:"exp"`
	ReturnTo string `json:"for"`
}

type continuation struct {
	State    string `json:"state"`
	ReturnTo string `json:"for"`
	Expires  int64  `json:"exp"`
}

type loginFailure struct {
	Status   int
	ReturnTo string
}

func (a *browserAuth) session(r *http.Request) (browserSession, bool) {
	var s browserSession
	if !a.cookies.get(r, sessionCookie, &s) || s.Subject == "" || a.now().Unix() > s.Expires {
		return browserSession{}, false
	}
	return s, true
}

func (a *browserAuth) startSession(w http.ResponseWriter, subject string) error {
	return a.cookies.set(w, sessionCookie, browserSession{
		Subject: subject,
		CSRF:    rand.Text(),
		Expires: a.now().Add(a.sessionTTL).Unix(),
	}, a.sessionTTL)
}

func (a *browserAuth) endSession(w http.ResponseWriter) {
	a.cookies.clear(w, sessionCookie)
}

func (a *browserAuth) beginLogin(w http.ResponseWriter, r *http.Request, returnTo string) {
	txn := loginTransaction{
		State:    rand.Text(),
		Nonce:    rand.Text(),
		Verifier: oauth2.GenerateVerifier(),
		Expires:  a.now().Add(loginLifetime).Unix(),
		ReturnTo: returnTo,
	}
	if err := a.cookies.set(w, loginCookie, txn, loginLifetime); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	authURL := a.oauth.AuthCodeURL(txn.State, oidc.Nonce(txn.Nonce), oauth2.S256ChallengeOption(txn.Verifier))
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (a *browserAuth) completeLogin(ctx context.Context, w http.ResponseWriter, r *http.Request) (subject, returnTo string, failure *loginFailure) {
	var txn loginTransaction
	q := r.URL.Query()
	if !a.cookies.get(r, loginCookie, &txn) {
		a.cookies.clear(w, loginCookie)
		return "", "", &loginFailure{Status: http.StatusBadRequest}
	}
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(txn.State)) != 1 {
		return "", "", &loginFailure{Status: http.StatusBadRequest}
	}
	a.cookies.clear(w, loginCookie)
	if a.now().Unix() > txn.Expires {
		return "", "", &loginFailure{Status: http.StatusBadRequest}
	}
	if e := q.Get("error"); e != "" {
		a.logger.Info("instances page: sign-in not completed", "oauth_error", e)
		return "", "", &loginFailure{Status: http.StatusUnauthorized, ReturnTo: txn.ReturnTo}
	}
	token, err := a.oauth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(txn.Verifier))
	if err != nil {
		code := "transport"
		var rerr *oauth2.RetrieveError
		if errors.As(err, &rerr) {
			code = rerr.ErrorCode
		}
		a.logger.Warn("instances page: code exchange failed", "oauth_error", code)
		return "", "", &loginFailure{Status: http.StatusBadGateway, ReturnTo: txn.ReturnTo}
	}
	rawID, _ := token.Extra("id_token").(string)
	idToken, err := a.idTokens.Verify(ctx, rawID)
	if err != nil || idToken.Subject == "" || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(txn.Nonce)) != 1 {
		a.logger.Warn("instances page: ID token rejected", "error", err)
		return "", "", &loginFailure{Status: http.StatusUnauthorized, ReturnTo: txn.ReturnTo}
	}
	return idToken.Subject, txn.ReturnTo, nil
}

func (a *browserAuth) signOut(w http.ResponseWriter, r *http.Request) {
	a.cookies.clear(w, sessionCookie)
	a.cookies.clear(w, loginCookie)
	a.cookies.clear(w, resumeCookie)
	http.Redirect(w, r, a.realmLogout, http.StatusFound)
}

func (a *browserAuth) signOutAndReturn(w http.ResponseWriter, r *http.Request, returnTo string) error {
	c := continuation{State: rand.Text(), ReturnTo: returnTo, Expires: a.now().Add(loginLifetime).Unix()}
	if err := a.cookies.set(w, resumeCookie, c, loginLifetime); err != nil {
		return err
	}
	a.cookies.clear(w, sessionCookie)
	a.cookies.clear(w, loginCookie)
	logout := a.realmLogout + "&" + url.Values{"post_logout_redirect_uri": {a.resumeURL}, "state": {c.State}}.Encode()
	http.Redirect(w, r, logout, http.StatusSeeOther)
	return nil
}

func (a *browserAuth) resumeAfterSignOut(w http.ResponseWriter, r *http.Request) (returnTo string, ok bool) {
	var c continuation
	if !a.cookies.get(r, resumeCookie, &c) {
		a.cookies.clear(w, resumeCookie)
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("state")), []byte(c.State)) != 1 {
		return c.ReturnTo, false
	}
	a.cookies.clear(w, resumeCookie)
	return c.ReturnTo, a.now().Unix() <= c.Expires
}
