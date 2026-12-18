// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package license

import (
	"context"
	"errors"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func manager(t *testing.T, plan Plan, extra []string, c *clock) *Manager {
	t.Helper()
	pub, priv := keypair(t)
	cl := claims()
	cl.Plan = plan
	cl.Features = extra
	cl.NotBefore = c.t.Add(-time.Hour).Unix()
	cl.Expires = c.t.Add(10 * 24 * time.Hour).Unix()
	return NewManager(sign(t, priv, "k1", cl), Keyring{"k1": pub}, "", c.now)
}

func TestCommunityHasNoPaidFeatures(t *testing.T) {
	for name, m := range map[string]*Manager{"nil": nil, "empty": NewManager("", nil, "", nil)} {
		s := m.Snapshot()
		if s.Status != StatusCommunity || s.Plan != PlanCommunity || len(s.Features) != 0 {
			t.Errorf("%s: %+v", name, s)
		}
		if m.Has(FeatureBusiness) {
			t.Errorf("%s: business feature on", name)
		}
	}
}

func TestPlanDefaults(t *testing.T) {
	c := &clock{now}
	b := manager(t, PlanBusiness, nil, c)
	if !b.Has(FeatureBusiness) || b.Has(FeatureEnterprise) {
		t.Errorf("business: %v", b.Snapshot().Features)
	}
	e := manager(t, PlanEnterprise, nil, c)
	if !e.Has(FeatureBusiness) || !e.Has(FeatureEnterprise) {
		t.Errorf("enterprise: %v", e.Snapshot().Features)
	}
	// A listed feature adds to the plan; unknown identifiers are ignored.
	x := manager(t, PlanBusiness, []string{string(FeatureEnterprise), "from_the_future"}, c)
	if !x.Has(FeatureEnterprise) || len(x.Snapshot().Features) != 2 {
		t.Errorf("extra: %v", x.Snapshot().Features)
	}
}

func TestExpiryGrace(t *testing.T) {
	c := &clock{now}
	m := manager(t, PlanBusiness, nil, c)
	exp := now.Add(10 * 24 * time.Hour)
	for name, tc := range map[string]struct {
		at     time.Time
		status Status
		on     bool
		plan   Plan
	}{
		"active":            {now, StatusActive, true, PlanBusiness},
		"within skew":       {exp.Add(ClockSkew), StatusActive, true, PlanBusiness},
		"grace begins":      {exp.Add(ClockSkew + time.Second), StatusGrace, true, PlanBusiness},
		"grace last moment": {exp.Add(GracePeriod), StatusGrace, true, PlanBusiness},
		"expired":           {exp.Add(GracePeriod + time.Second), StatusExpired, false, PlanCommunity},
		"long expired":      {exp.Add(365 * 24 * time.Hour), StatusExpired, false, PlanCommunity},
		"not yet valid":     {now.Add(-3 * time.Hour).Add(-ClockSkew), StatusNotYetValid, false, PlanCommunity},
	} {
		c.t = tc.at
		s := m.Snapshot()
		if s.Status != tc.status || s.Has(FeatureBusiness) != tc.on || s.Plan != tc.plan {
			t.Errorf("%s: status=%s plan=%s features=%v", name, s.Status, s.Plan, s.Features)
		}
		if !s.GraceEnds.Equal(exp.Add(GracePeriod)) || s.LicenseID != "lic-1" {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestStartedExpiredStaysInGrace(t *testing.T) {
	// A server restarted during the grace period still verifies the key.
	pub, priv := keypair(t)
	cl := claims()
	cl.NotBefore = now.Add(-60 * 24 * time.Hour).Unix()
	cl.Expires = now.Add(-5 * 24 * time.Hour).Unix()
	m := NewManager(sign(t, priv, "k1", cl), Keyring{"k1": pub}, "", (&clock{now}).now)
	if s := m.Snapshot(); s.Status != StatusGrace || !s.Has(FeatureBusiness) {
		t.Fatalf("%+v", s)
	}
}

func TestInvalidKeysGrantNothing(t *testing.T) {
	c := &clock{now}
	pub, priv := keypair(t)
	otherPub, _ := keypair(t)
	good := sign(t, priv, "k1", claims())
	cl := claims()
	cl.InstanceID = "inst-1"
	bound := sign(t, priv, "k1", cl)
	for name, tc := range map[string]struct {
		m      *Manager
		reason string
	}{
		"garbage":    {NewManager("garbage", Keyring{"k1": pub}, "", c.now), "malformed"},
		"bad sig":    {NewManager(good, Keyring{"k1": otherPub}, "", c.now), "bad_signature"},
		"unknown":    {NewManager(good, Keyring{"k2": pub}, "", c.now), "unknown_key"},
		"other inst": {NewManager(bound, Keyring{"k1": pub}, "inst-2", c.now), "other_instance"},
	} {
		s := tc.m.Snapshot()
		if s.Status != StatusInvalid || s.Reason != tc.reason || s.Plan != PlanCommunity || len(s.Features) != 0 {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestRequire(t *testing.T) {
	c := &clock{now}
	m := manager(t, PlanBusiness, nil, c)
	ctx := WithManager(context.Background(), m)
	if err := Require(ctx, FeatureBusiness); err != nil {
		t.Fatal(err)
	}
	err := Require(ctx, FeatureEnterprise)
	var le *LockedError
	if !errors.Is(err, ErrFeatureLocked) || !errors.As(err, &le) || le.RequiredPlan != PlanEnterprise || le.Status != StatusActive {
		t.Fatalf("err = %v", err)
	}
	// No manager in the context: locked, as Community.
	if err := Require(context.Background(), FeatureBusiness); !errors.Is(err, ErrFeatureLocked) {
		t.Fatalf("no manager: %v", err)
	}
	// Unknown features are never granted by a plan.
	if err := Require(ctx, Feature("nope")); !errors.Is(err, ErrFeatureLocked) {
		t.Fatalf("unknown feature: %v", err)
	}
	// After the grace period the same context is locked.
	c.t = now.Add(60 * 24 * time.Hour)
	if err := Require(ctx, FeatureBusiness); !errors.Is(err, ErrFeatureLocked) {
		t.Fatalf("expired: %v", err)
	}
}

func TestCatalogue(t *testing.T) {
	if f, ok := ParseFeature("business_features"); !ok || f != FeatureBusiness {
		t.Fatal("parse")
	}
	if _, ok := ParseFeature("saml"); ok {
		t.Fatal("released features must not be in the catalogue")
	}
	if len(Features()) != len(catalogue) {
		t.Fatal("Features")
	}
	for _, f := range Features() {
		if !f.MinPlan().Valid() {
			t.Errorf("%s has no plan", f)
		}
	}
}

func TestSignReport(t *testing.T) {
	c := &clock{t: now}
	m := manager(t, PlanBusiness, nil, c)
	payload := []byte(`{"namedUsers":3}`)
	sig, ok := m.SignReport(payload)
	if !ok || sig == "" {
		t.Fatal("a licensed manager signs reports")
	}
	if !VerifyReport(m.token, payload, sig) {
		t.Fatal("the issuer verifies the report with the license key")
	}
	if VerifyReport(m.token, []byte(`{"namedUsers":2}`), sig) {
		t.Fatal("a changed report must not verify")
	}
	if VerifyReport("other-key", payload, sig) {
		t.Fatal("another license key must not verify")
	}
	if _, ok := (*Manager)(nil).SignReport(payload); ok {
		t.Fatal("Community cannot sign")
	}
	if _, ok := NewManager("", nil, "", nil).SignReport(payload); ok {
		t.Fatal("no key, no signature")
	}
}

func TestReplaceAndCheck(t *testing.T) {
	pub, priv := keypair(t)
	keys := Keyring{"k1": pub}
	c := &clock{t: now}
	m := NewManager("", keys, "inst-1", c.now)
	if m.Snapshot().Status != StatusCommunity {
		t.Fatal("starts as Community")
	}
	cl := claims()
	cl.Plan = PlanEnterprise
	tok := sign(t, priv, "k1", cl)

	snap, err := m.Check(tok)
	if err != nil || snap.Plan != PlanEnterprise || snap.Status != StatusActive {
		t.Fatalf("Check = %+v, %v", snap, err)
	}
	if m.Snapshot().Plan != PlanCommunity {
		t.Fatal("Check must not install the key")
	}
	m.Replace("  " + tok + "\n")
	if got := m.Snapshot(); got.Plan != PlanEnterprise || got.LicenseID != "lic-1" {
		t.Fatalf("after Replace: %+v", got)
	}
	if _, ok := m.SignReport([]byte("x")); !ok {
		t.Fatal("a replaced key signs reports")
	}

	for name, bad := range map[string]string{"garbage": "not-a-key", "empty": "  "} {
		if _, err := m.Check(bad); !errors.Is(err, ErrKeyRejected) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	other, otherPriv := keypair(t)
	_ = other
	if _, err := m.Check(sign(t, otherPriv, "k1", cl)); rejectionReason(err) != "bad_signature" {
		t.Fatalf("foreign signature: %v", err)
	}
	bound := claims()
	bound.InstanceID = "inst-2"
	if _, err := m.Check(sign(t, priv, "k1", bound)); rejectionReason(err) != "other_instance" {
		t.Fatalf("other instance: %v", err)
	}
	old := claims()
	old.NotBefore = now.Add(-100 * 24 * time.Hour).Unix()
	old.Expires = now.Add(-60 * 24 * time.Hour).Unix()
	if _, err := m.Check(sign(t, priv, "k1", old)); rejectionReason(err) != "expired" {
		t.Fatalf("expired beyond grace: %v", err)
	}
	if snap := m.Snapshot(); snap.Plan != PlanEnterprise {
		t.Fatal("rejected keys leave the installed license alone")
	}

	m.Replace("")
	if m.Snapshot().Status != StatusCommunity {
		t.Fatal("empty returns to Community")
	}
	if _, ok := m.SignReport([]byte("x")); ok {
		t.Fatal("no key, no signature")
	}
}

func rejectionReason(err error) string {
	var ke *KeyError
	if errors.As(err, &ke) {
		return ke.Reason
	}
	return ""
}
