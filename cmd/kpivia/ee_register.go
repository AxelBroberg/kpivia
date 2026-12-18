// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !community

package main

import (
	"github.com/AxelBroberg/kpivia/ee"
	"github.com/AxelBroberg/kpivia/internal/app"
)

// editionOptions returns the options of the Business and Enterprise editions.
// This is the only place outside ee/ that imports it; build with
// -tags community for a pure AGPL binary (see ee_community.go).
func editionOptions() []app.Option { return ee.Register() }
