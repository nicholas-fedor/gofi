// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// replies returns an asker that gives each reply in turn.
//
// Parameters:
//   - values: the replies.
//
// Returns:
//   - secrets.Asker: the asker.
func replies(values ...string) secrets.Asker {
	return func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			reply := values[0]
			values = values[1:]

			return secrets.New(reply), nil
		}
	}
}

// testAdmins returns the admins of a session for the tests that build the model from the
// settings: an indexer and a stations library over the session, and no account admin.
//
// Parameters:
//   - sess: the session.
//
// Returns:
//   - *instanceAdmins: the admins.
func testAdmins(sess *session.Session) *instanceAdmins {
	return &instanceAdmins{
		accounts: nil,
		library: local.NewIndexer(&local.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: nil, Log: nil, Progress: nil, Scanned: nil,
		}),
		stations: stations.NewLibrary(sess.Store, nil),
		radio:    radioLinks{directory: nil, picks: nil},
	}
}

// TestListenRemote covers binding the session's socket, which a command then reaches, and a
// socket that cannot be bound leaving remote control off with a warning.
func TestListenRemote(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	log := zerolog.Nop()

	ln := listenRemote(t.Context(), sess, &log)
	require.NotNil(t, ln)
	require.NoError(t, closeRemote(ln))
	require.NoError(t, closeRemote(nil), "nothing to close without a socket")

	// A regular file where the socket goes is not replaced.
	require.NoError(t, os.WriteFile(sess.Dirs.Socket(), nil, 0o600))
	t.Cleanup(func() { _ = os.Remove(sess.Dirs.Socket()) })

	var out strings.Builder

	warned := zerolog.New(&out)

	assert.Nil(t, listenRemote(t.Context(), sess, &warned))
	assert.Contains(t, out.String(), "remote control is off")
}

// TestServeRemote covers serving the socket until the context ends, answering a command in the
// meantime, nothing served without a socket, and a socket that fails logged.
func TestServeRemote(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	srv := ipc.NewServer(mocks.NewMockController(t), mocks.NewMockResolver(t), mocks.NewMockConfigurer(t),
		mocks.NewMockKeeper(t), &log)

	serveRemote(t.Context(), nil, srv, &log)

	path := filepath.Join(t.TempDir(), "gofi.sock")

	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { serveRemote(ctx, ln, srv, &log) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, client.Close())

	cancel()
	wg.Wait()

	var config net.ListenConfig

	closed, err := config.Listen(t.Context(), "unix", filepath.Join(t.TempDir(), "closed.sock"))
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	var out strings.Builder

	failing := zerolog.New(&out)

	serveRemote(t.Context(), closed, srv, &failing)
	assert.Contains(t, out.String(), "remote control stopped")
}

// TestOpenSecretsLater covers opening the secrets store while the TUI runs: the secrets file
// fails closed, missing or locked, since its passphrase is never asked for on the terminal the
// TUI holds.
func TestOpenSecretsLater(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	_, err = sess.Settings.Set(t.Context(), "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	open := openSecretsLater(sess)

	_, err = open(t.Context())
	require.ErrorIs(t, err, secrets.ErrNoFile)

	require.NoError(t, secrets.CreateFile(sess.Dirs.SecretsFile(), secrets.New("pw"), secrets.FileOptions{WorkFactor: 10}))

	_, err = open(t.Context())
	require.ErrorIs(t, err, secrets.ErrLocked)
}

// TestUseSecretsFileLater covers keeping credentials in a new secrets file through the session,
// which the flows then use in place of a keyring that cannot be reached, a passphrase whose
// repeat differs, and the choice of the file saved in the settings.
func TestUseSecretsFileLater(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	unreachable := func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	creds := secrets.NewHolder(nil, unreachable, useSecretsFileLater(sess))
	ctx := t.Context()

	require.ErrorIs(t, creds.CheckSecrets(ctx), secrets.ErrUnavailable)
	require.ErrorIs(t, creds.KeepSecretsFile(ctx, replies("one", "two")), session.ErrPassphraseMismatch)
	require.NoError(t, creds.KeepSecretsFile(ctx, replies(designtest.BoardPassword, designtest.BoardPassword)))
	require.NoError(t, creds.CheckSecrets(ctx), "the flows use the file from now on")

	backend, err := sess.Backend(ctx)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend)
}

// TestNewAdmins covers the messages the running gofi's keepers send the TUI: a station a command
// adds, a playlist it creates, a favorite it marks and a play it records each tell the TUI what
// changed, a scan of the music folders tells it how far the scan came and that the index
// changed, and a source a command puts in search tells it the source's key.
func TestNewAdmins(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	ctx := t.Context()
	tree := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(tree, os.DirFS(filepath.Join("..", "..", "sources", "local", "testdata", "music"))))

	var sent []tea.Msg

	log := zerolog.Nop()
	srcs := &playerSources{
		creds: nil, registry: sources.NewRegistry(), pods: nil, connector: testConnector(), conns: nil,
		videos: youtubeSet{paste: youtube.NewLinkHolder(), list: nil},
	}
	admins := newAdmins(sess, srcs, nil, nil, func(msg tea.Msg) { sent = append(sent, msg) },
		radioLinks{directory: nil, picks: nil}, &log)

	station, err := admins.stationKeeper.AddStation(ctx, "FIP", "https://fip.example/stream", stations.Details{})
	require.NoError(t, err)
	assert.Equal(t, []tea.Msg{stationsChangedMsg{}}, sent)

	sent = nil

	_, err = admins.playlists.Create(ctx, "Focus")
	require.NoError(t, err)

	fav := favorites.FromStation(&station)
	_, err = admins.favorites.Add(ctx, &fav)
	require.NoError(t, err)

	require.NoError(t, admins.history.Record(ctx, &history.Heard{
		Started: time.Now(), StreamTitle: "", Heard: 30 * time.Second,
		Item: playback.Item{Source: sources.LocalKey, Ref: filepath.Join(tree, "x.flac"), Title: "x"},
	}))
	assert.Equal(t, []tea.Msg{playlistsChangedMsg{}, favoritesChangedMsg{}, historyChangedMsg{}}, sent)

	sent = nil

	require.NoError(t, admins.library.KeepFolders(ctx, []string{tree}))

	_, err = admins.keeper.ScanLibrary(ctx, nil)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(sent), 3)
	assert.Equal(t, scanProgressMsg{percent: 0, running: true}, sent[0])
	assert.Equal(t, scanProgressMsg{percent: 100, running: false}, sent[len(sent)-2])
	assert.Equal(t, libraryScannedMsg{err: nil, changed: true}, sent[len(sent)-1])

	sent = nil

	_, err = admins.keeper.SetInSearch(ctx, "local", false)
	require.NoError(t, err)
	assert.Equal(t, []tea.Msg{sourcesview.SearchMsg{Err: nil, Key: sources.LocalKey, On: false}}, sent)
}
