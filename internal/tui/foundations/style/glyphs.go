// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import "github.com/nicholas-fedor/gofi/internal/format"

// Glyphs of rows and their state, from the design's glyph inventory.
const (
	// GlyphPlaying marks the playing row.
	GlyphPlaying = "▶"
	// GlyphPending fills a row that is still loading.
	GlyphPending = "…"
	// GlyphLoading starts the row or the text shown while something loads, and the mark of a
	// player whose entry opens or whose station redials.
	GlyphLoading = "◐"
	// GlyphFailed starts the row or the text shown where something failed to load.
	GlyphFailed = "×"
	// GlyphDone marks a call that succeeded.
	GlyphDone = "✓"
	// GlyphStatus marks a source that is connected or not checked yet.
	GlyphStatus = "●"
	// GlyphSignIn marks a source or a service that needs signing in again.
	GlyphSignIn = "▲"
	// GlyphSelected marks the selected rows at a list's left edge.
	GlyphSelected = "▎"
	// GlyphFavorite marks a favorite in a row's marker cell and after the player's title.
	GlyphFavorite = "*"
	// GlyphScroll draws a list's scrollbar, its track and its thumb, in the right half of the cell.
	GlyphScroll = "▐"
)

// Glyphs of the controls, from the design's glyph inventory.
const (
	// GlyphPlay is the play control.
	GlyphPlay = "▶"
	// GlyphShuffle is the shuffle control.
	GlyphShuffle = "⇄"
	// GlyphRepeat is the repeat control.
	GlyphRepeat = "↻"
	// GlyphStar is the favorite control while what plays is a favorite.
	GlyphStar = "★"
	// GlyphStarOutline is the favorite control while what plays is no favorite, and the icon of
	// the sidebar's Favorites.
	GlyphStarOutline = "☆"
	// GlyphRecent is the icon of the sidebar's Recently played.
	GlyphRecent = "↺"
	// GlyphSleep marks the sleep timer in the title bar.
	GlyphSleep = "☾"
	// GlyphAscending marks the column a list is ordered by, lowest value first.
	GlyphAscending = "↑"
	// GlyphDescending marks the column a list is ordered by, highest value first.
	GlyphDescending = "↓"
	// GlyphNote marks the track that plays.
	GlyphNote = "♪"
	// GlyphMuted takes the note's place before the volume while the output is muted.
	GlyphMuted = "×"
	// GlyphAdd marks a control that adds, such as the row that adds a source.
	GlyphAdd = "+"
	// GlyphCaret follows the text typed into an input.
	GlyphCaret = "▏"
	// CaretCells is how many cells GlyphCaret takes.
	CaretCells = 1
	// GlyphMask shows in place of each character of a masked input, such as a password.
	GlyphMask = "•"
	// GlyphUnderline is the character of the line under the field in focus.
	GlyphUnderline = "▔"
	// GlyphChecked marks a choice that is checked, such as a station Import adds.
	GlyphChecked = "■"
	// GlyphUnchecked marks a choice that is not checked.
	GlyphUnchecked = "□"
	// GlyphChosen marks the one choice chosen, such as a Plex server.
	GlyphChosen = "●"
	// GlyphNotChosen marks the other choices.
	GlyphNotChosen = "○"
	// GlyphStepDown lowers a stepper's value.
	GlyphStepDown = "‹"
	// GlyphStepUp raises a stepper's value.
	GlyphStepUp = "›"
	// MenuArrow marks a toolbar picker that opens a menu.
	MenuArrow = " ▾"
)

// Glyphs that set text apart, from the design's glyph inventory.
const (
	// GlyphRule draws horizontal rules and the dashes of panel borders.
	GlyphRule = "─"
	// Separator joins the parts of a line of details, such as an artist and an album, as
	// [format.Separator] does.
	Separator = format.Separator
)

// Glyphs of the transport controls and the progress bar, from the design's glyph inventory.
const (
	// GlyphPrevBar is the bar of the previous track control, before its arrow.
	GlyphPrevBar = "▏"
	// GlyphPrev is the arrow of the previous track control.
	GlyphPrev = "◀"
	// GlyphNext is the arrow of the next track control.
	GlyphNext = "▶"
	// GlyphNextBar is the bar of the next track control, after its arrow.
	GlyphNextBar = "▕"
	// GlyphPauseLeft is the left bar of the pause glyph.
	GlyphPauseLeft = "▐"
	// GlyphPauseRight is the right bar of the pause glyph.
	GlyphPauseRight = "▌"
	// GlyphRepeatOne is the repeat glyph of repeat one.
	GlyphRepeatOne = "↻1"
	// GlyphFill is the played part of the progress bar.
	GlyphFill = "━"
	// GlyphKnob marks the position on the progress bar.
	GlyphKnob = "●"
	// GlyphTrack is the part of the progress bar still to play.
	GlyphTrack = "─"
)

// Icons the sidebar shows before the views' names, from the sidebar boards. The rows of
// Favorites and Recently played show the icon of the view of their kind.
const (
	// IconArtists is the Artists view's icon.
	IconArtists = "♫"
	// IconAlbums is the Albums view's icon.
	IconAlbums = "◉"
	// IconTracks is the Tracks view's icon.
	IconTracks = "♪"
	// IconQueue is the Queue view's icon.
	IconQueue = "≡"
	// IconRadio is the Radio view's icon.
	IconRadio = "◎"
	// IconPlaylists is the Playlists view's icon.
	IconPlaylists = "◇"
)
