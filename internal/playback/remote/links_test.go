// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestClientPlayLinks covers links being read on the server, which plays what they name from the
// track the first one starts at. It also covers the refusals: no links, links that name nothing,
// a start past the end, and a resolver that fails.
func TestClientPlayLinks(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl
	ctx := t.Context()
	links := []string{"https://www.youtube.com/watch?v=Hw7-lights0&list=RDHw7-lights0"}
	read := []catalog.Track{{Source: "youtube:2", Ref: "nTR4o5Qy9dk"}, {Source: "youtube:2", Ref: "Hw7-lights0"}}
	resolved := []playback.Item{playback.ItemOf(read[0]), playback.ItemOf(read[1])}

	r.links.EXPECT().Links(mock.Anything, links).Return(read, 1, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, resolved, 1).Return(nil).Once()
	expectOpened(ctrl, 2, 2)

	require.NoError(t, client.PlayLinks(ctx, links))

	r.links.EXPECT().Links(mock.Anything, []string{"https://youtu.be/x"}).Return(read[:1], 7, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, resolved[:1], 0).Return(nil).Once()

	require.NoError(t, client.PlayLinks(ctx, []string{"https://youtu.be/x"}), "a start past the end plays the first")

	rpcErr, ok := errors.AsType[*ipc.Error](client.PlayLinks(ctx, nil))
	require.True(t, ok)
	assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code)

	r.links.EXPECT().Links(mock.Anything, []string{"https://youtu.be/empty"}).Return(nil, 0, nil).Once()

	rpcErr, ok = errors.AsType[*ipc.Error](client.PlayLinks(ctx, []string{"https://youtu.be/empty"}))
	require.True(t, ok)
	assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code)

	r.links.EXPECT().Links(mock.Anything, links).Return(nil, 0, errRefused).Once()

	rpcErr, ok = errors.AsType[*ipc.Error](client.PlayLinks(ctx, links))
	require.True(t, ok)
	assert.Equal(t, ipc.CodeFailed, rpcErr.Code)
	assert.Equal(t, "read links: refused", rpcErr.Message)
}
