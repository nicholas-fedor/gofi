// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestPut covers a source put in the registry reaching the TUI, as the running program hands it
// the registry's listing.
//
// A server renamed shows by its new name in the sidebar.
func TestPut(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		local, server := ListingBrowser(source.LocalKey, 5, 5), ListingBrowser("server:1", 5, 5)
		srcs := Over(local, server)

		r := New(t, &Config{Sources: srcs})
		r.Size(120, 36)

		frame := r.Frame()
		require.Contains(t, frame, "server 1")

		renamed := srcs[1]
		renamed.Name = "Zed"
		r.Put(&renamed)

		frame = r.Frame()
		assert.Contains(t, frame, "Zed")
		assert.NotContains(t, frame, "server 1")
	})
}

// TestRemove covers a source taken out of the registry reaching the TUI, as the running program
// hands it the registry's listing.
//
// The sidebar then leaves the server out.
func TestRemove(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srcs := Over(ListingBrowser(source.LocalKey, 5, 5), ListingBrowser("server:1", 5, 5))

		r := New(t, &Config{Settings: nil, Options: nil, Sources: srcs})
		r.Size(120, 36)
		require.Contains(t, r.Frame(), "server 1")

		r.Remove("server:1")
		assert.NotContains(t, r.Frame(), "server 1")
	})
}
