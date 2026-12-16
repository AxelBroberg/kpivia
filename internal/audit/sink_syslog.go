// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package audit

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SyslogSink sends each event as an RFC 5424 message whose MSG is the
// event's JSON. TCP and TLS use octet-counting framing (RFC 6587 and
// RFC 5425); UDP sends one datagram per event (RFC 5426), which suits only
// small events on reliable networks.
type SyslogSink struct {
	network  string // "tcp", "tls" or "udp"
	addr     string
	tlsConf  *tls.Config
	hostname string
	procID   string
	dial     func(ctx context.Context) (net.Conn, error)

	mu   sync.Mutex
	conn net.Conn
}

// syslog facility 10 (authpriv: security/authorisation messages).
const syslogFacility = 10

// NewSyslogSink parses an address such as tcp+tls://siem.example.com:6514,
// tcp://10.0.0.5:601 or udp://10.0.0.5:514.
func NewSyslogSink(rawURL string) (*SyslogSink, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || u.Port() == "" {
		return nil, errors.New("syslog address must look like tcp+tls://host:port, tcp://host:port or udp://host:port")
	}
	s := &SyslogSink{addr: u.Host, procID: strconv.Itoa(os.Getpid()), hostname: "-"}
	if h, err := os.Hostname(); err == nil && h != "" {
		s.hostname = printableASCII(h, 255)
	}
	switch u.Scheme {
	case "tcp+tls", "tls":
		s.network = "tls"
		s.tlsConf = &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}
	case "tcp":
		s.network = "tcp"
	case "udp":
		s.network = "udp"
	default:
		return nil, fmt.Errorf("syslog scheme %q not supported: use tcp+tls, tcp or udp", u.Scheme)
	}
	s.dial = func(ctx context.Context) (net.Conn, error) {
		d := &net.Dialer{Timeout: 10 * time.Second}
		if s.network == "tls" {
			return (&tls.Dialer{NetDialer: d, Config: s.tlsConf}).DialContext(ctx, "tcp", s.addr)
		}
		return d.DialContext(ctx, s.network, s.addr)
	}
	return s, nil
}

// Name implements Sink.
func (s *SyslogSink) Name() string { return "syslog" }

// format returns the RFC 5424 message for e.
func (s *SyslogSink) format(e Exported) ([]byte, error) {
	body, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	severity := 5 // notice
	if e.Outcome != string(Success) {
		severity = 4 // warning
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<%d>1 %s %s kpivia %s %s - ",
		syslogFacility*8+severity,
		e.OccurredAt.UTC().Format("2006-01-02T15:04:05.000000Z07:00"),
		s.hostname, s.procID, printableASCII(e.Action, 32))
	b.WriteString("\uFEFF") // BOM: MSG is UTF-8
	b.Write(body)
	return []byte(b.String()), nil
}

// printableASCII keeps characters 33 to 126, as RFC 5424 header fields
// require, and truncates to n.
func printableASCII(s string, n int) string {
	var b strings.Builder
	for i := 0; i < len(s) && b.Len() < n; i++ {
		if s[i] >= 33 && s[i] <= 126 {
			b.WriteByte(s[i])
		}
	}
	if b.Len() == 0 {
		return "-"
	}
	return b.String()
}

// Send implements Sink.
func (s *SyslogSink) Send(ctx context.Context, events []Exported) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		c, err := s.dial(ctx)
		if err != nil {
			return fmt.Errorf("syslog: %w", err)
		}
		s.conn = c
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = s.conn.SetWriteDeadline(dl)
	}
	for _, e := range events {
		msg, err := s.format(e)
		if err != nil {
			return err
		}
		if s.network != "udp" {
			msg = append([]byte(strconv.Itoa(len(msg))+" "), msg...)
		}
		if _, err := s.conn.Write(msg); err != nil {
			_ = s.conn.Close()
			s.conn = nil
			return fmt.Errorf("syslog: %w", err)
		}
	}
	return nil
}

// Close implements Sink.
func (s *SyslogSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil
	}
	err := s.conn.Close()
	s.conn = nil
	return err
}
