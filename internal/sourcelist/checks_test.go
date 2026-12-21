// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestTakeUnchecked covers the servers handed out to be checked. Each server no call has told the
// status of is handed out once, and again once the registry built it again. A server whose status a
// call told is not handed out.
func TestTakeUnchecked(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	f := NewFollower(nil)
	f.Take(&source.Listing{Builds: map[string]uint64{"s0": 1, "s1": 1, "s2": 1}, Sources: list})
	f.Report("s1", nil)

	assert.Equal(t, []string{"s0", "s2"}, keysOf(f.TakeUnchecked()))
	assert.Empty(t, f.TakeUnchecked(), "each is handed out once")

	f.Take(&source.Listing{Builds: map[string]uint64{"s0": 1, "s1": 1, "s2": 2}, Sources: mockSources(t, 3)})
	assert.Equal(t, []string{"s2"}, keysOf(f.TakeUnchecked()), "s2 was built again")
}
