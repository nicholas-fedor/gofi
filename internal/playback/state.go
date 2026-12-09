// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// Status is the transport status.
type Status int

// State is an immutable snapshot of playback.
type State struct {
	// Err is what failed in playback since the current entry changed last: the entries that
	// failed to open on the way to it, a stream that failed while it played, or why nothing
	// opened. A [*queue.PlayError] names each entry that failed. Err clears whenever the current entry
	// changes, unless the change itself skipped a failure.
	Err error
	// Sleep is when playback pauses on its own, or the zero timer while it plays on.
	Sleep sleep.Timer
	// StreamTitle is what a live stream, such as a radio station, says is on air now, or "".
	StreamTitle string
	// StreamArt is the http or https link to the art a live stream names with what is on air,
	// such as the album's cover or the station's logo, or "".
	StreamArt string
	// Output is what the audio output plays through now: its sound system, its sample format and
	// its rate. The rate follows the track being heard when the output follows the tracks' rates.
	Output output.Device
	// Queue lists the entries in play order. Snapshots share it until the queue changes, so
	// callers must not change it.
	Queue []queue.Entry
	// Stream is what the current entry's live stream said about itself when it opened, or the
	// zero Live when the current entry is not a live stream or its stream has not said.
	Stream audio.Live
	// Gain is the ReplayGain applied to the entry being heard, or no gain when nothing plays.
	// While the entry opens, it is the gain the entry plays at once it opens.
	Gain replaygain.Applied
	// Version increases with every published snapshot.
	Version uint64
	// QueueVersion changes whenever the queue's entries or play order do, so that a subscriber
	// can tell the queue is unchanged without comparing it.
	QueueVersion uint64
	// Seeks counts the times the position moved other than by playing: each seek or restart the
	// listener asked for, and each entry that opened at another position than the state showed,
	// such as an episode that resumes. A subscriber tells a seek from playing on by it, even
	// across snapshots it missed.
	Seeks uint64
	// Current is the ID of the entry being heard, or the entry opening while Loading is true, or 0
	// when none.
	Current uint64
	// Position is the elapsed time of the current entry. While the entry opens, it is where the
	// entry was asked to start. It is 0 while the entry is to start where its item resumes, such
	// as a podcast episode. That position shows once the entry opens.
	Position time.Duration
	// Duration is the length of the current entry, or 0 when unknown. While the entry opens, it
	// is the length its queue item gives.
	Duration time.Duration
	// Volume is the volume level from 0 to 1, as the listener sets it and sees it as a percentage,
	// or while Muted, the level the output returns to. The output plays at [State.OutputVolume].
	Volume float64
	// Status is the transport status. While the current entry opens, it is what the entry does
	// once it opens: [StatusPlaying] or [StatusPaused].
	Status Status
	// Repeat is the repeat mode.
	Repeat queue.Repeat
	// Shuffle reports whether shuffle mode is on.
	Shuffle bool
	// Muted reports whether the output is silent while Volume keeps its level.
	Muted bool
	// Reconnecting reports whether the current entry's live stream lost its connection and is
	// being redialed, while it plays silence.
	Reconnecting bool
	// Loading reports whether the current entry is opening, so nothing of it plays yet. A source
	// can take seconds to open an entry, such as a media server waking up or yt-dlp finding a
	// video's stream.
	Loading bool
}

// Trouble is what kind of failure a playback call or an entry met, so a frontend can word it.
type Trouble int

// Transport statuses. StatusStopped is the zero value.
const (
	StatusStopped Status = iota
	StatusPlaying
	StatusPaused
)

// unknownName is what a String method returns for a value that is none of its type's constants.
const unknownName = "unknown"

// WheelStep is how much one notch of the mouse wheel changes the volume, in every frontend.
const WheelStep = 0.01

