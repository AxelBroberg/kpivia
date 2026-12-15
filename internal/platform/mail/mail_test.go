package mail

import (
	"bufio"
	"net"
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
