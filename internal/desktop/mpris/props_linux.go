// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"cmp"
	"math"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Property names that need more than a lookup.
const (
	// propPosition is the player position, which clients read when they need it rather than
	// hearing of every change.
	propPosition = "Position"
	// propVolume is the player volume.
	propVolume = "Volume"
	// propShuffle is the player shuffle mode.
	propShuffle = "Shuffle"
	// propLoop is the player repeat mode.
	propLoop = "LoopStatus"
	// propRate is the playback rate, which gofi keeps at 1.
	propRate = "Rate"
	// propMetadata is the current entry's metadata.
	propMetadata = "Metadata"
)

// Loop statuses.
const (
	// loopNone plays the queue once.
	loopNone = "None"
	// loopTrack repeats the current track.
	loopTrack = "Track"
	// loopPlaylist repeats the whole queue.
	loopPlaylist = "Playlist"
)

// Other property values.
const (
	// identity is the player's name for people.
	identity = build.Name
	// desktopEntry is the basename of gofi's desktop file, gofi.desktop, which MPRIS clients use
	// to find gofi's icon and name.
	desktopEntry = build.Name
	// trackPrefix starts every track ID. The /org/mpris namespace is reserved for the spec.
	trackPrefix = "/org/gofi/track/"
	// seekTolerance is how far the position may drift from where playing alone puts it before
	// the drift counts as a seek.
	seekTolerance = time.Second
	// normalRate is the only playback rate.
	normalRate = 1.0
)

// rootProps returns the properties of the org.mpris.MediaPlayer2 interface, which never change.
// gofi serve can raise its TUI and quit, and a gofi that runs its own TUI can do neither.
//
// Parameters:
//   - app: raises and quits gofi serve, or nil.
//
// Returns:
//   - map[string]dbus.Variant: the properties by name.
func rootProps(app App) map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"CanQuit":             dbus.MakeVariant(app != nil),
		"CanRaise":            dbus.MakeVariant(app != nil),
		"HasTrackList":        dbus.MakeVariant(false),
		"Identity":            dbus.MakeVariant(identity),
		"DesktopEntry":        dbus.MakeVariant(desktopEntry),
		"SupportedUriSchemes": dbus.MakeVariant([]string{}),
		"SupportedMimeTypes":  dbus.MakeVariant([]string{}),
	}
}

// playerProps returns the properties of the org.mpris.MediaPlayer2.Player interface for st.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - map[string]dbus.Variant: the properties by name.
func playerProps(st *playback.State) map[string]dbus.Variant {
	idx := st.Index()
	current := idx >= 0

	return map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(statusName(st.Status)),
		propLoop:         dbus.MakeVariant(loopName(st.Repeat)),
		propRate:         dbus.MakeVariant(normalRate),
		"MinimumRate":    dbus.MakeVariant(normalRate),
		"MaximumRate":    dbus.MakeVariant(normalRate),
		propShuffle:      dbus.MakeVariant(st.Shuffle),
		propMetadata:     dbus.MakeVariant(metadata(st)),
		propVolume:       dbus.MakeVariant(st.Volume),
		propPosition:     dbus.MakeVariant(st.Position.Microseconds()),
		"CanGoNext":      dbus.MakeVariant(canGoNext(st, idx)),
		"CanGoPrevious":  dbus.MakeVariant(current),
		"CanPlay":        dbus.MakeVariant(len(st.Queue) > 0),
		"CanPause":       dbus.MakeVariant(current),
		"CanSeek":        dbus.MakeVariant(canSeek(st, idx)),
		"CanControl":     dbus.MakeVariant(true),
	}
}

// metadata describes the current entry of st. A live stream's title is the title and the
// station is the artist, as the TUI shows it.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - map[string]dbus.Variant: the metadata, empty when no entry is current.
func metadata(st *playback.State) map[string]dbus.Variant {
	idx := st.Index()
	if idx < 0 {
		return map[string]dbus.Variant{}
	}

	entry := st.Queue[idx]
	item := entry.Item

	title, artist := item.Title, item.Artist
	if st.StreamTitle != "" {
		title, artist = st.StreamTitle, item.Title
	}

	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(trackID(entry.ID)),
		"xesam:title":   dbus.MakeVariant(title),
	}

	if artist != "" {
		meta["xesam:artist"] = dbus.MakeVariant([]string{artist})
	}

	if item.Album != "" {
		meta["xesam:album"] = dbus.MakeVariant(item.Album)
	}

	length := cmp.Or(st.Duration, item.Duration)
	if length > 0 {
		meta["mpris:length"] = dbus.MakeVariant(length.Microseconds())
	}

	link, ok := fileURL(&item)
	if ok {
		meta["xesam:url"] = dbus.MakeVariant(link)
	}

	return meta
}

// changes returns the player properties that differ between two sets, leaving out the
// position, which the spec keeps out of PropertiesChanged.
//
// Parameters:
//   - before: the properties of the earlier snapshot.
//   - after: the properties of the later snapshot.
//
// Returns:
//   - map[string]dbus.Variant: the changed properties with their new values.
func changes(before, after map[string]dbus.Variant) map[string]dbus.Variant {
	changed := make(map[string]dbus.Variant)

	for name, value := range after {
		old, ok := before[name]
		if name != propPosition && (!ok || old.String() != value.String()) {
			changed[name] = value
		}
	}

	return changed
}

