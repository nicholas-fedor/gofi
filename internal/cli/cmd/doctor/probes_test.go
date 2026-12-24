// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestListAccounts covers the doctor listing the sources of a data directory that gofi does not run on.
// One without a database has none.
func TestListAccounts(t *testing.T) {
	t.Parallel()

	all, err := listAccounts(t.TempDir())(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all)

	data := storetest.DataDir(t)

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	accountstest.Add(t, sess.Store, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "YouTube", URL: links.Home, InSearch: true,
	}, nil)

	all, err = listAccounts(data)(t.Context())
	require.NoError(t, err, "the listing needs no lock")
	require.Len(t, all, 1)
	assert.Equal(t, "YouTube", all[0].Name)
	require.NoError(t, sess.Close())
}

// TestReadSettings covers the doctor reading the settings of a data directory that gofi does not
// run on and that has no database yet, which are the defaults.
func TestReadSettings(t *testing.T) {
	t.Parallel()

	var rate, backend string

	err := readSettings(t.TempDir())(t.Context(), func(ctx context.Context, cfg settings.Reader) error {
		value, err := cfg.Get(ctx, "audio.sample_rate")
		require.NoError(t, err)

		rate = value.Text

		value, err = cfg.Get(ctx, "secrets.backend")
		require.NoError(t, err)

		backend = value.Text

		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "auto", rate)
	assert.Equal(t, "keyring", backend)
}
