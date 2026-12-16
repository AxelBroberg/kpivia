// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
)

const usersUsage = `Usage:
  kpivia users reset-mfa -email <address>

reset-mfa removes the person's authenticator app, passkeys and recovery
codes and signs them out everywhere. They sign in with their password and set
up a new second factor. Use it when an administrator is locked out and there
is no other administrator who can use Admin, Users, "Reset two-step
verification". It is recorded in the audit log as the system (auth.mfa.reset).

Refuses unknown addresses and service accounts. Connects with
KPIVIA_DATABASE_URL.
`

var errNoUsersSubcommand = errors.New("users: expected subcommand reset-mfa")

func usersCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("users", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, usersUsage) }
	if len(args) == 0 {
		fs.Usage()
		return errNoUsersSubcommand
	}
	sub, rest := args[0], args[1:] // #nosec G602 -- len(args) > 0 checked above
	switch sub {
	case "reset-mfa":
		email := fs.String("email", "", "email address of the person")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("users: unexpected arguments %q", fs.Args())
		}
		if *email == "" {
			fs.Usage()
			return errors.New("users reset-mfa: -email is required")
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			return resetMFA(ctx, pool, *email, stdout)
		})
	default:
		fs.Usage()
		return errNoUsersSubcommand
	}
}

func resetMFA(ctx context.Context, pool *pgxpool.Pool, email string, stdout io.Writer) error {
	svc := auth.NewService(pool, auth.DefaultConfig(), auth.WithAudit(audit.NewStore(pool)))
	_, err := svc.OperatorResetMFA(ctx, email)
	switch {
	case errors.Is(err, auth.ErrNotFound):
		return errors.New("users reset-mfa: no user with that email address")
	case errors.Is(err, auth.ErrNotPerson):
		return errors.New("users reset-mfa: that account is a service account, which has no second factors")
	case errors.Is(err, auth.ErrInvalidEmail):
		return errors.New("users reset-mfa: invalid email address")
	case err != nil:
		return err
	}
	_, err = fmt.Fprintf(stdout, "Removed the second factors and ended the sessions of %s. They can sign in with their password and set up a new factor.\n", email)
	return err
}
