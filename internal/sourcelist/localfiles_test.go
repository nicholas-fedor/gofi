// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestApplyLocalSearch covers putting the music folders in search or leaving them out of the
// sources listed as search.local says. The servers are left as they are.
func TestApplyLocalSearch(t *testing.T) {
	t.Parallel()

	listed := func() []source.Connection {
		return []source.Connection{
			{Key: source.LocalKey, InSearch: true},
			{Key: "subsonic:2", InSearch: true},
		}
	}

	off := listed()
	ApplyLocalSearch(off, false)
	assert.False(t, off[0].InSearch)
	assert.True(t, off[1].InSearch, "a server keeps its own place in search")

	on := listed()
	on[0].InSearch = false
	ApplyLocalSearch(on, true)
	assert.True(t, on[0].InSearch)
}