// The kinds of trouble.
const (
	// TroubleNone is a failure that needs no word, because the user caused it or sees it without
	// one. It covers:
	//   - seeking with nothing playing or in a track that cannot seek.
	//   - a seek the next track overtook.
	//   - an entry that left the queue before the call ran.
	//   - a closing controller.
	//   - a canceled request.
	//   - no failure at all.
	TroubleNone Trouble = iota
	// TroubleDevice is the audio device failing.
	TroubleDevice
	// TroubleFFmpeg is a track or a stream that needs ffmpeg, which is not installed.
	TroubleFFmpeg
	// TroubleOther is any other failure, such as an entry that would not play.
	TroubleOther
)

// String returns the status name.
func (s Status) String() string {
	switch s {
	case StatusStopped:
		return "stopped"
	case StatusPlaying:
		return "playing"
	case StatusPaused:
		return "paused"
	default:
		return unknownName
	}
}

// Cover returns the cover the current entry shows: the art its live stream names with what is on
// air, or its album's cover.
//
// Returns:
//   - key: the key of the source that fetches the cover, or "" while nothing is current.
//   - ref: the cover's ref in that source, an album's ref or the stream's art link, or "" when
//     the entry has neither.
func (s *State) Cover() (key, ref string) { //nolint:nonamedreturns // Same-type returns need names.
	item, ok := s.CurrentItem()
	if !ok {
		return "", ""
	}

	if s.StreamArt != "" {
		return item.Source, s.StreamArt
	}

	return item.Source, item.AlbumRef
}

// CurrentItem returns the current entry's item as the queue holds it, with a station's name in
// its title rather than what its stream says is on air.
//
// Returns:
//   - Item: the item, or the zero Item while nothing is current.
//   - bool: whether an entry is current.
func (s *State) CurrentItem() (queue.Item, bool) {
	idx := s.Index()
	if idx < 0 {
		return queue.Item{}, false
	}

	return s.Queue[idx].Item, true
}

// Heard reports whether the current entry is being heard: it plays and has opened. While it
// opens, its status is already [StatusPlaying], yet nothing of it plays.
//
// Returns:
//   - bool: whether the status is [StatusPlaying] and the entry is not loading.
func (s *State) Heard() bool {
	return s.Status == StatusPlaying && !s.Loading
}

// Index returns the queue position of the current entry, or -1 when none.
func (s *State) Index() int {
	return slices.IndexFunc(s.Queue, func(e queue.Entry) bool { return e.ID == s.Current })
}

// Next returns the item of the entry that plays after the current one.
//
// Returns:
//   - Item: the next item, or the zero Item.
//   - bool: whether an entry is current and another one follows it.
func (s *State) Next() (queue.Item, bool) {
	idx := s.Index()
	if idx < 0 || idx+1 >= len(s.Queue) {
		return queue.Item{}, false
	}

	return s.Queue[idx+1].Item, true
}

// NowPlaying returns the current entry's item as a player shows it. A live stream that sends
// what is on air shows that as the title, with the station's name in the artist's place.
//
// Returns:
//   - Item: the item, or the zero Item while nothing is current.
//   - bool: whether an entry is current.
func (s *State) NowPlaying() (queue.Item, bool) {
	item, ok := s.CurrentItem()
	if !ok {
		return queue.Item{}, false
	}

	if s.StreamTitle != "" {
		item.Title, item.Artist = s.StreamTitle, item.Title
	}

	return item, true
}

// OutputVolume returns the gain the output plays at, which is the cube of the volume, or 0 while
// muted.
//
// Loudness follows the logarithm of the gain, so a level applied as the gain itself changes
// little over the top half of its range: half volume would be only 6 dB below full. The cube
// spreads loudness over the whole range, as PulseAudio's cubic volume does. Half volume is about
// 18 dB below full, and a tenth is 60 dB below.
//
// Returns:
//   - float64: the gain, from 0 to 1.
func (s *State) OutputVolume() float64 {
	if s.Muted {
		return 0
	}

	return s.Volume * s.Volume * s.Volume
}

