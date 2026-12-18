// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build community

package main

import "github.com/AxelBroberg/kpivia/internal/app"

// editionOptions is empty in the community build: the binary contains no code
// from ee/ and is purely AGPL-3.0-only.
func editionOptions() []app.Option { return nil }
