// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// The source registry reads the links the commands name.
var _ LinkResolver = (*source.Registry)(nil)

// TestResolvers covers the resolvers of an instance standing in for one resolver: each name
// reaches the resolver of its kind.
func TestResolvers(t *testing.T) {
	t.Parallel()

	paths, stations, links := mocks.NewMockPathResolver(t), mocks.NewMockStationResolver(t), mocks.NewMockLinkResolver(t)
	items := Resolvers{PathResolver: paths, StationResolver: stations, LinkResolver: links}

	track := playback.Item{Source: "local", Ref: "/music/angel.flac", Title: "Angel"}
	station := playback.Item{Source: "radio", Ref: "https://fip.example/stream", Title: "FIP"}
	video := media.Track{Source: "youtube:1", Ref: "nTR4o5Qy9dk", Title: "Night Drive"}

	paths.EXPECT().Items(t.Context(), []string{track.Ref}).Return([]playback.Item{track}, nil).Once()
	stations.EXPECT().Station(t.Context(), "FIP").Return(station, nil).Once()
	links.EXPECT().Links(t.Context(), []string{"https://a"}).Return([]media.Track{video}, 0, nil).Once()

	got, err := items.Items(t.Context(), []string{track.Ref})
	require.NoError(t, err)
	assert.Equal(t, []playback.Item{track}, got)

	found, err := items.Station(t.Context(), "FIP")
	require.NoError(t, err)
	assert.Equal(t, station, found)

	read, start, err := items.Links(t.Context(), []string{"https://a"})
	require.NoError(t, err)
	assert.Equal(t, []media.Track{video}, read)
	assert.Zero(t, start)
}
