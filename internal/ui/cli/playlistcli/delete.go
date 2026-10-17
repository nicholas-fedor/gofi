// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Confirm asks a yes or no question, and reports whether the answer is yes.
type Confirm func(question string) (bool, error)

// ErrNeedsYes is returned for a delete with no terminal to ask on and no --yes.
var ErrNeedsYes = errors.New("deleting a playlist asks first: pass --yes when no terminal can answer")

// Delete deletes a playlist with its entries, once confirm says yes. While gofi runs, the running
// gofi deletes it.
//
// Parameters:
//   - ctx: bounds the read, connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - confirm: asks whether to delete it.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoPlaylist], [ErrNeedsYes] from confirm,
//     or the read, connect or write failure.
func Delete(ctx context.Context, out io.Writer, dataDir, name string, confirm Confirm) error {
	playlist, err := find(ctx, dataDir, name)
	if err != nil {
		return err
	}

	yes, err := confirm(fmt.Sprintf("Delete %s and its %s? [y/N] ", playlist.Name, tracks(playlist.Count)))
	if err != nil {
		return err
	}

	if !yes {
		return write(out, "Kept %s.\n", playlist.Name)
	}

	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		// The playlist the question named, as found then, rather than another lookup of name.
		deleted, deleteErr := keeper.DeletePlaylist(ctx, playlist.Name)
		if deleteErr != nil {
			return deleteErr //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return write(out, "Deleted %s.\n", deleted.Name)
	})
}

// Yes answers yes to every question, for --yes.
//
// Parameters:
//   - _: the question, which goes unasked.
//
// Returns:
//   - bool: always true.
//   - error: always nil.
func Yes(string) (bool, error) {
	return true, nil
}

// TerminalConfirm asks on the terminal: the question goes to out and the answer, y or yes in
// any case, comes from in. Without a terminal on in, it refuses rather than read an answer a
// script did not mean to give.
//
// Parameters:
//   - in: where answers come from, usually standard input.
//   - out: where the questions go, usually standard error.
//
// Returns:
//   - Confirm: the confirmation.
func TerminalConfirm(in *os.File, out io.Writer) Confirm {
	return func(question string) (bool, error) {
		if !term.IsTerminal(int(in.Fd())) {
			return false, ErrNeedsYes
		}

		return ask(in, out, question)
	}
}

// ask writes a question and reads its answer.
//
// Parameters:
//   - in: where the answer comes from.
//   - out: where the question goes.
//   - question: the question.
//
// Returns:
//   - bool: whether the answer is y or yes, in any case.
//   - error: the write or read failure.
func ask(in io.Reader, out io.Writer, question string) (bool, error) {
	_, err := io.WriteString(out, question)
	if err != nil {
		return false, fmt.Errorf("ask: %w", err)
	}

	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read answer: %w", err)
	}

	answer := strings.ToLower(strings.TrimSpace(line))

	return answer == "y" || answer == "yes", nil
}

// find reads the playlist a name names from the database, alongside a running gofi.
//
// Parameters:
//   - ctx: bounds opening and the query.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist.
//   - error: [playlists.ErrNoPlaylist], or the open or query failure.
func find(ctx context.Context, dataDir, name string) (playlists.Playlist, error) {
	sess, err := session.OpenReadOnly(ctx, dataDir)
	if err != nil {
		return playlists.Playlist{}, fmt.Errorf("open session: %w", err)
	}

	playlist, err := playlists.NewLibrary(sess.Store).Find(ctx, name)

	err = errors.Join(err, sess.Close())
	if err != nil {
		return playlists.Playlist{}, err
	}

	return playlist, nil
}
