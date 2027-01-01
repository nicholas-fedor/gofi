// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestRegistryOrigin covers the origin of a source, which has the revision of its last put. A source that
// only plays is at revision 0. The origin of a source that is not in the registry, such as a removed one, is
// not known.
func TestRegistryOrigin(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	server := listedAs("subsonic:1", "Attic")
	server.Revision = 4

	_, held := registry.Origin(server.Key)
	assert.False(t, held)

	registry.Put(&server)

	from, held := registry.Origin(server.Key)
	assert.True(t, held)
	assert.Equal(t, Origin{Key: "subsonic:1", Revision: 4}, from)
	assert.Equal(t, server.Origin(), from)

	registry.Remove(server.Key)

	_, held = registry.Origin(server.Key)
	assert.False(t, held)

	registry.Register(RadioKey, Player{})

	from, held = registry.Origin(RadioKey)
	assert.True(t, held)
	assert.Equal(t, Origin{Key: RadioKey, Revision: 0}, from)
}

// TestRegistryReporter covers what reports a source's plays, with when its last put began its library. A
// source that could not be built and one that is not listed have none.
func TestRegistryReporter(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	server := listedAs("subsonic:1", "Attic")
	began := time.Unix(1_790_000_000, 0)

	reporter, _ := registry.Reporter(server.Key)
	assert.Nil(t, reporter)

	server.Report, server.Since = struct{ Reporter }{}, began
	registry.Put(&server)

	reporter, since := registry.Reporter(server.Key)
	assert.Equal(t, server.Report, reporter)
	assert.Equal(t, began, since)

	failed := listedAs("subsonic:1", "Attic")
	failed.Err = errNoLinks
	registry.Put(&failed)

	reporter, _ = registry.Reporter(server.Key)
	assert.Nil(t, reporter)
}

// TestRegistrySince covers when a source began to give its library, which is the time of its last put. It is
// the zero time for a source that is not listed.
func TestRegistrySince(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	server := listedAs("subsonic:1", "Attic")
	server.Since = time.Unix(1_790_000_000, 0)

	assert.True(t, registry.Since(server.Key).IsZero())

	registry.Put(&server)
	assert.Equal(t, server.Since, registry.Since(server.Key))
}
