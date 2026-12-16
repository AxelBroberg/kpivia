// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !cgo

package store

import (
	"context"
	"database/sql"
)

const available = false

type attachment struct {
	file, alias string
	key         []byte
	readOnly    bool
}

func (m *Manager) openInstance(context.Context, []attachment) (*sql.DB, func(), error) {
	return nil, nil, ErrUnavailable
}

func (m *Manager) selfCheck(context.Context) error { return ErrUnavailable }
