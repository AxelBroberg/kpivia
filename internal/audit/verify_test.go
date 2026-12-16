// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// buildChain returns n valid, linked records and their personal data.
func buildChain(n int) ([]*record, []*personal) {
	recs := make([]*record, n)
	pers := make([]*personal, n)
	prev := GenesisHash
	for i := range n {
		p := &personal{Salt: []byte("0123456789abcdef"), ActorName: "ada", ClientIP: "192.0.2.1"}
		r := &record{
			Seq: int64(i + 1), ID: uuid.New(), ActorType: "user", ActorID: "u1",
			Action: "auth.login", Outcome: "success", Details: "{}",
			PersonalDigest: p.digest(), PrevHash: prev,
		}
		r.Hash = r.computeHash(prev)
		prev = r.Hash
		recs[i], pers[i] = r, p
	}
	return recs, pers
}

func run(recs []*record, pers []*personal, headSeq int64, headHash []byte) Report {
	v := newVerifier()
	for i, r := range recs {
		v.check(r, pers[i])
	}
	return v.finish(headSeq, headHash)
}

func TestVerifier(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// tamper changes the chain and returns the head to verify against.
		tamper func(recs []*record, pers []*personal) ([]*record, []*personal, int64, []byte)
		// want is a substring of the first problem, or "" for a valid chain.
		want string
	}{
		{"intact", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			return r, p, 5, r[4].Hash
		}, ""},
		{"edited field", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			r[2].Outcome = "denied"
			return r, p, 5, r[4].Hash
		}, "seq 3: hash mismatch"},
		{"edited details", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			r[0].Details = `{"x":1}`
			return r, p, 5, r[4].Hash
		}, "seq 1: hash mismatch"},
		{"edit with recomputed hash", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			r[1].ActorID = "mallory"
			r[1].Hash = r[1].computeHash(r[1].PrevHash)
			return r, p, 5, r[4].Hash
		}, "seq 3: prev_hash does not match"},
		{"deleted middle event", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			return append(r[:2:2], r[3:]...), append(p[:2:2], p[3:]...), 5, r[4].Hash
		}, "seq 4: expected sequence number 3"},
		{"deleted tail", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			return r[:3], p[:3], 5, r[4].Hash
		}, "seq 5: chain head"},
		{"deleted tail and head rewound", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			// Undetectable from the database alone; caught by comparing with
			// an exported head. Here: consistent, so valid.
			return r[:3], p[:3], 3, r[2].Hash
		}, ""},
		{"deleted first event", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			return r[1:], p[1:], 5, r[4].Hash
		}, "seq 2: expected sequence number 1"},
		{"swapped events", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			r[1], r[2] = r[2], r[1]
			return r, p, 5, r[4].Hash
		}, "seq 3: expected sequence number 2"},
		{"pseudonymised", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			p[1] = nil
			return r, p, 5, r[4].Hash
		}, ""},
		{"edited personal data", func(r []*record, p []*personal) ([]*record, []*personal, int64, []byte) {
			p[3].ClientIP = "203.0.113.9"
			return r, p, 5, r[4].Hash
		}, "seq 4: personal data does not match"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			recs, pers, seq, hash := tt.tamper(buildChain(5))
			rep := run(recs, pers, seq, hash)
			if tt.want == "" {
				if !rep.OK() {
					t.Fatalf("problems: %v", rep.Problems)
				}
				return
			}
			if rep.OK() {
				t.Fatalf("tampering not detected")
			}
			if got := rep.Problems[0].String(); !strings.Contains(got, tt.want) {
				t.Errorf("first problem %q, want %q (all: %v)", got, tt.want, rep.Problems)
			}
		})
	}
}

func TestVerifierEmptyChain(t *testing.T) {
	t.Parallel()
	if rep := newVerifier().finish(0, GenesisHash); !rep.OK() {
		t.Errorf("empty chain: %v", rep.Problems)
	}
}

func TestVerifierCountsPseudonymised(t *testing.T) {
	t.Parallel()
	recs, pers := buildChain(3)
	pers[0], pers[2] = nil, nil
	rep := run(recs, pers, 3, recs[2].Hash)
	if !rep.OK() || rep.Pseudonymised != 2 || rep.Events != 3 {
		t.Errorf("report %+v", rep)
	}
}

func TestReportCapsProblems(t *testing.T) {
	t.Parallel()
	var rep Report
	for range maxProblems + 5 {
		rep.add(1, "x")
	}
	if len(rep.Problems) != maxProblems || rep.ProblemCount != maxProblems+5 {
		t.Errorf("problems %d, count %d", len(rep.Problems), rep.ProblemCount)
	}
}

func TestVerifierStartsAfterCheckpoint(t *testing.T) {
	t.Parallel()
	recs, pers := buildChain(5)
	v := newVerifier()
	v.startAfter(2, recs[1].Hash)
	for i := 2; i < 5; i++ {
		v.check(recs[i], pers[i])
	}
	if rep := v.finish(5, recs[4].Hash); !rep.OK() || rep.PrunedThrough != 2 || rep.Events != 3 {
		t.Errorf("report %+v", rep)
	}
	// A checkpoint that does not match the next event is reported.
	v = newVerifier()
	v.startAfter(2, recs[0].Hash)
	for i := 2; i < 5; i++ {
		v.check(recs[i], pers[i])
	}
	if rep := v.finish(5, recs[4].Hash); rep.OK() {
		t.Error("wrong checkpoint accepted")
	}
}
