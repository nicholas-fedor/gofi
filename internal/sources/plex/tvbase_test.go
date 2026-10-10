// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTVBase covers gofi signing in through plex.tv itself outside the end-to-end build.
func TestTVBase(t *testing.T) {
	t.Parallel()

	assert.Equal(t, DefaultTV, TVBase())
}
