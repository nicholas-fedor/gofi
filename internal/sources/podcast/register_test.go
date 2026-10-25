// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errLockedStore is the failure of a secrets store that cannot be opened now.
var errLockedStore = errors.New("store locked")

// TestRegister covers readying the podcasts at startup: the source registers, a row that still
// holds a private feed's address moves to the secrets store startup opened, the log counts it
// without the address, without private podcasts no store is opened or asked for, and a store
// that cannot be opened turns the private podcasts off with a warning.
func TestRegister(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	token := "tok-55c0e1d7a2"

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	var logged bytes.Buffer

	log := zerolog.New(&logged)
	registry := sources.NewRegistry()
	opts := &RegisterOptions{
		Creds: nil,
		OpenNow: func(context.Context) (secrets.Store, error) {
			require.Fail(t, "no private podcast, so no store is opened")

			return nil, errLockedStore
		},
		OpenLater: func(context.Context) (secrets.Store, error) { return nil, errLockedStore },
		HTTP:      httpx.NewClient(),
	}

	_, creds := Register(ctx, db, registry, opts, &log)
	assert.Nil(t, creds)
	assert.Empty(t, logged.String())

	item := playback.Item{Source: sources.PodcastKey, Ref: "1"}
	assert.True(t, open.New(registry, nil, nil).CanOpenAt(&item), "the podcast source is registered")

	require.NoError(t, db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO podcasts (feed_url, title, added) VALUES (?, 'Legacy', 1)`,
			"https://feeds.example/show?auth="+token)

		return execErr
	}))

	memory := secretstest.NewMemory()
	opts.Creds = memory

	_, creds = Register(ctx, db, registry, opts, &log)
	assert.Equal(t, memory, creds)
	assert.Len(t, memory.Items(), 1)
	assert.Contains(t, logged.String(), "moved the private podcast feeds to the secrets store")
	assert.NotContains(t, logged.String(), token)

	all, err := podcasts.List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.True(t, all[0].Private)

	opts.Creds = nil
	opts.OpenNow = func(context.Context) (secrets.Store, error) { return nil, errLockedStore }

	_, creds = Register(ctx, db, registry, opts, &log)
	assert.Nil(t, creds)
	assert.Contains(t, logged.String(), "private podcasts are off")
}
