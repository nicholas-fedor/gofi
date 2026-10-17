// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package historycli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/playlistcli"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
)

// Listing plays.
const (
	// columnGap is the space between the columns of a list.
	columnGap = 2
	// unknown stands for a length that is not known.
	unknown = "-"
	// startedLayout shows when a play started, to the minute.
	startedLayout = "2006-01-02 15:04"
)

// ErrNeedsYes is returned for a clear with no terminal to ask on and no --yes.
var ErrNeedsYes = errors.New("clearing the history asks first: pass --yes when no terminal can answer")

// List writes the newest plays, one per line: when each started, its title, artist, album and
// length. A station's play shows the station's name, and the stream title it named when the play
// counted in the artist's place.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//   - limit: the most plays to list, or 0 for every play.
//
// Returns:
//   - error: the query or write failure.
func List(ctx context.Context, out io.Writer, sess *session.Session, limit int) error {
	page, err := history.NewLog(sess.Store).List(ctx, sources.ListQuery{Offset: 0, Limit: max(limit, 0)})
	if err != nil {
		return err //nolint:wrapcheck // history errors already say what failed.
	}

	if len(page.Items) == 0 {
		return write(out, "No plays yet.\n")
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for i := range page.Items {
		play := &page.Items[i]

		artist := play.Artist
		if play.StreamTitle != "" {
			artist = play.StreamTitle
		}

		_, err = fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", play.Started.Format(startedLayout), play.Title, artist,
			play.Album, clock(play.Duration))
		if err != nil {
			return fmt.Errorf("write plays: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("write plays: %w", err)
	}

	if len(page.Items) < page.Total {
		return write(out, "The %d newest of %s.\n", len(page.Items), plays(page.Total))
	}

	return nil
}

// Clear deletes every play, once confirm says yes. While gofi runs, the running gofi clears them.
//
// Parameters:
//   - ctx: bounds the read, connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - confirm: asks whether to clear the plays.
//
// Returns:
//   - error: [ErrNeedsYes] from confirm, or the read, connect or write failure.
func Clear(ctx context.Context, out io.Writer, dataDir string, confirm playlistcli.Confirm) error {
	total, err := count(ctx, dataDir)
	if err != nil {
		return err
	}

	if total == 0 {
		return write(out, "The history is empty.\n")
	}

	yes, err := confirm(fmt.Sprintf("Clear the history of %s? [y/N] ", plays(total)))
	if err != nil {
		return err
	}

	if !yes {
		return write(out, "Kept the history.\n")
	}

	return remotecli.WithOwner(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error {
			return cleared(out)(client.ClearHistory(ctx))
		},
		func(ctx context.Context, sess *session.Session) error {
			return cleared(out)(history.NewLog(sess.Store).Clear(ctx))
		},
	)
}

// TerminalConfirm asks on the terminal, as [playlistcli.TerminalConfirm] does, and without a
// terminal on in refuses with [ErrNeedsYes].
//
// Parameters:
//   - in: where answers come from, usually standard input.
//   - out: where the questions go, usually standard error.
//
// Returns:
//   - playlistcli.Confirm: the confirmation.
func TerminalConfirm(in *os.File, out io.Writer) playlistcli.Confirm {
	ask := playlistcli.TerminalConfirm(in, out)

	return func(question string) (bool, error) {
		yes, err := ask(question)
		if errors.Is(err, playlistcli.ErrNeedsYes) {
			return false, ErrNeedsYes
		}

		return yes, err
	}
}

// cleared reports a clear.
//
// Parameters:
//   - out: where the result is reported.
//
// Returns:
//   - func(int, error) error: takes the clear's results and reports them, or returns its
//     failure.
func cleared(out io.Writer) func(int, error) error {
	return func(n int, err error) error {
		if err != nil {
			return err
		}

		return write(out, "Cleared %s.\n", plays(n))
	}
}

// count reads how many plays there are from the database, alongside a running gofi.
//
// Parameters:
//   - ctx: bounds opening and the query.
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - int: how many plays there are.
//   - error: the open or query failure.
func count(ctx context.Context, dataDir string) (int, error) {
	sess, err := session.OpenReadOnly(ctx, dataDir)
	if err != nil {
		return 0, fmt.Errorf("open session: %w", err)
	}

	page, err := history.NewLog(sess.Store).List(ctx, sources.ListQuery{Offset: 0, Limit: 1})

	err = errors.Join(err, sess.Close())
	if err != nil {
		return 0, err
	}

	return page.Total, nil
}

// clock shows a length as H:MM:SS, or M:SS under an hour.
//
// Parameters:
//   - length: the length.
//
// Returns:
//   - string: the clock, or - when the length is unknown.
func clock(length time.Duration) string {
	if length <= 0 {
		return unknown
	}

	hours, minutes, rest := length/time.Hour, length%time.Hour/time.Minute, length%time.Minute/time.Second

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, rest)
	}

	return fmt.Sprintf("%d:%02d", minutes, rest)
}

// plays counts plays in words.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: such as 1 play or 12 plays.
func plays(n int) string {
	if n == 1 {
		return "1 play"
	}

	return strconv.Itoa(n) + " plays"
}

// write writes a formatted line.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func write(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format, args...)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}
