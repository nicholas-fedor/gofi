// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// LogMsg asks the TUI to log a failure a dialog shows on its own, such as a station that could
// not be added, whose dialog says why.
type LogMsg struct {
	// Err is the failure.
	Err error
	// Msg says what failed, such as could not add the station.
	Msg string
}

// ConfirmMsg asks for a dialog that asks before something is done, such as before a scrobbling
// service is unlinked.
type ConfirmMsg struct {
	// Yes does it, once the dialog's button is pressed.
	Yes func() tea.Cmd
	// Title is the dialog's title.
	Title string
	// Button is the button that does it, such as Unlink.
	Button string
	// Lines are the dialog's rows, which say what it does.
	Lines []ConfirmLine
}

// ConfirmLine is one row of a [ConfirmMsg]'s dialog.
type ConfirmLine struct {
	// Text is the row.
	Text string
	// Tone colors it, on the dialog's surface.
	Tone theme.Token
}

// LinkScrobbleMsg asks for the dialog that links a scrobbling service.
type LinkScrobbleMsg struct {
	// Service is the service, such as [scrobble.Lastfm].
	Service string
}

// CopyMsg asks the TUI to put text on the clipboard, as a context menu's Copy entry does. The
// TUI sends it to the terminal with OSC 52 and shows a toast that says what it copied.
type CopyMsg struct {
	// Text is what to copy, such as a station's stream address.
	Text string
}

// PressMsg asks the TUI to act on a key press as if it were typed, as a choice in a context menu
// does with the key it names.
type PressMsg struct {
	// Key is the key press, as [tea.KeyPressMsg.String] names it.
	Key string
}

// DetailsMsg asks the TUI for the details of a track, as a context menu's Details… entry does.
type DetailsMsg struct {
	// Source names the track's source as the sidebar lists it, with a server's host.
	Source string
	// File is the file the track plays from, or "" for a track of a source that keeps no files.
	File string
	// Track is the track.
	Track catalog.Track
}

// StopMsg asks the TUI to stop playback, as the Stop entry of the menu of what plays does. The
// queue stays, with the current entry at its start.
type StopMsg struct{}

// SleepMsg asks the TUI to set the sleep timer, as a choice of the menu of what plays does: to a
// wait, to the end of the track, or off when both fields are zero.
type SleepMsg struct {
	// Wait is how long until playback pauses, or 0.
	Wait time.Duration
	// TrackEnd reports whether playback stops at the end of the track that plays.
	TrackEnd bool
}

// WelcomeMsg asks for the first run's Welcome dialog, which shows in place of the open tab.
type WelcomeMsg struct{}

// SecretsMsg asks the TUI to deliver its ask once the secrets store is open. The user then types
// no password into a dialog whose credentials could not be stored. When the keyring is
// unavailable, the TUI offers the encrypted secrets file in its place.
type SecretsMsg struct {
	// Then is the ask to deliver once the store is open, such as the one that opens a sign-in.
	Then tea.Msg
	// Err is why the store refused a call already, which the TUI answers as a check that failed,
	// or nil to check the store first.
	Err error
}

// StoreChangedMsg tells every view that credentials now go to another store, so a view that shows
// what the store keeps reads it again.
type StoreChangedMsg struct{}

// AddSourceMsg asks for the dialog that adds a source of a kind.
type AddSourceMsg struct {
	// Kind is the kind, such as subsonic.
	Kind string
}

// EditSourceMsg asks for the Edit dialog of a source.
type EditSourceMsg struct {
	// Kind is the source's kind.
	Kind string
	// Source is the source, with its address and user as its card shows them.
	Source Source
}

// SignInSourceMsg asks for the dialog that signs in to a source again.
type SignInSourceMsg struct {
	// Kind is the source's kind.
	Kind string
	// Source is the source, with its address and user as its card shows them.
	Source Source
}

// ListedMsg carries what the source registry lists after a change, such as a source added, edited
// or removed through the running gofi.
type ListedMsg struct {
	// Listing is what the registry lists.
	Listing source.Listing
}

// LocalSearchMsg reports whether a search of every source includes the music folders, which is the
// value of the search.local setting after a change of the settings.
type LocalSearchMsg struct {
	// On is the search.local value.
	On bool
}

// AddFolderMsg asks for the Add folder dialog, which hands the folder it adds to Keep.
type AddFolderMsg struct {
	// Keep adds a folder to the music folders.
	Keep func(root string) tea.Cmd
}

// RemoveFolderMsg asks before a music folder is removed.
type RemoveFolderMsg struct {
	// Remove removes the folder from the music folders.
	Remove func() tea.Cmd
	// Folder is the folder.
	Folder string
	// Others reports whether other music folders stay, whose rescan drops the folder's tracks.
	Others bool
}

// ScanProgressMsg tells how far a whole scan of the music folders has come, which the Local card
// shows in place of its status while the scan runs.
type ScanProgressMsg struct {
	// Percent is how far the scan has come, from 0 to 100.
	Percent int
	// Running reports whether the scan runs. The last message of a scan says it ended.
	Running bool
}

// ScannedMsg reports that a scan of the music folders ended, whether the running gofi or the
// first run started it.
type ScannedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Changed reports whether the scan added, changed or removed a track, which the local files'
	// listings and count then show.
	Changed bool
}

// WatchMsg tells how the running gofi follows changes in the music folders, which the Local card's
// details show.
type WatchMsg struct {
	// Status is how the folders are kept current.
	Status source.WatchStatus
}

// ChangedMsg tells every view that one of gofi's own libraries changed, through the TUI or through
// a command outside it, so a view that lists the library lists it again.
type ChangedMsg struct {
	// Kind is the library that changed: [changes.KindFavorites], [changes.KindHistory],
	// [changes.KindPlaylists] or [changes.KindStations].
	Kind changes.Kind
}

