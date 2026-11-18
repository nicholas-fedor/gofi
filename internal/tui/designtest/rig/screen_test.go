// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestInit covers the command the TUI starts with, over no sources so it counts nothing.
//
// The auto appearance asks the terminal for its background. A forced appearance starts nothing.
func TestInit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		none := []source.Connection{}
		auto := New(t, &Config{Settings: map[string]string{settings.AppearanceKey: "auto"}, Options: nil, Sources: none})
		assert.NotNil(t, auto.Init())

		dark := New(t, &Config{Settings: nil, Options: nil, Sources: none})
		assert.Nil(t, dark.Init())
	})
}
