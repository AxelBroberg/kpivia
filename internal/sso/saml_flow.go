// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/crewjam/saml"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/sso/queries"
)

func init() {
	// A small allowance for clock differences between the identity provider
	// and Kpivia (the library default is three minutes).
	saml.MaxClockSkew = time.Minute
}

// maxSAMLResponseBytes bounds the base64 SAMLResponse of an ACS request.
const maxSAMLResponseBytes = 512 << 10

// Well-known attribute names tried when none is configured.
var (
	emailAttributes = []string{
		"email", "mail", "emailaddress", "urn:oid:0.9.2342.19200300.100.1.3",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress",
	}
	nameAttributes = []string{
		"displayname", "name", "cn", "urn:oid:2.16.840.1.113730.3.1.241",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name",
	}
	givenNameAttributes = []string{"givenname", "firstname", "urn:oid:2.5.4.42", "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/givenname"}
	surnameAttributes   = []string{"sn", "surname", "lastname", "urn:oid:2.5.4.4", "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/surname"}
	groupsAttributes    = []string{
		"groups", "memberof", "ismemberof", "urn:oid:1.3.6.1.4.1.5923.1.5.1.1",
		"http://schemas.microsoft.com/ws/2008/06/identity/claims/groups",
		"http://schemas.xmlsoap.org/claims/group",
	}
	// mfaAttributes carry the authentication methods (Microsoft Entra ID).
	mfaAttributes = []string{"http://schemas.microsoft.com/claims/authnmethodsreferences"}
)

const (
	nameIDTransient = "urn:oasis:names:tc:SAML:2.0:nameid-format:transient"
	entraMultiAuthn = "http://schemas.microsoft.com/claims/multipleauthn"
)

// mfaClasses are authentication context classes that name a second factor.
var mfaClasses = []string{
	"urn:oasis:names:tc:SAML:2.0:ac:classes:MobileTwoFactorContract",
	"urn:oasis:names:tc:SAML:2.0:ac:classes:TimeSyncToken",
	entraMultiAuthn,
}

// SAML failure detail codes, recorded in the audit log next to the generic
// reason so that administrators can diagnose a configuration problem.
const (
	DetailSignature   = "signature"
	DetailExpired     = "expired"
	DetailNotYetValid = "not_yet_valid"
	DetailIssuer      = "issuer"
	DetailAudience    = "audience"
	DetailDestination = "destination"
	DetailRequestID   = "in_response_to"
	DetailReplay      = "replay"
	DetailMalformed   = "malformed"
	DetailStatus      = "status"
	DetailSubject     = "subject"
	DetailOther       = "other"
)

func samlDetail(err error) string {
	var bad saml.ErrBadStatus
	switch {
	case errors.As(err, &bad):
		return DetailStatus
	case errors.Is(err, saml.ErrAssertionReplayed):
		return DetailReplay
	case errors.Is(err, saml.ErrInvalidSignature),
		// The library's error for a response without any signature has no
		// sentinel: an unsigned response is a signature failure.
		strings.Contains(err.Error(), "signature element not present"):
		return DetailSignature
	case errors.Is(err, saml.ErrExpired):
		return DetailExpired
	case errors.Is(err, saml.ErrNotYetValid):
		return DetailNotYetValid
	case errors.Is(err, saml.ErrIssuerMismatch):
		return DetailIssuer
	case errors.Is(err, saml.ErrAudienceMismatch):
		return DetailAudience
	case errors.Is(err, saml.ErrDestinationMismatch):
		return DetailDestination
	case errors.Is(err, saml.ErrRequestIDMismatch):
		return DetailRequestID
	case errors.Is(err, saml.ErrMalformedMessage), errors.Is(err, saml.ErrMissingElement):
		return DetailMalformed
	}
	return DetailOther
}

