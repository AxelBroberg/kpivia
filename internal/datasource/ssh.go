// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// sshDialer tunnels connections through an SSH bastion. The SSH connection
// itself goes through the base dialer (and so the egress policy); the final
// hop is resolved and dialled by the bastion.
type sshDialer struct {
	cfg     SSHConfig
	base    Dialer
	timeout time.Duration

	mu     sync.Mutex
	client *ssh.Client
	closed bool
}

func newSSHDialer(cfg SSHConfig, base Dialer, timeout time.Duration) (*sshDialer, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(cfg.HostKey)); err != nil {
		return nil, fmt.Errorf("ssh host key: %w", err)
	}
	if cfg.PrivateKeyPEM != "" {
		if _, err := parseSSHKey(cfg); err != nil {
			return nil, err
		}
	}
	return &sshDialer{cfg: cfg, base: base, timeout: timeout}, nil
}

func parseSSHKey(cfg SSHConfig) (ssh.Signer, error) {
	var (
		signer ssh.Signer
		err    error
	)
	if cfg.Passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cfg.PrivateKeyPEM), []byte(cfg.Passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey([]byte(cfg.PrivateKeyPEM))
	}
	if err != nil {
		// The parser's message never contains key material.
		return nil, fmt.Errorf("ssh private key: %w", err)
	}
	return signer, nil
}

func (d *sshDialer) clientConfig() (*ssh.ClientConfig, error) {
	hostKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(d.cfg.HostKey))
	if err != nil {
		return nil, fmt.Errorf("ssh host key: %w", err)
	}
	var auth []ssh.AuthMethod
	if d.cfg.PrivateKeyPEM != "" {
		signer, err := parseSSHKey(d.cfg)
		if err != nil {
			return nil, err
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	if d.cfg.Password != "" {
		auth = append(auth, ssh.Password(d.cfg.Password))
	}
	return &ssh.ClientConfig{
		User:            d.cfg.User,
		Auth:            auth,
		HostKeyCallback: ssh.FixedHostKey(hostKey),
		Timeout:         d.timeout,
	}, nil
}

func (d *sshDialer) connect(ctx context.Context) (*ssh.Client, error) {
	port := d.cfg.Port
	if port == 0 {
		port = 22
	}
	addr := net.JoinHostPort(d.cfg.Host, strconv.Itoa(port))
	conf, err := d.clientConfig()
	if err != nil {
		return nil, err
	}
	nc, err := d.base.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("ssh dial: %w", err)
	}
	deadline := time.Now().Add(d.timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = nc.SetDeadline(deadline)
	cc, chans, reqs, err := ssh.NewClientConn(nc, addr, conf)
	if err != nil {
		_ = nc.Close()
		return nil, fmt.Errorf("ssh handshake: %w", err)
	}
	_ = nc.SetDeadline(time.Time{})
	return ssh.NewClient(cc, chans, reqs), nil
}

func (d *sshDialer) getClient(ctx context.Context) (*ssh.Client, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrClosed
	}
	if d.client != nil {
		return d.client, nil
	}
	c, err := d.connect(ctx)
	if err != nil {
		return nil, err
	}
	d.client = c
	go func() {
		_ = c.Wait()
		d.mu.Lock()
		if d.client == c {
			d.client = nil
		}
		d.mu.Unlock()
	}()
	return c, nil
}

// DialContext opens a channel to address through the bastion.
func (d *sshDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	for attempt := 0; ; attempt++ {
		c, err := d.getClient(ctx)
		if err != nil {
			return nil, err
		}
		conn, err := c.DialContext(ctx, network, address)
		if err == nil {
			return conn, nil
		}
		var openErr *ssh.OpenChannelError
		if attempt > 0 || ctx.Err() != nil || errors.As(err, &openErr) {
			// OpenChannelError: the bastion refused (for example the
			// target is down); reconnecting would not help.
			return nil, fmt.Errorf("ssh tunnel to %s: %w", address, err)
		}
		// The SSH connection may have died; drop it and retry once.
		d.mu.Lock()
		if d.client == c {
			d.client = nil
		}
		d.mu.Unlock()
		_ = c.Close()
	}
}

// Close closes the SSH connection.
func (d *sshDialer) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	if d.client != nil {
		err := d.client.Close()
		d.client = nil
		return err
	}
	return nil
}