// NewPlaylistMsg asks for the New playlist dialog, which creates one of gofi's own playlists, or
// one on a source that lets the user create them.
type NewPlaylistMsg struct {
	// Create creates the playlist on its source, or is nil for one of gofi's own playlists.
	Create func(ctx context.Context, name string) error
	// Then follows the new playlist with its name, such as by adding to it what the Add to
	// playlist menu was asked to add, or is nil for nothing more.
	Then func(name string) tea.Cmd
}

// RenamePlaylistMsg asks for the Rename playlist dialog of a playlist: one of gofi's own, or one
// its source lets the user change.
type RenamePlaylistMsg struct {
	// Rename gives the playlist a new name on its source, or is nil for one of gofi's own
	// playlists, which the dialog renames by Name.
	Rename func(ctx context.Context, name string) error
	// Name is the playlist's name.
	Name string
}

// DeletePlaylistMsg asks before a playlist is deleted: one of gofi's own, or one its source lets
// the user delete.
type DeletePlaylistMsg struct {
	// Delete deletes the playlist, as the question shows it.
	Delete func() tea.Cmd
	// Title is the playlist's name.
	Title string
	// Details are the playlist's track count and length, as the question shows them.
	Details string
}

// AddStationMsg asks for the Add station dialog.
type AddStationMsg struct{}

// EditStationMsg asks for the Edit station dialog of a station the user keeps.
type EditStationMsg struct {
	// Name is what the user calls the station.
	Name string
	// URL is the stream address.
	URL string
	// Genre is the station's genre, or "".
	Genre string
	// Country is the station's country code, or "".
	Country string
	// Logo is the link to the station's logo, or "".
	Logo string
}

// ImportStationsMsg asks for the Import M3U/PLS dialog.
type ImportStationsMsg struct {
	// Known are the stations the user keeps, by name and stream address, which an import leaves
	// out.
	Known []stations.Entry
}

// EditThemeMsg asks for the theme editor on a theme.
type EditThemeMsg struct {
	// Theme is the theme the editor starts from.
	Theme *theme.Theme
	// InPlace reports whether the editor changes the theme itself, with a save that writes over the
	// theme's file. Otherwise it changes a copy.
	InPlace bool
}

// ImportThemeMsg asks for the Import theme dialog.
type ImportThemeMsg struct{}

// ThemeSavedMsg delivers the outcome of saving the theme the editor made or changed. A theme saved
// joins the themes the TUI paints with whether the editor still shows or not.
type ThemeSavedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the editor that asked, which alone takes the outcome.
	Owner any
	// Saved is the theme saved.
	Saved *theme.Theme
	// Path is the file the theme went to, or "" when it was not saved.
	Path string
	// Gen is the save's number in its editor.
	Gen uint64
}

// ThemeKeptMsg delivers the outcome of keeping an imported theme. A theme kept joins the themes the
// TUI paints with whether the dialog still shows or not.
type ThemeKeptMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Kept is the theme kept.
	Kept *theme.Theme
	// Gen is the call's number in its dialog.
	Gen uint64
}

// ThemeExportedMsg reports the export of the theme under the cursor, which the caller reports in a
// toast whether the view still shows or not.
type ThemeExportedMsg struct {
	// Err is why the theme was not written, or nil.
	Err error
	// Name is the theme's name.
	Name string
	// Path is where the theme went.
	Path string
}

// ScrobbleChangedMsg tells the Settings view that a scrobbling service was linked or unlinked,
// so it reads the links again.
type ScrobbleChangedMsg struct{}

// Run turns work into a command that runs outside the update loop, under the context the TUI was
// made with, and delivers the work's message.
type Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd

// Call turns a controller call into a command that runs outside the update loop and reports its
// failure as a [CallFailedMsg], as the TUI's own controller calls report theirs.
type Call func(fn func(ctx context.Context) error) tea.Cmd

// CallFailedMsg reports a failed controller call.
type CallFailedMsg struct {
	// Err is the error the call returned.
	Err error
}

// Ask returns the command that delivers an ask, the message a view sends for the TUI to act on,
// such as opening a dialog or playing what the view lists.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the command.
func Ask(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

// Call returns the editor that asked for the save, and the save's number.
//
// Returns:
//   - any: the editor.
//   - uint64: the save's number.
func (m ThemeSavedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a keep of an imported theme, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m ThemeKeptMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Under is the Run whose work runs under the context passed in.
//
// Parameters:
//   - ctx: the context the work runs under.
//
// Returns:
//   - Run: the runner.
func Under(ctx context.Context) Run {
	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(ctx) }
	}
}

// Calling returns the Call of controller calls whose commands run through run.
//
// Parameters:
//   - run: turns the calls into commands that run outside the update loop.
//
// Returns:
//   - Call: the caller, whose command delivers a [CallFailedMsg] for a failed call and nothing for
//     one that succeeds.
func Calling(run Run) Call {
	return func(fn func(ctx context.Context) error) tea.Cmd {
		return run(func(ctx context.Context) tea.Msg {
			err := fn(ctx)
			if err != nil {
				return CallFailedMsg{Err: err}
			}

			return nil
		})
	}
}

// Timer returns the sleep timer the ask sets.
//
// Parameters:
//   - now: the time the timer is set at, which a wait counts from.
//
// Returns:
//   - sleep.Timer: the timer, the zero timer for off.
func (m SleepMsg) Timer(now time.Time) sleep.Timer {
	if m.Wait > 0 {
		return sleep.In(now, m.Wait)
	}

	return sleep.Timer{At: time.Time{}, TrackEnd: m.TrackEnd}
}
