// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package passwords

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // SHA-1 is the lookup key of the HIBP range API and files, not a password hash
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func sha1Hex(password string) string {
	sum := sha1.Sum([]byte(password)) //nolint:gosec // see import
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// HIBP checks passwords against the Have I Been Pwned range API using
// k-anonymity: only the first 5 hex digits of the password's SHA-1 leave the
// host, and responses are padded so their size reveals nothing.
type HIBP struct {
	Client *http.Client
	// BaseURL defaults to https://api.pwnedpasswords.com/range/.
	BaseURL string
}

// Breached implements BreachChecker.
func (h HIBP) Breached(ctx context.Context, password string) (bool, error) {
	hash := sha1Hex(password)
	base := h.BaseURL
	if base == "" {
		base = "https://api.pwnedpasswords.com/range/"
	}
	client := h.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+hash[:5], nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Add-Padding", "true")
	req.Header.Set("User-Agent", "kpivia")
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HIBP range API: status %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 4<<20))
	for sc.Scan() {
		suffix, count, ok := strings.Cut(strings.TrimSpace(sc.Text()), ":")
		if ok && strings.EqualFold(suffix, hash[5:]) && count != "0" {
			return true, nil
		}
	}
	return false, sc.Err()
}

// File checks passwords against a local copy of the Pwned Passwords list
// (SHA-1, ordered by hash: lines "HASH" or "HASH:count", as produced by the
// official downloader). Nothing leaves the host. The file is searched with a
// binary search and never loaded into memory.
type File struct {
	f    *os.File
	size int64
}

// OpenFile opens a breached-password file.
func OpenFile(path string) (*File, error) {
	f, err := os.Open(path) //nolint:gosec // operator-supplied path
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &File{f: f, size: st.Size()}, nil
}

// Close closes the file.
func (b *File) Close() error { return b.f.Close() }

// Breached implements BreachChecker.
func (b *File) Breached(_ context.Context, password string) (bool, error) {
	target := []byte(sha1Hex(password))
	lo, hi := int64(0), b.size
	// Invariant: if present, the line containing target starts in [lo, hi).
	for lo < hi {
		mid := lo + (hi-lo)/2
		start, line, err := b.lineAfter(mid)
		if err != nil {
			return false, err
		}
		if line == nil { // no line starts at or after mid
			hi = mid
			continue
		}
		key := line
		if i := bytes.IndexByte(line, ':'); i >= 0 {
			key = line[:i]
		}
		switch c := bytes.Compare(bytes.ToUpper(key), target); {
		case c == 0:
			return true, nil
		case c < 0:
			lo = start + int64(len(line)) + 1
		default:
			hi = mid
		}
	}
	return false, nil
}

const maxLine = 128

// lineAfter returns the first complete line starting at or after off, where
// a line starts at offset 0 or after a newline.
func (b *File) lineAfter(off int64) (int64, []byte, error) {
	if off == 0 {
		return b.lineAt(0)
	}
	buf := make([]byte, maxLine*2)
	n, err := b.f.ReadAt(buf, off-1)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, nil, err
	}
	buf = buf[:n]
	i := bytes.IndexByte(buf, '\n')
	if i < 0 {
		return 0, nil, nil
	}
	return b.lineAt(off + int64(i))
}

func (b *File) lineAt(off int64) (int64, []byte, error) {
	if off >= b.size {
		return off, nil, nil
	}
	buf := make([]byte, maxLine)
	n, err := b.f.ReadAt(buf, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, nil, err
	}
	buf = buf[:n]
	if i := bytes.IndexByte(buf, '\n'); i >= 0 {
		buf = buf[:i]
	}
	return off, bytes.TrimRight(buf, "\r"), nil
}
