// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecard

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Listed returns how a source's status shows beside its name in the sidebar, the source menu and
// the full player:
//   - a dot in the success color when connected.
//   - a dim dot when not checked yet.
//   - a triangle and sign in in the warning color.
//   - a cross and offline in the error color.
//
// Parameters:
//   - status: the status.
//
// Returns:
//   - Badge: the mark, the word and their color.
func Listed(status source.Status) Badge {
	switch status {
	case source.StatusConnected:
		return Badge{Mark: style.GlyphStatus, Word: "", Tone: theme.Success}
	case source.StatusSignIn:
		return Badge{Mark: style.GlyphSignIn, Word: SignInCopy, Tone: theme.Warning}
	case source.StatusOffline:
		return Badge{Mark: style.GlyphFailed, Word: OfflineCopy, Tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot.
		return Badge{Mark: style.GlyphStatus, Word: "", Tone: theme.TextDim}
	}
}

// Label returns what follows a source's name in the sidebar and the source menu: the status word
// of a server that needs attention, or else the count once it is known.
//
// Parameters:
//   - badge: how the source's status shows.
//   - count: how many the source lists.
//   - counted: whether count is known.
//
// Returns:
//   - string: the label, or "" when there is nothing to say.
//   - theme.Token: the label's color.
func Label(badge *Badge, count int, counted bool) (string, theme.Token) {
	switch {
	case badge.Word != "":
		return badge.Word, badge.Tone
	case counted:
		return format.Thousands(count), theme.TextDim
	default:
		return "", theme.TextDim
	}
}

// MenuRow returns how a source shows in a source menu away from the cursor, on the menu's
// surface: its status mark, its name and its label.
//
// Parameters:
//   - name: the source's display name.
//   - status: what the last call said about the source.
//   - count: how many albums the source holds.
//   - counted: whether count is known.
//   - pal: the styles to draw with.
//
// Returns:
//   - menu.Row: the row's texts and styles.
func MenuRow(name string, status source.Status, count int, counted bool, pal *style.Palette) menu.Row {
	badge := Listed(status)
	label, tone := Label(&badge, count, counted)

	return menu.Row{
		Mark:       badge.Mark,
		Name:       name,
		Label:      label,
		MarkStyle:  pal.Style(badge.Tone, theme.Surface, false),
		NameStyle:  pal.Style(theme.Text, theme.Surface, false),
		LabelStyle: pal.Style(tone, theme.Surface, false),
	}
}
