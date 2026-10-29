// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Plays are the plays of the history, newest first, as Recently played lists them. Each play
// says whether it can still play.
type Plays struct {
	// Plays are the plays.
	Plays []history.Play
	// Found tells whether each play can still play, one per play.
	Found []availability.Availability
}

// Recent returns every play, newest first, each with whether it can still play.
//
// Parameters:
//   - ctx: bounds the queries.
//
// Returns:
//   - Plays: the plays, or none while gofi keeps no plays.
//   - error: the failure to list or check them.
func (l *Lists) Recent(ctx context.Context) (Plays, error) {
	if l.plays == nil {
		return Plays{Plays: nil, Found: nil}, nil
	}

	page, err := l.plays.List(ctx, media.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return Plays{Plays: nil, Found: nil}, fmt.Errorf("list plays: %w", err)
	}

	found, err := playsAvailable(ctx, l.own, page.Items)
	if err != nil {
		return Plays{Plays: nil, Found: nil}, err
	}

	return Plays{Plays: page.Items, Found: found}, nil
}

// PlayItem returns the queue item that plays a play's track again, under its own source and ref.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - playback.Item: the item.
func PlayItem(play *history.Play) playback.Item {
	return playback.Item{
		Source: play.Source, Ref: play.Ref, Title: play.Title, Artist: play.Artist, Album: play.Album,
		AlbumRef: play.AlbumRef, Genre: "", From: media.Origin{Source: "", Ref: ""}, Format: media.Format{},
		Gain: media.Gain{}, Year: play.Year, Disc: 0, Number: 0, TrackCount: 0, Duration: play.Duration,
	}
}

// PlayTrack returns the track a play shows as. A track's play shows its title and artist. A
// station's play shows its stream title as the title and the station's name as the artist. When
// the stream named nothing, the station's name is the title.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - media.Track: the track, under the play's source and ref.
func PlayTrack(play *history.Play) media.Track {
	title, artist := play.Title, play.Artist
	if play.Source == source.RadioKey && play.StreamTitle != "" {
		title, artist = play.StreamTitle, play.Title
	}

	return media.Track{
		Source: play.Source, Ref: play.Ref, Title: title, Artist: artist, Album: play.Album, AlbumRef: play.AlbumRef,
		Genre: "", Format: media.Format{}, Gain: media.Gain{}, Year: play.Year, Disc: 0, Number: 0,
		Duration: play.Duration,
	}
}

// playsAvailable tells whether each play can still play. A track's play can play as gofi's own
// playlists tell it of their entries. Each track is checked once however many times it played. A
// station's play can play while it names a station the user added.
//
// Parameters:
//   - ctx: bounds the check.
//   - checker: tells which tracks can still play, or nil to take every track as playable.
//   - plays: the plays.
//
// Returns:
//   - []availability.Availability: one per play.
//   - error: the check failure.
func playsAvailable(
	ctx context.Context, checker playlists.Checker, plays []history.Play,
) ([]availability.Availability, error) {
	items, places := playedTracks(plays)

	checked, err := checkTracks(ctx, checker, items)
	if err != nil {
		return nil, err
	}

	found := make([]availability.Availability, 0, len(plays))

	for i := range plays {
		play := &plays[i]

		switch {
		case play.Source == source.RadioKey && play.Ref == "":
			found = append(found, availability.SourceGone)
		case play.Source == source.RadioKey:
			found = append(found, availability.Available)
		default:
			found = append(found, checked[places[history.Key{Source: play.Source, Ref: play.Ref}]])
		}
	}

	return found, nil
}

// playedTracks returns the tracks the plays played, each once, and where each sits among them.
// The plays of stations are left out.
//
// Parameters:
//   - plays: the plays.
//
// Returns:
//   - []playback.Item: the tracks, in the order they first show.
//   - map[history.Key]int: the place of each track among them, by its source and ref.
func playedTracks(plays []history.Play) ([]playback.Item, map[history.Key]int) {
	places := map[history.Key]int{}

	var items []playback.Item

	for i := range plays {
		key := history.Key{Source: plays[i].Source, Ref: plays[i].Ref}

		if _, ok := places[key]; ok || plays[i].Source == source.RadioKey {
			continue
		}

		places[key] = len(items)
		items = append(items, PlayItem(&plays[i]))
	}

	return items, places
}

// checkTracks tells whether each track can still play.
//
// Parameters:
//   - ctx: bounds the check.
//   - checker: tells which tracks can still play, or nil to take every track as playable.
//   - items: the tracks.
//
// Returns:
//   - []availability.Availability: one per track, any the checker did not answer for taken as
//     playable.
//   - error: the check failure.
func checkTracks(
	ctx context.Context, checker playlists.Checker, items []playback.Item,
) ([]availability.Availability, error) {
	var answer []availability.Availability

	if checker != nil && len(items) > 0 {
		var err error

		answer, err = checker.Check(ctx, items)
		if err != nil {
			return nil, fmt.Errorf("check plays: %w", err)
		}
	}

	checked := make([]availability.Availability, 0, len(items))
	for i := range items {
		found := availability.Available
		if i < len(answer) {
			found = answer[i]
		}

		checked = append(checked, found)
	}

	return checked, nil
}

// playTracks returns the tracks of the plays of tracks that can still play, in order, as the
// Recently played detail's Play button queues them.
//
// Parameters:
//   - plays: the plays.
//   - found: whether each play can still play.
//
// Returns:
//   - []media.Track: the tracks.
func playTracks(plays []history.Play, found []availability.Availability) []media.Track {
	tracks := make([]media.Track, 0, len(plays))

	for i := range plays {
		if plays[i].Source != source.RadioKey && i < len(found) && found[i] == availability.Available {
			tracks = append(tracks, PlayTrack(&plays[i]))
		}
	}

	return tracks
}
