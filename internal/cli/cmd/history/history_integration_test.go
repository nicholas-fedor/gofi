// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history_test

import (
	"bytes"
	"io"
	"testing"
	"time"

	sourcecmd "github.com/nicholas-fedor/gofi/internal/cli/cmd/source"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// started is when the tests' first play starts.
var started = time.Date(2026, time.October, 13, 9, 0, 0, 0, time.UTC)

// gofi runs the root command with arguments against a data directory, with no terminal on its
// input.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - args: the command line after the data directory flag.
//
// Returns:
//   - string: what the command wrote.
//   - error: the command's failure.
func gofi(t *testing.T, data string, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := cmd.NewRootCmd(sourcecmd.Deps{}, nil, nil, nil)
	root.SetArgs(append([]string{"--data-dir", data}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// recordPlays keeps a track's play and then a station's a minute later in db.
//
// Parameters:
//   - t: the test.
//   - db: the database.
func recordPlays(t *testing.T, db *store.Store) {
	t.Helper()

	plays := history.NewLog(db)

	require.NoError(t, plays.Record(t.Context(), &history.Heard{
		Started: started, StreamTitle: "", Heard: 30 * time.Second, Item: queue.Item{
			Source: "local", Ref: "/music/Angel.flac", Title: "Angel", Artist: "Massive Attack", Album: "Mezzanine",
			Duration: 6*time.Minute + 19*time.Second,
		},
	}))
	require.NoError(t, plays.Record(t.Context(), &history.Heard{
		Started: started.Add(time.Minute), StreamTitle: "Air - Alone in Kyoto", Heard: 30 * time.Second,
		Item: queue.Item{Source: "radio", Ref: "https://ice.somafm.com/groovesalad", Title: "Groove Salad"},
	}))
}

// at shows when a play started.
//
// Parameters:
//   - minutes: the minutes after started.
//
// Returns:
//   - string: the local time, to the minute.
func at(minutes int) string {
	return time.Unix(started.Add(time.Duration(minutes)*time.Minute).Unix(), 0).Format("2006-01-02 15:04")
}

// TestHistoryCommands covers the history commands without a running gofi:
//   - listing the plays newest first, a station's play with its stream title.
//   - listing them up to a limit.
//   - clearing them needs --yes without a terminal.
//   - an empty history.
func TestHistoryCommands(t *testing.T) {
	t.Parallel()

	data := storetest.DataDir(t)

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	recordPlays(t, sess.Store)
	require.NoError(t, sess.Close())

	out, err := gofi(t, data, "history")
	require.NoError(t, err)
	assert.Equal(t, at(1)+"  Groove Salad  Air - Alone in Kyoto             -\n"+
		at(0)+"  Angel         Massive Attack        Mezzanine  6:19\n", out)

	out, err = gofi(t, data, "history", "--limit", "1")
	require.NoError(t, err)
	assert.Equal(t, at(1)+"  Groove Salad  Air - Alone in Kyoto    -\nThe 1 newest of 2 plays.\n", out)

	_, err = gofi(t, data, "history", "clear")
	require.EqualError(t, err, "clearing the history asks first: pass --yes when no terminal can answer")

	out, err = gofi(t, data, "history", "clear", "--yes")
	require.NoError(t, err)
	assert.Equal(t, "Cleared 2 plays.\n", out)

	out, err = gofi(t, data, "history")
	require.NoError(t, err)
	assert.Equal(t, "No plays yet.\n", out)

	out, err = gofi(t, data, "history", "clear", "--yes")
	require.NoError(t, err)
	assert.Equal(t, "The history is empty.\n", out)

	_, err = gofi(t, data, "history", "now")
	require.Error(t, err, "history takes no argument")
}

// TestHistoryCommandsRunning covers the history commands while gofi runs. The history command reads
// the database alongside it, and history clear goes through it.
func TestHistoryCommandsRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	sess := ipctest.ServeFavorites(t, data, remotemocks.NewMockController(t))
	recordPlays(t, sess.Store)

	out, err := gofi(t, data, "history", "-n", "0")
	require.NoError(t, err)
	assert.Contains(t, out, "Angel")

	out, err = gofi(t, data, "history", "clear", "-y")
	require.NoError(t, err)
	assert.Equal(t, "Cleared 2 plays.\n", out)

	page, err := history.NewLog(sess.Store).List(t.Context(), catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Zero(t, page.Total, "the running gofi cleared the plays")
}
