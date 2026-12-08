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

// Spec returns the spec of the playlist dialogs a view requests:
//   - the New playlist dialog, which follows the new playlist with the command the ask gives.
//   - the Rename playlist dialog.
//   - the question before a playlist is deleted.
//
// A change that went through tells the views that the playlists changed. The New playlist and
// Rename playlist asks open nothing while gofi keeps no playlists, unless the ask saves through the
// playlist's source. The question before a delete deletes as its ask says.
//
// Parameters:
//   - lib: gofi's own playlists, or nil while gofi keeps none.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(lib Library) dialog.Spec {
	return dialog.Spec{
		Stray: nil,
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			switch msg := msg.(type) {
			case ask.RenamePlaylistMsg:
				if lib == nil && msg.Rename == nil {
					return nil, nil, true
				}

				return open(lib, rt, msg), nil, true
			case ask.DeletePlaylistMsg:
				return open(lib, rt, msg), nil, true
			case ask.NewPlaylistMsg:
				if lib == nil && msg.Create == nil {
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
func open(lib Library, rt *dialog.Runtime, msg tea.Msg) dialog.Dialog {
	changed := func(string) tea.Cmd { return ask.Ask(ask.ChangedMsg{Kind: changes.KindPlaylists}) }

	switch msg := msg.(type) {
	case ask.NewPlaylistMsg:
		done := changed
		if msg.Then != nil {
			done = msg.Then
		}

		create := msg.Create
		if create == nil {
			create = func(ctx context.Context, name string) error {
				_, err := lib.Create(ctx, name)

				return err //nolint:wrapcheck // The save below says what failed.
			}
		}

		return newCreate(nameDeps{
			Save: func(ctx context.Context, name string) error {
				return wrapped("create playlist", create(ctx, name))
			},
			Done: done, Run: rt.Run,
		})
	case ask.RenamePlaylistMsg:
		name, rename := msg.Name, msg.Rename
		if rename == nil {
			rename = func(ctx context.Context, newName string) error {
				_, err := lib.Rename(ctx, name, newName)

				return err //nolint:wrapcheck // The save below says what failed.
			}
		}

		return newRename(nameDeps{
			Save: func(ctx context.Context, newName string) error {
				return wrapped("rename playlist", rename(ctx, newName))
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
