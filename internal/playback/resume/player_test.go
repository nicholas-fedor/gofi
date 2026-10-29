// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestRestore covers loading the saved queue into a controller, stopped at the saved entry. It
// also covers an empty store, which restores an empty queue.
func TestRestore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")

	empty := newPlayer(t)
	require.NoError(t, Restore(ctx, empty.ctrl, db))

	none, err := empty.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Empty(t, none.Queue)

	first := newPlayer(t)
	require.NoError(t, first.ctrl.Play(ctx, items, 1))
	require.NoError(t, first.ctrl.Pause(ctx))

	before, err := first.ctrl.State(ctx)
	require.NoError(t, err)

	saved := before.Saved()
	require.NoError(t, Save(ctx, db, &saved))

	second := newPlayer(t)
	require.NoError(t, Restore(ctx, second.ctrl, db))

	after, err := second.ctrl.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, refs(&before), refs(&after))
	assert.Equal(t, current(&before), current(&after))
	assert.Equal(t, playback.StatusStopped, after.Status)
}

// TestRestoreLoadFailure covers a store that cannot be read, which restores nothing.
func TestRestoreLoadFailure(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	p := newPlayer(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.Error(t, Restore(ctx, p.ctrl, db))
}

// TestFollow covers saving the queue on the way out, and logging nothing when the saves
// succeed.
func TestFollow(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	p := newPlayer(t)

	var out strings.Builder

	log := zerolog.New(&out)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		Follow(ctx, p.ctrl, db, &log)
	}()

	items := fixtures(t, "s16-44k.wav", "vorbis-44k.ogg")
	require.NoError(t, p.ctrl.Play(t.Context(), items, 1))
	require.NoError(t, p.ctrl.Pause(t.Context()))

	cancel()
	<-done

	loaded, err := Load(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, items, loaded.Items)
	assert.Empty(t, out.String())
}
