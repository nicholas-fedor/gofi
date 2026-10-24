// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUnknownTrack covers a report the server refused for a track it does not have, which is
// marked unknown, beside another failure and no failure, which pass as they are.
func TestUnknownTrack(t *testing.T) {
	t.Parallel()

	notFound := errors.New("not found")
	other := errors.New("server error")

	err := UnknownTrack(fmt.Errorf("scrobble: %w", notFound), notFound)
	require.ErrorIs(t, err, ErrUnknownTrack)
	require.ErrorIs(t, err, notFound)

	assert.Same(t, other, UnknownTrack(other, notFound))
	assert.NoError(t, UnknownTrack(nil, notFound))
}
