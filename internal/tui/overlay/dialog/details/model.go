// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// detailsDialog shows the details of one track over the main panel, titled with the track's title,
// above a Close button at its bottom right. A row shows only where the track has something to say,
// and the rows below a missing one move up.
//
// The dialog holds no lock, so only the update loop may use it.
type detailsDialog struct {
	// now returns the time a last play is told against.
	now func() time.Time
	// title is the track's title, in the top border.
	title string
	// ref is the track's Ref, which its plays are counted under.
	ref string
	// source is the name of the track's source, which its server's count names.
	source string
	// rows are the details, in display order.
	rows []detailRow
}

// detailRow is one detail, with a label and what it says.
type detailRow struct {
	// Label names the detail, such as Artist.
	Label string
	// Value is what the detail says, such as Massive Attack.
	Value string
}

// Labels of the details the dialog adds to the ones the Now playing view shares.
const (
	// artistLabel names the track's artist.
	artistLabel = "Artist"
	// albumLabel names the track's album.
	albumLabel = "Album"
	// yearLabel names the track's year.
	yearLabel = "Year"
	// genreLabel names the track's genre.
	genreLabel = "Genre"
	// trackLabel names the track's place on its album.
	trackLabel = "Track"
	// lengthLabel names the track's length.
	lengthLabel = "Length"
	// fileLabel names the file the track plays from.
	fileLabel = "File"
)

// Copy of the ReplayGain row, which reads track −7.1 dB · album −6.8 dB.
const (
	// trackGain comes before the track gain.
	trackGain = "track "
	// albumGain comes before the album gain.
	albumGain = "album "
)

// closeControl is the Close button, the dialog's one control.
const closeControl = 0

// The details dialog is an open dialog, which shows over the main panel.
var (
	_ dialog.Dialog    = (*detailsDialog)(nil)
	_ dialog.OverPanel = (*detailsDialog)(nil)
)

// newDialog returns the dialog of a track's details, with its play counts to come.
//
// Parameters:
//   - asked: the track, its source's name, and its file.
//   - now: returns the time a last play is told against.
//
// Returns:
//   - *detailsDialog: the dialog.
func newDialog(asked *ask.DetailsMsg, now func() time.Time) *detailsDialog {
	track := &asked.Track
	year := ""

	if track.Year > 0 {
		year = strconv.Itoa(track.Year)
	}

	length := ""
	if track.Duration > 0 {
		length = format.Clock(track.Duration)
	}

	all := []detailRow{
		{Label: artistLabel, Value: track.Artist},
		{Label: albumLabel, Value: track.Album},
		{Label: yearLabel, Value: year},
		{Label: genreLabel, Value: track.Genre},
		{Label: trackLabel, Value: caption.TrackPlace(track.Disc, track.Number, 0)},
		{Label: lengthLabel, Value: length},
		{Label: caption.FormatLabel, Value: caption.Encoding(track.Format)},
		{Label: caption.GainLabel, Value: gains(&track.Gain)},
		{Label: caption.SourceLabel, Value: asked.Source},
		{Label: fileLabel, Value: asked.File},
	}

	return &detailsDialog{
		now: now, title: track.Title, ref: track.Ref, source: asked.Source,
		rows: slices.DeleteFunc(all, func(row detailRow) bool { return strings.TrimSpace(row.Value) == "" }),
	}
}

// Land takes in the track's play counts, which add their row after its source, before its file.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - cmd: nil.
//   - closed: false.
//   - ok: whether the message was the track's play counts.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *detailsDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	counted, isCount := msg.(countedMsg)
	if !isCount || counted.ref != d.ref {
		return nil, false, false
	}

	at := len(d.rows)
	if last := len(d.rows) - 1; last >= 0 && d.rows[last].Label == fileLabel {
		at = last
	}

	d.rows = slices.Insert(d.rows, at, playRows(&counted, d.source, d.now())...)

	return nil, false, true
}

// OverPanel marks the dialog as one that shows over the main panel, beside the row it tells of.
func (d *detailsDialog) OverPanel() {}

// Release drops nothing, since the dialog has nothing that must be dropped as it closes.
func (d *detailsDialog) Release() {}

// gains describes the ReplayGain tags of a track, such as track −7.1 dB · album −6.8 dB, with each
// gain the track's tags give.
//
// Parameters:
//   - gain: the track's tags.
//
// Returns:
//   - string: the gains, or "" when the tags give none.
func gains(gain *audio.Gain) string {
	track, album := "", ""

	if gain.TrackGainKnown {
		track = trackGain + format.Decibels(gain.TrackGain)
	}

	if gain.AlbumGainKnown {
		album = albumGain + format.Decibels(gain.AlbumGain)
	}

	return format.Join(track, album)
}
