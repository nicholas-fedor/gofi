// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Library is gofi's own playlists, as the playlist dialogs name them.
type Library interface {
	// Create creates an empty playlist.
	Create(ctx context.Context, name string) (playlists.Playlist, error)
	// Rename renames a playlist.
	Rename(ctx context.Context, name, newName string) (playlists.Playlist, error)
}

// deleteCopy starts the delete question's title, before the playlist's name, and is its button.
const deleteCopy = "Delete"

// Spec returns the spec of the playlist dialogs a view asks for: the New playlist dialog, which
// follows the new playlist with what the ask names, the Rename playlist dialog, and the question
// before a playlist is deleted. A change that went through tells the views that gofi's own
// playlists changed. The asks open nothing while gofi keeps no playlists.
//
// Parameters:
//   - lib: gofi's own playlists, or nil while gofi keeps none.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(lib Library) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			switch msg := msg.(type) {
			case ask.NewPlaylistMsg, ask.RenamePlaylistMsg, ask.DeletePlaylistMsg:
				if lib == nil {
					return nil, nil, true
				}

				return open(lib, rt, msg), nil, true
			default:
				return nil, nil, false
			}
		},
		Land: nil,
	}
}

// open opens the dialog an ask names.
//
// Parameters:
//   - lib: gofi's own playlists.
//   - rt: runs the dialog's calls.
//   - msg: the ask.
//
// Returns:
//   - dialog.Dialog: the dialog.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func open(lib Library, rt *view.Runtime, msg tea.Msg) dialog.Dialog {
	changed := func(string) tea.Cmd { return ask.Ask(ask.ChangedMsg{Kind: changes.KindPlaylists}) }

	switch msg := msg.(type) {
	case ask.NewPlaylistMsg:
		done := changed
		if msg.Then != nil {
			done = msg.Then
		}

		return NewCreate(Deps{
			Save: func(ctx context.Context, name string) error {
				_, err := lib.Create(ctx, name)

				return wrapped("create playlist", err)
			},
			Done: done, Run: rt.Run,
		})
	case ask.RenamePlaylistMsg:
		name := msg.Name

		return NewRename(Deps{
			Save: func(ctx context.Context, newName string) error {
				_, err := lib.Rename(ctx, name, newName)

				return wrapped("rename playlist", err)
			},
			Done: changed, Run: rt.Run,
		}, name)
	case ask.DeletePlaylistMsg:
		return confirm.Panel{Dialog: confirm.New(deleteCopy+" "+msg.Title, deleteCopy, []confirm.Line{
			{Text: msg.Details, Tone: theme.TextMuted},
		}, msg.Delete)}
	default:
		return nil
	}
}

// wrapped returns an error with what failed before it, or nil for no error.
//
// Parameters:
//   - action: what failed, such as create playlist.
//   - err: the error, or nil.
//
// Returns:
//   - error: the wrapped error, or nil.
func wrapped(action string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", action, err)
}