// serviceProvider builds the library's service provider for p. The
// identity provider's keys come from the stored configuration only, never
// from the message.
func (s *Service) serviceProvider(p SAMLProvider, replay saml.AssertionReplayCache) (*saml.ServiceProvider, error) {
	meta, err := url.Parse(s.SPMetadataURL())
	if err != nil {
		return nil, err
	}
	acs, err := url.Parse(s.ACSURL())
	if err != nil {
		return nil, err
	}
	kds := make([]saml.KeyDescriptor, 0, len(p.Certificates))
	for _, c := range p.Certificates {
		var body strings.Builder
		for _, line := range strings.Split(c.PEM, "\n") {
			if line != "" && !strings.HasPrefix(line, "-----") {
				body.WriteString(line)
			}
		}
		kds = append(kds, saml.KeyDescriptor{Use: "signing", KeyInfo: saml.KeyInfo{X509Data: saml.X509Data{
			X509Certificates: []saml.X509Certificate{{Data: body.String()}},
		}}})
	}
	return &saml.ServiceProvider{
		EntityID: s.SPEntityID(), MetadataURL: *meta, AcsURL: *acs,
		IDPMetadata: &saml.EntityDescriptor{
			EntityID: p.IDPEntityID,
			IDPSSODescriptors: []saml.IDPSSODescriptor{{
				SSODescriptor: saml.SSODescriptor{RoleDescriptor: saml.RoleDescriptor{
					ProtocolSupportEnumeration: "urn:oasis:names:tc:SAML:2.0:protocol", KeyDescriptors: kds,
				}},
				SingleSignOnServices: []saml.Endpoint{{Binding: saml.HTTPRedirectBinding, Location: p.SSOURL}},
			}},
		},
		AuthnNameIDFormat:           saml.NameIDFormat(nameIDURN(p.NameIDFormat)),
		SendUnspecifiedNameIDFormat: p.NameIDFormat == NameIDUnspecified,
		RejectSHA1Signatures:        true,
		RejectUnknownConditions:     true,
		RequireSignedResponseForCBC: true,
		LimitRelayStateLength:       true,
		ReplayCache:                 replay,
		// AllowIDPInitiated stays false: every response must answer a
		// request this server issued.
	}, nil
}

// StartSAML creates a pending login and returns the identity provider's
// URL carrying an AuthnRequest (HTTP-Redirect binding). redirect is the
// same-origin path to return to after sign-in.
func (s *Service) StartSAML(ctx context.Context, providerID uuid.UUID, redirect string) (*StartResult, error) {
	if !s.SAMLConfigured() {
		return nil, ErrUnavailable
	}
	if err := s.auth.AllowIP(ctx, "sso"); err != nil {
		return nil, err
	}
	row, err := s.q.GetSAMLProvider(ctx, providerID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !row.Enabled) {
		return nil, ErrUnavailable
	}
	if err != nil {
		return nil, err
	}
	p := toSAMLProvider(row)
	sp, err := s.serviceProvider(p, nil)
	if err != nil {
		return nil, err
	}
	req, err := sp.MakeAuthenticationRequest(p.SSOURL, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return nil, err
	}
	state, err := newSecret()
	if err != nil {
		return nil, err
	}
	target, err := req.Redirect(state, sp)
	if err != nil {
		return nil, err
	}
	_, _ = s.q.DeleteExpiredSAMLLoginStates(ctx)
	_, _ = s.q.DeleteExpiredSAMLAssertions(ctx)
	if err := s.q.CreateSAMLLoginState(ctx, queries.CreateSAMLLoginStateParams{
		ID: uuid.Must(uuid.NewV7()), StateHash: hashState(state), ProviderID: p.ID, RequestID: req.ID,
		RedirectTo: SafeRedirect(redirect), ExpiresAt: time.Now().Add(LoginTTL),
	}); err != nil {
		return nil, err
	}
	return &StartResult{URL: target.String(), State: state}, nil
}

// ACSInput is what the identity provider's POST to the ACS brings.
type ACSInput struct {
	// CookieState is the value of the SAML state cookie ("" if absent).
	CookieState string
	// RelayState and SAMLResponse are the form fields.
	RelayState, SAMLResponse string
}

// replayCache records assertion IDs in the database.
type replayCache struct {
	ctx      context.Context
	q        *queries.Queries
	provider uuid.UUID
	// err is a database failure, which must not be reported as a bad message.
	err error
}

