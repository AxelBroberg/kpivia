// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package mail

import (
	"bufio"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP accepts one message without TLS or auth and returns its DATA.
func fakeSMTP(t *testing.T) (addr string, got func() string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	var data strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		r := bufio.NewReader(c)
		w := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
		w("220 fake")
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					w("250 ok")
					continue
				}
				mu.Lock()
				data.WriteString(line)
				mu.Unlock()
				continue
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"):
				w("250 fake")
			case cmd == "DATA":
				inData = true
				w("354 go")
			case cmd == "QUIT":
				w("221 bye")
				return
			default:
				w("250 ok")
			}
		}
	}()
	return ln.Addr().String(), func() string {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		mu.Lock()
		defer mu.Unlock()
		return data.String()
	}
}

func TestSendPlain(t *testing.T) {
	addr, got := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	var p int
	for _, c := range port {
		p = p*10 + int(c-'0')
	}
	s, err := NewSMTP(Config{Host: host, Port: p, From: "Kpivia <noreply@example.com>", TLS: TLSNone})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), Message{To: "ada@example.com", Subject: "Välkommen", Text: "Hello\nworld"}); err != nil {
		t.Fatal(err)
	}
	msg := got()
	for _, want := range []string{"To: <ada@example.com>", "Subject: =?utf-8?q?V=C3=A4lkommen?=", "\r\n\r\nHello\r\nworld\r\n"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
}

func TestHeaderInjection(t *testing.T) {
	s, err := NewSMTP(Config{Host: "localhost", Port: 25, From: "noreply@example.com", TLS: TLSNone})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), Message{To: "a@example.com\r\nBcc: x@evil.test", Subject: "x"}); err == nil {
		t.Error("recipient with CRLF accepted")
	}
	if err := s.Send(t.Context(), Message{To: "a@example.com", Subject: "x\r\nBcc: x@evil.test"}); err == nil {
		t.Error("subject with CRLF accepted")
	}
}

func TestStartTLSRequired(t *testing.T) {
	addr, _ := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	var p int
	for _, c := range port {
		p = p*10 + int(c-'0')
	}
	s, _ := NewSMTP(Config{Host: host, Port: p, From: "noreply@example.com", TLS: TLSStartTLS})
	if err := s.Send(t.Context(), Message{To: "a@example.com", Subject: "x"}); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("err = %v", err)
	}
}

func TestAttachments(t *testing.T) {
	s, _ := NewSMTP(Config{Host: "localhost", Port: 25, From: "noreply@example.com", TLS: TLSNone})
	to, _ := mail.ParseAddress("a@example.com")
	raw, err := s.render(to, Message{To: "a@example.com", Subject: "Report", Text: "hi", Attachments: []Attachment{
		{Name: "r.csv", ContentType: "text/csv", Data: []byte("a,b\n1,2\n")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	mt, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/mixed" {
		t.Fatalf("content type %q, %v", mt, err)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	var names []string
	for {
		p, err := mr.NextPart()
		if err != nil {
			break
		}
		names = append(names, p.FileName())
		if p.FileName() != "" {
			dec, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, p))
			if string(dec) != "a,b\n1,2\n" {
				t.Errorf("attachment = %q", dec)
			}
		}
	}
	if len(names) != 2 || names[1] != "r.csv" {
		t.Errorf("parts = %v", names)
	}
	for _, bad := range []string{"", "a\r\nX: y", "../x", `a"b`} {
		if _, err := s.render(to, Message{To: "a@example.com", Subject: "x", Attachments: []Attachment{{Name: bad, ContentType: "text/csv"}}}); err == nil {
			t.Errorf("attachment name %q accepted", bad)
		}
	}
	if _, err := s.render(to, Message{To: "a@example.com", Subject: "x", Attachments: []Attachment{{Name: "a.csv", ContentType: "text/csv\r\nX: y"}}}); err == nil {
		t.Error("content type with CRLF accepted")
	}
}
