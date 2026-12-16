// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"strconv"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

// sshServer runs a minimal SSH server that accepts one user key and
// forwards direct-tcpip channels.
type sshServer struct {
	addr      string
	hostKey   string // authorized_keys line
	clientPEM string
	opened    atomic.Int32
}

func newSSHServer(t *testing.T) *sshServer {
	t.Helper()
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	clientPub, clientPriv, _ := ed25519.GenerateKey(rand.Reader)
	clientSSHPub, _ := ssh.NewPublicKey(clientPub)
	block, err := ssh.MarshalPrivateKey(clientPriv, "")
	if err != nil {
		t.Fatal(err)
	}
	conf := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) == string(clientSSHPub.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		},
	}
	conf.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s := &sshServer{
		addr:      ln.Addr().String(),
		hostKey:   string(ssh.MarshalAuthorizedKey(hostSigner.PublicKey())),
		clientPEM: string(pem.EncodeToMemory(block)),
	}
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(nc, conf)
		}
	}()
	return s
}

func (s *sshServer) serve(nc net.Conn, conf *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(nc, conf)
	if err != nil {
		_ = nc.Close()
		return
	}
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		if nch.ChannelType() != "direct-tcpip" {
			_ = nch.Reject(ssh.UnknownChannelType, "no")
			continue
		}
		var p struct {
			Host     string
			Port     uint32
			OrigHost string
			OrigPort uint32
		}
		if err := ssh.Unmarshal(nch.ExtraData(), &p); err != nil {
			_ = nch.Reject(ssh.ConnectionFailed, "bad request")
			continue
		}
		var d net.Dialer
		target, err := d.DialContext(context.Background(), "tcp", net.JoinHostPort(p.Host, strconv.Itoa(int(p.Port))))
		if err != nil {
			_ = nch.Reject(ssh.ConnectionFailed, err.Error())
			continue
		}
		ch, creqs, err := nch.Accept()
		if err != nil {
			_ = target.Close()
			continue
		}
		s.opened.Add(1)
		go ssh.DiscardRequests(creqs)
		go func() { _, _ = io.Copy(ch, target); _ = ch.CloseWrite() }()
		go func() { _, _ = io.Copy(target, ch); _ = target.Close() }()
	}
}

func echoServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); _ = c.Close() }()
		}
	}()
	return ln.Addr().String()
}

type plainDialer struct{}

func (plainDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, address)
}

func sshCfg(s *sshServer) SSHConfig {
	host, port, _ := net.SplitHostPort(s.addr)
	p, _ := strconv.Atoi(port)
	return SSHConfig{Host: host, Port: p, User: "kpivia", PrivateKeyPEM: s.clientPEM, HostKey: s.hostKey}
}

func TestSSHTunnel(t *testing.T) {
	srv := newSSHServer(t)
	target := echoServer(t)
	d, err := newSSHDialer(sshCfg(srv), plainDialer{}, DefaultLimits.ConnectTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for i := range 2 {
		c, err := d.DialContext(t.Context(), "tcp", target)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		msg := []byte("ping")
		if _, err := c.Write(msg); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len(msg))
		if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "ping" {
			t.Fatalf("echo = %q, %v", buf, err)
		}
		_ = c.Close()
	}
	if n := srv.opened.Load(); n != 2 {
		t.Fatalf("channels opened = %d, want 2", n)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.DialContext(t.Context(), "tcp", target); !errors.Is(err, ErrClosed) {
		t.Fatalf("dial after Close: %v", err)
	}
}

func TestSSHTunnelRejectsUnknownHostKey(t *testing.T) {
	srv := newSSHServer(t)
	other := newSSHServer(t)
	cfg := sshCfg(srv)
	cfg.HostKey = other.hostKey
	d, err := newSSHDialer(cfg, plainDialer{}, DefaultLimits.ConnectTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.DialContext(t.Context(), "tcp", echoServer(t)); err == nil {
		t.Fatal("connected to a bastion with the wrong host key")
	}
}

func TestSSHConfigRejectsBadKeys(t *testing.T) {
	srv := newSSHServer(t)
	cfg := sshCfg(srv)
	cfg.HostKey = "not a key"
	if _, err := newSSHDialer(cfg, plainDialer{}, 0); err == nil {
		t.Fatal("bad host key accepted")
	}
	cfg = sshCfg(srv)
	cfg.PrivateKeyPEM = "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n"
	if _, err := newSSHDialer(cfg, plainDialer{}, 0); err == nil {
		t.Fatal("bad private key accepted")
	}
}
