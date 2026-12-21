// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestLabelOf covers the services' labels, which the services' own Label gives too, and a name gofi
// does not know, which is its own label.
func TestLabelOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Last.fm", LabelOf(Lastfm))
	assert.Equal(t, "ListenBrainz", LabelOf(ListenBrainz))
	assert.Equal(t, "servers", LabelOf(Servers))
}
