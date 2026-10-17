// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestClientSetInSearch covers source.search crossing the socket: the name and the value reach
// the keeper as the client sent them, the result names the source as the instance calls it, a
// name no source has is the client's mistake with the keeper's own message, and any other
// failure is the instance's.
func TestClientSetInSearch(t *testing.T) {
	t.Parallel()

	client, keeper := newKeeperClient(t)
	ctx := t.Context()

	keeper.EXPECT().SetInSearch(mock.Anything, "Local", false).Return("local", nil).Once()
	keeper.EXPECT().SetInSearch(mock.Anything, "plex", true).
		Return("", fmt.Errorf("%w: plex", accounts.ErrNoAccount)).Once()
	keeper.EXPECT().SetInSearch(mock.Anything, "den", true).Return("", errRefused).Once()

	shown, err := client.SetInSearch(ctx, "Local", false)
	require.NoError(t, err)
	assert.Equal(t, "local", shown)

	_, err = client.SetInSearch(ctx, "plex", true)
	assert.Equal(t, &Error{Message: "no source with that name: plex", Code: CodeInvalidParams}, err)

	_, err = client.SetInSearch(ctx, "den", true)
	assert.Equal(t, &Error{Message: "set source in search: refused", Code: CodeFailed}, err)
}
