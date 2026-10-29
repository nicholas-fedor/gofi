// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestLastfm covers the fake starting a sign-in with its link or its failure. It also covers
// linking the boards' account or failing, and holding a wait until its context ends.
func TestLastfm(t *testing.T) {
	t.Parallel()

	linker := NewLastfm()

	link, err := linker.StartLastfm(t.Context(), secrets.New("k"), secrets.New("s"))
	require.NoError(t, err)
	assert.Nil(t, link)

	user, err := linker.WaitLastfm(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, BoardUser, user)

	linker.StartErr, linker.WaitErr = errTest, errTest

	_, err = linker.StartLastfm(t.Context(), secrets.New("k"), secrets.New("s"))
	require.ErrorIs(t, err, errTest)

	_, err = linker.WaitLastfm(t.Context(), nil)
	require.ErrorIs(t, err, errTest)

	linker.Hold = true

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = linker.WaitLastfm(ctx, nil)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, BoardUser, LastfmAccount().User)
}