func (r *replayCache) Consume(assertionID string, expiresAt time.Time) error {
	h := sha256.Sum256([]byte(assertionID))
	n, err := r.q.MarkSAMLAssertionSeen(r.ctx, queries.MarkSAMLAssertionSeenParams{
		ProviderID: r.provider, AssertionHash: h[:], ExpiresAt: expiresAt.Add(time.Minute),
	})
	if err != nil {
		r.err = err
		return err
	}
	if n == 0 {
		return saml.ErrAssertionReplayed
	}
	return nil
}

// verifySAML checks a decoded SAMLResponse against the provider's pinned
// configuration and the request this server issued (requestID), and returns
// the verified assertion. The destination is the configured ACS URL, never
// the request's Host header.
func (s *Service) verifySAML(p SAMLProvider, raw []byte, requestID string, replay saml.AssertionReplayCache) (*saml.Assertion, error) {
	if err := rejectDTD(raw); err != nil {
		return nil, saml.ErrMalformedMessage
	}
	sp, err := s.serviceProvider(p, replay)
	if err != nil {
		return nil, err
	}
	a, err := sp.ParseXMLResponse(raw, []string{requestID}, sp.AcsURL)
	if err != nil {
		var ire *saml.InvalidResponseError
		if errors.As(err, &ire) && ire.PrivateErr != nil {
			err = ire.PrivateErr
		}
		return nil, err
	}
	return a, nil
}

// ACS completes a SAML login. Every failure is a *Failure (or a
// *auth.RateLimitError); details stay in the audit log.
func (s *Service) ACS(ctx context.Context, in ACSInput) (*CallbackResult, error) {
	fail := func(pid uuid.UUID, code, detail string) error {
		return s.failedSAML(ctx, pid, nil, code, detail)
	}
	if err := s.auth.AllowIP(ctx, "sso"); err != nil {
		return nil, &Failure{Code: CodeRateLimited}
	}
	if !s.SAMLConfigured() {
		return nil, fail(uuid.Nil, CodeUnavailable, "")
	}
	if !sameState(in.CookieState, in.RelayState) {
		return nil, fail(uuid.Nil, CodeInvalidState, "")
	}
	st, err := s.q.ConsumeSAMLLoginState(ctx, hashState(in.RelayState)) // single use
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fail(uuid.Nil, CodeInvalidState, "")
	}
	if err != nil {
		return nil, err
	}
	row, err := s.q.GetSAMLProvider(ctx, st.ProviderID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !row.Enabled) {
		return nil, fail(st.ProviderID, CodeUnavailable, "")
	}
	if err != nil {
		return nil, err
	}
	p := toSAMLProvider(row)
	if in.SAMLResponse == "" || len(in.SAMLResponse) > maxSAMLResponseBytes {
		return nil, fail(p.ID, CodeIDPError, DetailMalformed)
	}
	raw, err := base64.StdEncoding.DecodeString(in.SAMLResponse)
	if err != nil {
		return nil, fail(p.ID, CodeTokenInvalid, DetailMalformed)
	}
	replay := &replayCache{ctx: ctx, q: s.q, provider: p.ID}
	assertion, err := s.verifySAML(p, raw, st.RequestID, replay)
	if err != nil {
		detail := samlDetail(err)
		logging.FromContext(ctx).WarnContext(ctx, "saml response rejected", "provider_id", p.ID.String(), "detail", detail)
		if replay.err != nil {
			return nil, replay.err
		}
		code := CodeTokenInvalid
		if detail == DetailStatus {
			code = CodeIDPError
		}
		return nil, fail(p.ID, code, detail)
	}
	id, err := MapAssertion(p, assertion)
	if err != nil {
		return nil, fail(p.ID, CodeTokenInvalid, DetailSubject)
	}
	return s.completeSignIn(ctx, auth.MethodSAML, p.policy(), id, st.RedirectTo)
}

func (s *Service) failedSAML(ctx context.Context, providerID uuid.UUID, u *auth.User, code, detail string) error {
	// failedAs records reason and method; the detail goes in through the
	// audit details of a second helper to keep OIDC's signature unchanged.
	return s.failedWith(ctx, auth.MethodSAML, providerID, u, code, detail)
}

