// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/datasource/netguard"
	"github.com/AxelBroberg/kpivia/internal/platform/mail"
	"github.com/AxelBroberg/kpivia/internal/scim"
	"github.com/AxelBroberg/kpivia/internal/sso"
)

// newAuth builds the authentication service from the configuration. It
// needs the database; without one, sign-in operations are unavailable.
func (a *App) newAuth() (*auth.Service, error) {
	if a.DB == nil {
		return nil, nil
	}
	c := a.Config
	cfg := auth.DefaultConfig()
	cfg.IdleTimeout = c.Auth.SessionIdleTimeout
	cfg.MaxAge = c.Auth.SessionMaxAge
	cfg.LockoutThreshold = c.Auth.LockoutThreshold
	cfg.PublicURL = c.PublicURL
	cfg.DefaultLanguage = c.DefaultLanguage
	cfg.TokenDefaultLifetime = c.Auth.TokenDefaultLifetime
	cfg.TokenMaxLifetime = c.Auth.TokenMaxLifetime

	policy := passwords.Policy{MinLength: c.Auth.PasswordMinLength}
	switch {
	case c.Auth.BreachedPasswordsFile != "":
		f, err := passwords.OpenFile(c.Auth.BreachedPasswordsFile)
		if err != nil {
			return nil, fmt.Errorf("KPIVIA_AUTH_BREACHED_PASSWORDS_FILE: %w", err)
		}
		a.closers = append(a.closers, f.Close)
		policy.Breach = f
	case c.Auth.HIBP:
		policy.Breach = passwords.HIBP{}
	}

	opts := []auth.Option{
		auth.WithAudit(a.Audit),
		auth.WithPasswordPolicy(policy),
		auth.WithLogger(a.Logger),
	}
	if a.authHasher != nil {
		opts = append(opts, auth.WithHasher(a.authHasher))
	}
	if c.SMTP.Enabled() {
		m, err := mail.NewSMTP(mail.Config{
			Host: c.SMTP.Host, Port: c.SMTP.Port, Username: c.SMTP.Username, Password: c.SMTP.Password,
			From: c.SMTP.From, TLS: mail.TLSMode(c.SMTP.TLS),
		})
		if err != nil {
			return nil, err
		}
		opts = append(opts, auth.WithMailer(a.brandedMail(m)))
	}
	if a.firstUserHook != nil {
		opts = append(opts, auth.WithFirstUserHook(a.firstUserHook))
	}
	if a.Crypto != nil {
		opts = append(opts, auth.WithCipher(a.Crypto))
	}
	if a.Authz != nil {
		az := a.Authz
		opts = append(opts, auth.WithPrivilegedCheck(func(ctx context.Context, id uuid.UUID) (bool, error) {
			return az.HoldsAny(ctx, id, authz.PrivilegedPermissions()...)
		}))
	}
	if a.AuthzService != nil {
		opts = append(opts, auth.WithUserDeleteHook(a.AuthzService.RemoveUser), auth.WithAdminGuard(a.AuthzService.WithAdminGuard))
	}
	if a.Seats != nil {
		opts = append(opts, auth.WithActivationGuard(a.Seats.Guard))
	}
	return auth.NewService(a.DB, cfg, opts...), nil
}

// WithPasswordHasher replaces the Argon2id hasher; tests use cheap
// parameters to stay fast.
func WithPasswordHasher(h *passwords.Hasher) Option {
	return func(a *App) { a.authHasher = h }
}

// WithFirstUserHook runs h in the transaction that creates the first user
// (first-run setup), for example to grant the Admin role.
func WithFirstUserHook(h auth.FirstUserHook) Option {
	return func(a *App) { a.firstUserHook = h }
}

// authMiddleware authenticates browser sessions. Cross-origin unsafe
// requests are rejected first (Sec-Fetch-Site / Origin), then sessions are
// resolved and their CSRF tokens checked.
func (a *App) authMiddleware(next http.Handler) http.Handler {
	if a.Auth == nil {
		return next
	}
	cop := http.NewCrossOriginProtection()
	// The identity provider posts the SAML response to the ACS from another
	// site, by design. It is protected by what the response proves instead:
	// an XML signature by the configured certificates, the state cookie that
	// ties it to the browser that started the sign-in, and the InResponseTo
	// of a request issued here (docs/adr/0020-saml-sso.md).
	cop.AddInsecureBypassPattern("POST " + auth.SAMLACSPath)
	h := cop.Handler(auth.Middleware(a.Auth, a.cookies())(next))
	// Only the API uses sessions; static files and probes skip the lookup.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) cookies() auth.Cookies { return auth.Cookies{Secure: a.Config.Auth.CookieSecure} }

// authSubject tells authz who is signed in, from the request's principal.
func authSubject(ctx context.Context) (authz.Subject, bool) {
	u, ok := auth.CurrentUser(ctx)
	if !ok {
		return authz.Subject{}, false
	}
	kind := authz.KindUser
	if u.Kind == auth.KindServiceAccount {
		kind = authz.KindServiceAccount
	}
	sub := authz.Subject{UserID: u.ID, Kind: kind}
	if p, _ := auth.PrincipalFrom(ctx); p.Scopes != nil {
		sub.Scopes = make([]authz.Permission, len(p.Scopes))
		for i, sc := range p.Scopes {
			sub.Scopes[i] = authz.Permission(sc)
		}
	}
	return sub, true
}

// newSSO builds the single sign-on service; nil without a database.
// Without KPIVIA_PUBLIC_URL or encryption keys it exists but reports SSO as
// unavailable.
func (a *App) newSSO() *sso.Service {
	txRec, ok := a.Audit.(sso.Auditor)
	if a.DB == nil || a.Auth == nil || a.AuthzService == nil || !ok {
		return nil
	}
	d := sso.Deps{
		DB: a.DB, Auth: a.Auth, Roles: a.AuthzService, Audit: txRec, Logger: a.Logger, PublicURL: a.Config.PublicURL,
		EmbedAudiences: a.Config.Embed.MicrosoftAudiences, EmbedScope: a.Config.Embed.MicrosoftScope,
	}
	allow, err := netguard.ParsePrefixes(a.Config.SSO.EgressAllow)
	if err != nil {
		a.Logger.Error("invalid KPIVIA_SSO_EGRESS_ALLOW; allowing no private ranges")
		allow = nil
	}
	d.EgressAllow = allow
	if a.Authz != nil {
		az := a.Authz
		d.Privileged = func(ctx context.Context, id uuid.UUID) (bool, error) {
			return az.HoldsAny(ctx, id, authz.PrivilegedPermissions()...)
		}
	}
	if a.SCIM != nil {
		d.Directory = a.SCIM
	}
	if a.Crypto != nil {
		d.Cipher = a.Crypto
	}
	return sso.New(d)
}

// newSCIM builds SCIM provisioning. It needs the database, people and groups.
func (a *App) newSCIM() *scim.Service {
	txRec, ok := a.Audit.(audit.TxRecorder)
	if a.DB == nil || a.Auth == nil || a.AuthzService == nil || a.Authz == nil || !ok {
		return nil
	}
	az := a.Authz
	return scim.New(scim.Deps{
		DB: a.DB, Users: a.Auth, Groups: a.AuthzService, Audit: txRec, PublicURL: a.Config.PublicURL,
		Privileged: func(ctx context.Context, id uuid.UUID) (bool, error) {
			return az.HoldsAny(ctx, id, authz.PrivilegedPermissions()...)
		},
	})
}
