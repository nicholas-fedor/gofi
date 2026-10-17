// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
)

// TestFavoriteCallsFail covers every favorite and history call on a closed client, which fails
// before it reports a result.
func TestFavoriteCallsFail(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newFavoriteRig(t)
	require.NoError(t, rig.client.Close())

	_, _, err := rig.client.AddFavorite(ctx, favorites.Target{Station: "", Kind: favorites.KindTrack})
	require.Error(t, err)

	_, _, err = rig.client.RemoveFavorite(ctx, favorites.Target{Station: "", Kind: favorites.KindTrack})
	require.Error(t, err)

	_, err = rig.client.ClearHistory(ctx)
	require.Error(t, err)
}
