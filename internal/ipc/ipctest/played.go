// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipctest

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// recordingPlayer is a player that keeps the items it is told to play and plays nothing.
type recordingPlayer struct {
	// played are the items of the last play.
	played []queue.Item
	// mu guards played.
	mu sync.Mutex
}

var _ podcasts.Player = (*recordingPlayer)(nil)

// Played returns the queue item the running gofi plays for an episode of a podcast in db.
//
// The item is the one the podcast play method hands the player. The method gets the podcast and
// the episode as gofi podcast play names them. It runs on a socket of its own in the test's
// temporary directory until Played returns. The player records the item and plays no audio.
//
// Parameters:
//   - t: the test.
//   - db: the database with the podcast and its episodes.
//   - podcast: the podcast's title, part of it, or its feed address.
//   - episode: the episode's title or its number. The newest episode is number 1. An empty name
//     picks the newest episode not finished.
//
// Returns:
//   - queue.Item: the episode's item.
func Played(t *testing.T, db *store.Store, podcast, episode string) queue.Item {
	t.Helper()

	path := filepath.Join(t.TempDir(), "p")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	player := &recordingPlayer{played: nil, mu: sync.Mutex{}}
	srv := ipc.NewServer(&ipc.ServerOptions{Takeover: nil, Quit: nil, Log: &log})
	podcasts.Serve(srv, podcasts.NewLibrary(db, httpx.NewClient()), player)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	defer func() {
		cancel()
		wg.Wait()
	}()

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	defer func() { _ = client.Close() }()

	_, err = podcasts.Remote{Client: client}.Play(t.Context(), podcast, episode)
	require.NoError(t, err)

	player.mu.Lock()
	defer player.mu.Unlock()

	require.Len(t, player.played, 1, "a podcast play plays the one episode")

	return player.played[0]
}

// Play keeps items as the last play's and plays nothing.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - playback.State: the zero state, since nothing plays.
//   - error: nil.
func (p *recordingPlayer) Play(_ context.Context, items []queue.Item, _ int) (playback.State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.played = append([]queue.Item(nil), items...)

	return playback.State{}, nil
}
