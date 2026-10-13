// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/history"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// countingChecker tells whether tracks can play as refChecker does, and counts the tracks it is
// asked about, or fails when err is set.
type countingChecker struct {
	// err fails the check when set.
	err error
	// asked counts the tracks asked about.
	asked int
}

// countingChecker tells the plays apart.
var _ playlists.Checker = (*countingChecker)(nil)

// Check counts the items and tells them apart by their refs.
//
// Parameters:
//   - ctx: bounds the check.
//   - items: the items.
//
// Returns:
//   - []playlists.Availability: one per item.
//   - error: c.err.
func (c *countingChecker) Check(ctx context.Context, items []playback.Item) ([]playlists.Availability, error) {
	if c.err != nil {
		return nil, c.err
	}

	c.asked += len(items)

	return refChecker{}.Check(ctx, items)
}

// TestPlayedText covers when a play started, the first text that fits: now, the minutes, the
// hours of the same day, yesterday, the weekday of the last week, the day and month of this year,
// and the date of an earlier year, counted in the clock's zone, and a play the clock has not
// reached yet, which started now.
func TestPlayedText(t *testing.T) {
	t.Parallel()

	now := recentNow()

	// tests lists how long before now a play started, with what the Played column says.
	tests := []struct {
		// ago is how long before now the play started.
		ago time.Duration
		// want is the text.
		want string
	}{
		{ago: 30 * time.Second, want: "now"},
		{ago: -time.Minute, want: "now"},
		{ago: 2 * time.Minute, want: "2 min ago"},
		{ago: 59 * time.Minute, want: "59 min ago"},
		{ago: time.Hour, want: "1 h ago"},
		{ago: 19 * time.Hour, want: "19 h ago"},
		{ago: 21 * time.Hour, want: "yesterday"},
		{ago: 44 * time.Hour, want: "yesterday"},
		{ago: 2 * 24 * time.Hour, want: "Sun"},
		{ago: 6 * 24 * time.Hour, want: "Wed"},
		{ago: 7 * 24 * time.Hour, want: "6 Oct"},
		{ago: 290 * 24 * time.Hour, want: "27 Dec 2025"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, playedText(now.Add(-tt.ago), now))
		})
	}

	far := time.FixedZone("far", 10*60*60)
	noon := time.Date(2026, time.October, 13, 12, 0, 0, 0, time.UTC)
	assert.Equal(t, "8 h ago", playedText(noon, now))
	assert.Equal(t, "yesterday", playedText(noon, now.In(far)), "the dates are the clock's zone's")
	assert.Equal(t, 1, calendarDays(now.Add(-21*time.Hour), now))
}

// TestPlaysAvailable covers which plays can still play: a track as gofi's own playlists tell it,
// each track asked about once however often it played, a station's play while it names a station
// the user added, and a check that fails, or none, which takes every track as playable.
func TestPlaysAvailable(t *testing.T) {
	t.Parallel()

	plays := []history.Play{
		{Source: local.Name, Ref: "/music/a.flac", Title: "A"},
		{Source: local.Name, Ref: "/music/a.flac", Title: "A"},
		{Source: "navidrome:9", Ref: "gone-1", Title: "B"},
		{Source: radio.Name, Ref: "3", Title: "NTS Radio 1", StreamTitle: "Four Tet - Baby"},
		{Source: radio.Name, Ref: "", Title: "Unknown FM"},
	}

	checker := &countingChecker{err: nil, asked: 0}

	found, err := playsAvailable(t.Context(), checker, plays)
	require.NoError(t, err)
	assert.Equal(t, []playlists.Availability{
		playlists.Available, playlists.Available, playlists.SourceGone, playlists.Available, playlists.SourceGone,
	}, found)
	assert.Equal(t, 2, checker.asked, "each track is asked about once")

	found, err = playsAvailable(t.Context(), nil, plays[:1])
	require.NoError(t, err)
	assert.Equal(t, []playlists.Availability{playlists.Available}, found)

	_, err = playsAvailable(t.Context(), &countingChecker{err: errors.New("boom"), asked: 0}, plays)
	require.Error(t, err)

	tracks := playTracks(plays, found)
	assert.Len(t, tracks, 1, "only the plays that can play and are no stations' queue")

	station := playTrack(&plays[3])
	assert.Equal(t, []string{"Four Tet - Baby", "NTS Radio 1"}, []string{station.Title, station.Artist})

	quiet := playTrack(&plays[4])
	assert.Equal(t, "Unknown FM", quiet.Title, "a station whose stream named nothing shows its name")
}
