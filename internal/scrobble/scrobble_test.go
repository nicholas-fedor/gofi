// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestSetting covers the setting that turns each service on and off, the servers' for a name
// of no service.
func TestSetting(t *testing.T) {
	t.Parallel()

	assert.Equal(t, settings.ListenBrainz, Setting(ListenBrainz))
	assert.Equal(t, settings.Lastfm, Setting(Lastfm))
	assert.Equal(t, settings.ScrobbleServers, Setting(Servers))
	assert.Equal(t, settings.ScrobbleServers, Setting("other"))
}
