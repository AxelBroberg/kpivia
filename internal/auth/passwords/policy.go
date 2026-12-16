// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package passwords

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

//go:embed common.txt.gz
var commonGz []byte

var (
	commonOnce sync.Once
	common     map[string]struct{}
)

func commonPasswords() map[string]struct{} {
	commonOnce.Do(func() {
		common = map[string]struct{}{}
		zr, err := gzip.NewReader(bytes.NewReader(commonGz))
		if err != nil {
			panic("passwords: embedded list: " + err.Error())
		}
		sc := bufio.NewScanner(zr)
		for sc.Scan() {
			common[sc.Text()] = struct{}{}
		}
		if err := sc.Err(); err != nil {
			panic("passwords: embedded list: " + err.Error())
		}
	})
	return common
}

// MaxLength is the longest accepted password in characters. It only guards
// against denial of service; passwords are never truncated.
const MaxLength = 256

// Reason explains why a password was rejected. The values are stable API
// codes; the UI translates them.
type Reason string

// Rejection reasons.
const (
	ReasonTooShort Reason = "too_short"
	ReasonTooLong  Reason = "too_long"
	ReasonCommon   Reason = "common"
	ReasonBreached Reason = "breached"
	ReasonContext  Reason = "context"
)

// RejectedError is returned by Policy.Check for an unacceptable password.
type RejectedError struct {
	Reason    Reason
	MinLength int
}

func (e *RejectedError) Error() string {
	switch e.Reason {
	case ReasonTooShort:
		return fmt.Sprintf("Password must be at least %d characters long.", e.MinLength)
	case ReasonTooLong:
		return fmt.Sprintf("Password must be at most %d characters long.", MaxLength)
	case ReasonCommon:
		return "This password is too common. Choose a longer or less predictable one."
	case ReasonBreached:
		return "This password has appeared in a data breach. Choose a different one."
	default:
		return "Password must not contain your name or email address."
	}
}

// BreachChecker reports whether a password is known from data breaches.
type BreachChecker interface {
	Breached(ctx context.Context, password string) (bool, error)
}

// Policy decides whether a new password is acceptable.
type Policy struct {
	MinLength int
	// Breach, if set, is consulted after the local checks. If it fails the
	// password is accepted (fail open) and the error is returned alongside
	// nil, so that an unreachable service does not block all password
	// changes; callers log it.
	Breach BreachChecker
}

// Check returns a *RejectedError if password is unacceptable. context lists
// user-specific words (email, name) that must not form the password.
// A non-nil error that is not a *RejectedError comes from the BreachChecker.
func (p Policy) Check(ctx context.Context, password string, context ...string) error {
	pw := norm.NFKC.String(password)
	n := utf8.RuneCountInString(pw)
	if n < p.MinLength {
		return &RejectedError{Reason: ReasonTooShort, MinLength: p.MinLength}
	}
	if n > MaxLength {
		return &RejectedError{Reason: ReasonTooLong}
	}
	lower := strings.ToLower(pw)
	if _, ok := commonPasswords()[lower]; ok || isTrivial(lower) {
		return &RejectedError{Reason: ReasonCommon}
	}
	for _, c := range context {
		for _, w := range contextWords(c) {
			// Reject when little is left once the word is removed.
			if strings.Contains(lower, w) && utf8.RuneCountInString(strings.ReplaceAll(lower, w, "")) < 8 {
				return &RejectedError{Reason: ReasonContext}
			}
		}
	}
	if p.Breach != nil {
		breached, err := p.Breach.Breached(ctx, password)
		if err != nil {
			return fmt.Errorf("breached-password check: %w", err)
		}
		if breached {
			return &RejectedError{Reason: ReasonBreached}
		}
	}
	return nil
}

// IsRejected reports whether err is a policy rejection.
func IsRejected(err error) (*RejectedError, bool) {
	var r *RejectedError
	ok := errors.As(err, &r)
	return r, ok
}

// isTrivial catches one repeated character and simple ascending sequences.
func isTrivial(s string) bool {
	if s == "" {
		return true
	}
	rs := []rune(s)
	same, asc := true, true
	for i := 1; i < len(rs); i++ {
		same = same && rs[i] == rs[0]
		asc = asc && rs[i] == rs[i-1]+1
	}
	return same || asc
}

// contextWords splits an email or name into words of at least 4 characters.
func contextWords(s string) []string {
	s = strings.ToLower(s)
	var out []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool {
		return r == '@' || r == '.' || r == ' ' || r == '-' || r == '_' || r == '+'
	}) {
		if utf8.RuneCountInString(w) >= 4 {
			out = append(out, w)
		}
	}
	return out
}
