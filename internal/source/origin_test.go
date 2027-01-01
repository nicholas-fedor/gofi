// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"testing"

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

// TestRegistryReporter covers what reports a source's plays, with the revision its library began at. A
// source that could not be built and one that is not listed have none.
func TestRegistryReporter(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	server := listedAs("subsonic:1", "Attic")

	reporter, _ := registry.Reporter(server.Key)
	assert.Nil(t, reporter)

	server.Report, server.LibraryRevision = struct{ Reporter }{}, 4
	registry.Put(&server)

	reporter, library := registry.Reporter(server.Key)
	assert.Equal(t, server.Report, reporter)
	assert.Equal(t, int64(4), library)

	failed := listedAs("subsonic:1", "Attic")
	failed.Err = errNoLinks
	registry.Put(&failed)

	reporter, _ = registry.Reporter(server.Key)
	assert.Nil(t, reporter)
}
