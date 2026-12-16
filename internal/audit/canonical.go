// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// HashSize is the length of an event hash in bytes.
const HashSize = sha256.Size

// GenesisHash is the prev_hash of the first event.
var GenesisHash = make([]byte, HashSize)

// formatV1 prefixes the canonical encoding; a new format gets a new prefix.
const formatV1 = "kpivia-audit-v1"

// record is an event as stored: the hashed fields plus chain metadata.
type record struct {
	Seq            int64
	ID             uuid.UUID
	OccurredAt     time.Time
	ActorType      string
	ActorID        string
	Action         string
	TargetType     string
	TargetID       string
	Outcome        string
	RequestID      string
	TraceID        string
	Details        string // canonical JSON object
	PersonalDigest string // hex, or ""
	PrevHash       []byte
	Hash           []byte
}

// canonical returns the v1 encoding of the hashed fields of r: the format
// tag followed by each field as a 4-byte big-endian length and its bytes.
// Length prefixes make the encoding unambiguous without escaping, and it
// depends on no serialisation library whose output could change.
// Timestamps are RFC 3339 in UTC with up to microsecond precision, which
// PostgreSQL's timestamptz stores exactly.
func (r *record) canonical() []byte {
	fields := []string{
		formatV1,
		strconv.FormatInt(r.Seq, 10),
		r.ID.String(),
		formatTime(r.OccurredAt),
		r.ActorType,
		r.ActorID,
		r.Action,
		r.TargetType,
		r.TargetID,
		r.Outcome,
		r.RequestID,
		r.TraceID,
		r.Details,
		r.PersonalDigest,
	}
	return lengthPrefixed(fields...)
}

// computeHash returns SHA-256(prev || canonical(r)).
func (r *record) computeHash(prev []byte) []byte {
	h := sha256.New()
	h.Write(prev)
	h.Write(r.canonical())
	return h.Sum(nil)
}

func lengthPrefixed(fields ...string) []byte {
	var b bytes.Buffer
	for _, f := range fields {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(f))) // #nosec G115 -- fields are bounded far below 4 GiB
		b.Write(n[:])
		b.WriteString(f)
	}
	return b.Bytes()
}

// normaliseTime is the precision and zone that PostgreSQL preserves.
func normaliseTime(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

func formatTime(t time.Time) string { return normaliseTime(t).Format(time.RFC3339Nano) }

// personal is the personal data of an event.
type personal struct {
	Salt      []byte
	ActorName string
	ClientIP  string
	UserAgent string
}

func (p personal) empty() bool { return p.ActorName == "" && p.ClientIP == "" && p.UserAgent == "" }

// digest returns the hex SHA-256 of the salt and the length-prefixed values.
func (p personal) digest() string {
	h := sha256.New()
	h.Write(lengthPrefixed(formatV1+"-personal", string(p.Salt), p.ActorName, p.ClientIP, p.UserAgent))
	return hex.EncodeToString(h.Sum(nil))
}

// encodeDetails returns the canonical JSON object for d: encoding/json
// sorts map keys, and the stored text is what gets hashed, so later
// re-encoding never matters. A nil map encodes as {}.
func encodeDetails(d map[string]any) (string, error) {
	if d == nil {
		return "{}", nil
	}
	b, err := json.Marshal(d)
	if err != nil {
		return "", fmt.Errorf("details: %w", err)
	}
	if len(b) > MaxDetailsBytes {
		return "", fmt.Errorf("details: %d bytes, more than %d", len(b), MaxDetailsBytes)
	}
	return string(b), nil
}

// truncate shortens s to at most n bytes on a UTF-8 boundary and replaces
// invalid UTF-8, which PostgreSQL text would reject.
func truncate(s string, n int) string {
	s = string(bytes.ToValidUTF8([]byte(s), []byte("�")))
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