// seeked reports whether the position moved in a way that playing alone does not explain, such
// as a seek or a restart of the same entry. A change of entry or a stop is not a seek. An entry
// that is opening plays nothing yet, so its position stands still, whatever its status.
//
// Parameters:
//   - before: the earlier snapshot.
//   - after: the later snapshot.
//   - elapsed: the time between them.
//
// Returns:
//   - bool: whether clients should hear of a seek.
func seeked(before, after *playback.State, elapsed time.Duration) bool {
	if after.Current == 0 || after.Current != before.Current || after.Status == playback.StatusStopped {
		return false
	}

	want := before.Position
	if before.Heard() {
		want += elapsed
	}

	drift := after.Position - want

	return drift > seekTolerance || drift < -seekTolerance
}

// canGoNext reports whether Next changes the entry. It does when some entry follows the current
// one or the queue repeats. It also does when nothing is current, because Next starts the queue.
//
// Parameters:
//   - st: the snapshot.
//   - idx: the queue position of the current entry, or -1.
//
// Returns:
//   - bool: whether Next has an entry to play.
func canGoNext(st *playback.State, idx int) bool {
	return len(st.Queue) > 0 && (idx < 0 || idx+1 < len(st.Queue) || st.Repeat != playback.RepeatOff)
}

// canSeek reports whether the current entry can move. It can when it is loaded and its length
// is known. A live stream's length is never known.
//
// Parameters:
//   - st: the snapshot.
//   - idx: the queue position of the current entry, or -1.
//
// Returns:
//   - bool: whether Seek and SetPosition can move the entry.
func canSeek(st *playback.State, idx int) bool {
	return idx >= 0 && st.Status != playback.StatusStopped && st.Duration > 0
}

// fileURL returns the file URL of a local item.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - string: the file URL.
//   - bool: whether the item is a local file. Remote items have no URL to show.
func fileURL(item *playback.Item) (string, bool) {
	if item.Source != source.LocalKey || !filepath.IsAbs(item.Ref) {
		return "", false
	}

	return fileLink(item.Ref), true
}

// fileLink returns the file URL of a path.
//
// Parameters:
//   - path: the absolute path.
//
// Returns:
//   - string: the file URL, with the path escaped.
func fileLink(path string) string {
	link := url.URL{
		Scheme:      "file",
		Opaque:      "",
		User:        nil,
		Host:        "",
		Path:        filepath.ToSlash(path),
		RawPath:     "",
		OmitHost:    false,
		ForceQuery:  false,
		RawQuery:    "",
		Fragment:    "",
		RawFragment: "",
	}

	return link.String()
}

// fromMicros converts microseconds from a client to a duration, saturating at the limits.
//
// Parameters:
//   - us: the microseconds.
//
// Returns:
//   - [time.Duration]: the duration.
func fromMicros(us int64) time.Duration {
	const limit = math.MaxInt64 / int64(time.Microsecond)

	return time.Duration(min(max(us, -limit), limit)) * time.Microsecond
}

// loopName returns the loop status for a repeat mode.
//
// Parameters:
//   - mode: the repeat mode.
//
// Returns:
//   - string: the loop status.
func loopName(mode playback.Repeat) string {
	switch mode {
	case playback.RepeatOne:
		return loopTrack
	case playback.RepeatAll:
		return loopPlaylist
	case playback.RepeatOff:
		return loopNone
	default:
		return loopNone
	}
}

// repeatMode returns the repeat mode for a loop status a client sent.
//
// Parameters:
//   - value: the loop status.
//
// Returns:
//   - playback.Repeat: the repeat mode.
//   - bool: whether value is a loop status.
func repeatMode(value any) (playback.Repeat, bool) {
	status, ok := value.(string)
	if !ok {
		return playback.RepeatOff, false
	}

	switch status {
	case loopNone:
		return playback.RepeatOff, true
	case loopTrack:
		return playback.RepeatOne, true
	case loopPlaylist:
		return playback.RepeatAll, true
	default:
		return playback.RepeatOff, false
	}
}

// statusName returns the playback status for a transport status.
//
// Parameters:
//   - status: the transport status.
//
// Returns:
//   - string: Playing, Paused or Stopped.
func statusName(status playback.Status) string {
	switch status {
	case playback.StatusPlaying:
		return "Playing"
	case playback.StatusPaused:
		return "Paused"
	case playback.StatusStopped:
		return "Stopped"
	default:
		return "Stopped"
	}
}

// trackID returns the track ID of the queue entry with id.
//
// Parameters:
//   - id: the entry ID, unique for the controller's lifetime.
//
// Returns:
//   - dbus.ObjectPath: the track ID.
func trackID(id uint64) dbus.ObjectPath {
	return dbus.ObjectPath(trackPrefix + strconv.FormatUint(id, 10))
}