// MapAssertion extracts an Identity from a verified assertion, using the
// provider's attribute mapping.
func MapAssertion(p SAMLProvider, a *saml.Assertion) (Identity, error) {
	var id Identity
	if a.Subject == nil || a.Subject.NameID == nil {
		return id, errNoSubject
	}
	nid := a.Subject.NameID
	if nid.Format == nameIDTransient {
		return id, errors.New("sso: transient NameID cannot identify a person")
	}
	want := nameIDURN(p.NameIDFormat)
	if p.NameIDFormat != NameIDUnspecified && nid.Format != "" && nid.Format != want && nid.Format != nameIDURN(NameIDUnspecified) {
		return id, errors.New("sso: unexpected NameID format")
	}
	attrs := attributesOf(a)
	nameID := cleanValue(nid.Value)
	subject := nameID
	if p.SubjectAttribute != "" {
		subject = first(attrs.find(p.SubjectAttribute))
	}
	if subject == "" || len(subject) > 255 {
		return id, errNoSubject
	}
	id.Subject = subject

	if p.EmailAttribute != "" {
		id.Email = first(attrs.find(p.EmailAttribute))
	} else {
		id.Email = first(attrs.find(emailAttributes...))
	}
	if id.Email == "" && (nid.Format == nameIDURN(NameIDEmailAddress) || nid.Format == "" || nid.Format == nameIDURN(NameIDUnspecified)) {
		id.Email = nameID
	}
	// The administrator vouches for the identity provider's addresses (or
	// not); SAML has no email_verified.
	id.EmailVerified = p.TrustEmail

	if p.NameAttribute != "" {
		id.Name = first(attrs.find(p.NameAttribute))
	} else if id.Name = first(attrs.find(nameAttributes...)); id.Name == "" {
		id.Name = strings.TrimSpace(first(attrs.find(givenNameAttributes...)) + " " + first(attrs.find(surnameAttributes...)))
	}
	if p.GroupsAttribute != "" {
		id.Groups = groupsFrom(attrs.find(p.GroupsAttribute))
	} else {
		id.Groups = groupsFrom(attrs.find(groupsAttributes...))
	}
	if p.TrustIDPMFA {
		id.MFAAsserted = assertsMFA(a, attrs)
	}
	return id, nil
}

func groupsFrom(values []string) []string {
	anys := make([]any, len(values))
	for i, v := range values {
		anys[i] = v
	}
	return stringsClaim(anys)
}

func assertsMFA(a *saml.Assertion, attrs attributeSet) bool {
	for _, st := range a.AuthnStatements {
		if ref := st.AuthnContext.AuthnContextClassRef; ref != nil {
			for _, c := range mfaClasses {
				if strings.TrimSpace(ref.Value) == c {
					return true
				}
			}
		}
	}
	for _, v := range attrs.find(mfaAttributes...) {
		if v == entraMultiAuthn || amrAssertsMFA([]string{v}) {
			return true
		}
	}
	return false
}

// attributeSet maps lower-cased attribute names (Name and FriendlyName) to
// their values.
type attributeSet map[string][]string

func attributesOf(a *saml.Assertion) attributeSet {
	out := attributeSet{}
	for _, st := range a.AttributeStatements {
		for _, at := range st.Attributes {
			var vals []string
			for _, v := range at.Values {
				if v.Nil {
					continue
				}
				if s := cleanValue(v.Value); s != "" {
					vals = append(vals, s)
				}
			}
			for _, k := range []string{at.Name, at.FriendlyName} {
				if k = strings.ToLower(strings.TrimSpace(k)); k != "" {
					out[k] = append(out[k], vals...)
				}
			}
		}
	}
	return out
}

func (a attributeSet) find(names ...string) []string {
	for _, n := range names {
		if v := a[strings.ToLower(strings.TrimSpace(n))]; len(v) > 0 {
			return v
		}
	}
	return nil
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

// cleanValue trims a text value and drops it when it is not valid UTF-8 or
// holds control characters (NUL, line breaks, ...).
func cleanValue(s string) string {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || len(s) > 2048 {
		return ""
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return s
}