// Saved returns the part of the snapshot that is restored on the next start.
func (s *State) Saved() queue.Saved {
	added := slices.Clone(s.Queue)
	slices.SortFunc(added, func(a, b queue.Entry) int { return cmp.Compare(a.ID, b.ID) })

	index := make(map[uint64]int, len(added))
	saved := queue.Saved{
		Items:    make([]queue.Item, 0, len(added)),
		Order:    make([]int, 0, len(s.Queue)),
		Current:  -1,
		Position: s.Position,
		Volume:   s.Volume,
		Repeat:   s.Repeat,
		Shuffle:  s.Shuffle,
	}

	for i := range added {
		index[added[i].ID] = i
		saved.Items = append(saved.Items, added[i].Item)
	}

	for i := range s.Queue {
		saved.Order = append(saved.Order, index[s.Queue[i].ID])
	}

	if i, ok := index[s.Current]; ok {
		saved.Current = i
	}

	return saved
}

// UpNext returns the entries after the current one, or the whole queue while nothing is current.
//
// Returns:
//   - []Entry: the entries, sharing the queue's backing array, which callers must not change.
func (s *State) UpNext() []queue.Entry {
	idx := s.Index()
	if idx < 0 {
		return s.Queue
	}

	return s.Queue[idx+1:]
}

// NextRepeat returns the repeat mode a press of the repeat control moves to, cycling off, all,
// one. An unknown mode moves to off.
//
// Parameters:
//   - mode: the current repeat mode.
//
// Returns:
//   - queue.Repeat: the mode after mode.
func NextRepeat(mode queue.Repeat) queue.Repeat {
	switch mode {
	case queue.RepeatOff:
		return queue.RepeatAll
	case queue.RepeatAll:
		return queue.RepeatOne
	case queue.RepeatOne:
		return queue.RepeatOff
	default:
		return queue.RepeatOff
	}
}

// SeekTarget returns the position a relative seek moves to, which is a step past the position now
// but never before the start.
//
// Parameters:
//   - pos: the position now.
//   - step: how far to seek, negative to seek back.
//
// Returns:
//   - [time.Duration]: the position to seek to.
func SeekTarget(pos, step time.Duration) time.Duration {
	return max(pos+step, 0)
}

// VolumeTarget returns the volume a relative change gives: step added to volume, clamped to the
// range 0 to 1.
//
// Parameters:
//   - volume: the volume now.
//   - step: how much to change it, negative to lower it.
//
// Returns:
//   - float64: the volume to set.
func VolumeTarget(volume, step float64) float64 {
	return volumeOr(volume+step, volume)
}

// Describe returns what kind of trouble a failure is, and which entry would not play when the
// failure has one.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - Trouble: what kind of failure it is.
//   - *PlayError: the first entry that would not play, for [TroubleOther], or nil when err
//     names none.
func Describe(err error) (Trouble, *queue.PlayError) {
	switch {
	case err == nil, errors.Is(err, queue.ErrNothingPlaying), errors.Is(err, audio.ErrNotSeekable),
		errors.Is(err, engine.ErrNotCurrent), errors.Is(err, ErrNotFound), errors.Is(err, ErrClosed),
		errors.Is(err, context.Canceled):
		return TroubleNone, nil
	case errors.Is(err, output.ErrDevice):
		return TroubleDevice, nil
	case errors.Is(err, decode.ErrNeedsFFmpeg):
		return TroubleFFmpeg, nil
	default:
		failed, _ := errors.AsType[*queue.PlayError](err)

		return TroubleOther, failed
	}
}

// startState returns the state of a controller that has played nothing yet: stopped, at full
// volume, with an empty queue.
//
// Returns:
//   - State: the state.
func startState() State {
	return State{
		Err:          nil,
		StreamTitle:  "",
		StreamArt:    "",
		Stream:       audio.Live{},
		Sleep:        sleep.Timer{At: time.Time{}, TrackEnd: false},
		Gain:         replaygain.Applied{DB: 0, Peak: 0, Source: replaygain.SourceNone, Limited: false},
		Queue:        nil,
		Version:      0,
		QueueVersion: 0,
		Seeks:        0,
		Current:      0,
		Position:     0,
		Duration:     0,
		Volume:       1,
		Output:       output.Device{Backend: "", Format: "", SampleRate: 0},
		Status:       StatusStopped,
		Repeat:       queue.RepeatOff,
		Shuffle:      false,
		Muted:        false,
		Reconnecting: false,
		Loading:      false,
	}
}
