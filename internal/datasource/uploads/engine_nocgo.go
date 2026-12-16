// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !cgo

package uploads

import "context"

const available = false

func preview(context.Context, *Staged, string) (*Preview, error) { return nil, ErrUnavailable }

func load(context.Context, string, *Staged, LoadInput, string) (int64, error) {
	return 0, ErrUnavailable
}

func drop(context.Context, string, string, string) error { return ErrUnavailable }
