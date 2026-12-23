// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
)

const (
	bindingParam    = "for"
	bindingName     = "mcpgw_for"
	bindingLifetime = time.Hour
)

type binding struct {
	Subject string `json:"sub"`
	Expires int64  `json:"exp"`
}

type access struct {
	Subject string
	Link    string
	CSRF    string
}

type managedHandler func(http.ResponseWriter, *http.Request, access)

func (p *Page) ConnectURL(subject string) (string, error) {
	value, err := p.sealer.seal(bindingName, binding{Subject: subject, Expires: p.now().Add(bindingLifetime).Unix()})
	if err != nil {
		return "", err
	}
	return p.URL() + "?" + url.Values{bindingParam: {value}}.Encode(), nil
}

func (p *Page) openLink(value string) (binding, bool) {
	var b binding
	if len(value) > 512 || !p.sealer.open(bindingName, value, &b) || b.Subject == "" || p.now().Unix() > b.Expires {
		return binding{}, false
	}
	return b, true
}

func (p *Page) requireLink(w http.ResponseWriter, link string) (binding, bool) {
	if link == "" {
		p.render(w, http.StatusBadRequest, notice(msgNoLink, ""))
		return binding{}, false
	}
	b, valid := p.openLink(link)
	if !valid {
		p.render(w, http.StatusBadRequest, notice(msgLinkRejected, ""))
	}
	return b, valid
}

func (p *Page) managedPage(h managedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.securityHeaders(w)
		link := r.URL.Query().Get(bindingParam)
		b, ok := p.requireLink(w, link)
		if !ok {
			return
		}
		s, ok := p.browser.session(r)
		if !ok || s.Subject != b.Subject {
			if ok {
				p.browser.endSession(w)
			}
			p.browser.beginLogin(w, r, link)
			return
		}
		h(w, r, access{Subject: s.Subject, Link: link, CSRF: s.CSRF})
	}
}

func (p *Page) managedPost(h managedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.securityHeaders(w)
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		parsed := r.ParseForm() == nil
		link := ""
		if parsed {
			link = r.PostForm.Get(bindingParam)
		}
		s, ok := p.browser.session(r)
		if !ok {
			if _, valid := p.openLink(link); !valid {
				p.render(w, http.StatusBadRequest, notice(msgLinkRejected, ""))
				return
			}
			p.render(w, http.StatusForbidden, notice(msgFormExpired, link))
			return
		}
		csrfMatches := parsed && subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(s.CSRF)) == 1
		if !csrfMatches || p.crossOrigin.Check(r) != nil {
			p.render(w, http.StatusForbidden, notice(msgFormExpired, link))
			return
		}
		if b, valid := p.openLink(link); !valid || b.Subject != s.Subject {
			p.logger.Info("instances page: post refused, no valid link for the account", "page_account", infrastructure.AccountLabel(s.Subject))
			http.Redirect(w, r, pageLink(link), http.StatusSeeOther)
			return
		}
		h(w, r, access{Subject: s.Subject, Link: link, CSRF: s.CSRF})
	}
}

func (p *Page) callback(w http.ResponseWriter, r *http.Request) {
	p.securityHeaders(w)
	ctx, cancel := context.WithTimeout(r.Context(), validationTimeout)
	defer cancel()
	subject, link, failure := p.browser.completeLogin(ctx, w, r)
	if failure != nil {
		p.render(w, failure.Status, notice(msgSignInFailed, failure.ReturnTo))
		return
	}
	b, valid := p.openLink(link)
	if !valid {
		p.render(w, http.StatusBadRequest, notice(msgLinkRejected, ""))
		return
	}
	if b.Subject != subject {
		p.logger.Info("instances page: signed in with another account than the link's",
			"page_account", infrastructure.AccountLabel(subject),
			"link_account", infrastructure.AccountLabel(b.Subject))
		p.render(w, http.StatusConflict, mismatch(link))
		return
	}
	if err := p.browser.startSession(w, subject); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, pageLink(link), http.StatusSeeOther)
}

func (p *Page) recoverSignIn(w http.ResponseWriter, r *http.Request) {
	p.securityHeaders(w)
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if r.ParseForm() != nil || p.crossOrigin.Check(r) != nil {
		p.render(w, http.StatusForbidden, notice(msgFormExpired, ""))
		return
	}
	link := r.PostForm.Get(bindingParam)
	if _, ok := p.requireLink(w, link); !ok {
		return
	}
	if err := p.browser.signOutAndReturn(w, r, link); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

func (p *Page) resume(w http.ResponseWriter, r *http.Request) {
	p.securityHeaders(w)
	link, ok := p.browser.resumeAfterSignOut(w, r)
	if !ok {
		p.render(w, http.StatusBadRequest, notice(msgSignInFailed, link))
		return
	}
	if _, ok := p.requireLink(w, link); !ok {
		return
	}
	p.browser.beginLogin(w, r, link)
}

func pageLink(link string) string {
	if link == "" {
		return pagePath
	}
	return pagePath + "?" + url.Values{bindingParam: {link}}.Encode()
}
