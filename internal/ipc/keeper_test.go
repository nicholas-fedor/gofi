// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// TestKeepError covers each refusal of a keeper read as the client's mistake with its own
// message, and any other failure wrapped with what the call was doing.
func TestKeepError(t *testing.T) {
	t.Parallel()

	refusals := []error{
		accounts.ErrNoAccount, stations.ErrExists, stations.ErrNoStation, stations.ErrBadName,
		stations.ErrBadURL, stations.ErrBadGenre, stations.ErrBadCountry, local.ErrNoFolders,
	}

	for _, refusal := range refusals {
		err := keepError("change", fmt.Errorf("%w: x", refusal))
		assert.Equal(t, &Error{Message: refusal.Error() + ": x", Code: CodeInvalidParams}, err, refusal.Error())
	}

	err := keepError("change", errRefused)
	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, "change: refused", err.Error())

	_, isRPC := errors.AsType[*Error](err)
	assert.False(t, isRPC, "the instance's failure keeps its own error")
}
