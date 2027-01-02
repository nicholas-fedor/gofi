// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFakeMove covers moving a track's file, after which the track's own metadata lists the new
// part key, which streams, while the old one answers 404.
func TestFakeMove(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})
	fake.Move("330")

	assert.Contains(t, get(t, fake, "/library/metadata/330"), "/library/parts/330/2/file.flac")
	assert.Equal(t, "fLaC", get(t, fake, "/library/parts/330/2/file.flac"))

	status, _ := send(t, fake, http.MethodGet, "/library/parts/330/1/file.flac", fake.ServerToken())
	assert.Equal(t, http.StatusNotFound, status)
}

// TestFakeRetitle covers an album's new title in its artist's albums.
func TestFakeRetitle(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})
	fake.Retitle("320", "The Wall")

	listed := decode[listing](t, get(t, fake, "/library/metadata/310/children")).MediaContainer
	require.Len(t, listed.Metadata, 1)
	assert.Equal(t, "The Wall", listed.Metadata[0].Title)
}
