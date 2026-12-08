// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// countingChecker tells whether tracks can play as goneTitles does for B and Gone FM. It counts the tracks it
// is asked about, or fails when err is set.
type countingChecker struct {
	// err fails the check when set.
	err error
	// asked counts the tracks asked about.
	asked int
}

// countingChecker tells the plays apart.
var _ playlists.Checker = (*countingChecker)(nil)

// Check counts the items and tells them apart by their titles.
//
// Parameters:
//   - ctx: bounds the check.
//   - items: the items.
//
// Returns:
//   - []availability.Availability: one per item.
//   - error: c.err.
func (c *countingChecker) Check(ctx context.Context, items []queue.Item) ([]availability.Availability, error) {
	if c.err != nil {
		return nil, c.err
	}

	c.asked += len(items)

	return goneTitles{"B": true, "Gone FM": true}.Check(ctx, items)
}

// TestPlaysAvailable covers which plays can still play:
//   - a track, as gofi's own playlists tell it.
//   - a track that played several times, asked about once.
//   - a station's play, as the same check tells it whether the user keeps the station.
//   - a check that fails.
//   - no check, which takes every track as playable.
func TestPlaysAvailable(t *testing.T) {
	t.Parallel()

	plays := []history.Play{
		{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A"},
		{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A"},
		{Source: "subsonic:9", Ref: "tr-b", Title: "B"},
		{Source: source.RadioKey, Ref: "3", Title: "NTS Radio 1", StreamTitle: "Four Tet - Baby"},
		{Source: source.RadioKey, Ref: "", Title: "Unknown FM"},
		{Source: source.RadioKey, Ref: "4", Title: "Gone FM"},
	}

	checker := &countingChecker{err: nil, asked: 0}

	found, err := playsAvailable(t.Context(), checker, plays)
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{
		availability.Available, availability.Available, availability.SourceGone, availability.Available,
		availability.Available, availability.SourceGone,
	}, found)
	assert.Equal(t, 5, checker.asked, "each track and station is asked about once")

	found, err = playsAvailable(t.Context(), nil, plays[:1])
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{availability.Available}, found)

	_, err = playsAvailable(t.Context(), &countingChecker{err: errors.New("boom"), asked: 0}, plays)
	require.Error(t, err)

	tracks := playTracks(plays, found)
	assert.Len(t, tracks, 1, "only the plays that can play and are no stations' queue")

	station := PlayTrack(&plays[3])
	assert.Equal(t, []string{"Four Tet - Baby", "NTS Radio 1"}, []string{station.Title, station.Artist})

	quiet := PlayTrack(&plays[4])
	assert.Equal(t, "Unknown FM", quiet.Title, "a station whose stream named nothing shows its name")
}

// TestRecent covers the plays of Recently played, newest first, each with whether it can still
// play.
// It also covers the item that plays a play's track again.
func TestRecent(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.played(t, songItem("A"), time.Hour)
	r.played(t, songItem("B"), time.Minute)

	plays, err := NewLists(r.own, nil, r.plays).Recent(t.Context())
	require.NoError(t, err)
	require.Len(t, plays.Plays, 2)
	assert.Equal(t, "B", plays.Plays[0].Title)
	assert.Equal(t, []availability.Availability{availability.SourceGone, availability.Available}, plays.Found)

	item := PlayItem(&plays.Plays[1])
	assert.Equal(t, []string{"subsonic:3", "tr-A", "A"}, []string{item.Source, item.Ref, item.Title})
	assert.Empty(t, item.From.Ref, "a play queues from no list")
}
