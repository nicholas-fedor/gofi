// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
)

// TestKeepError covers each refusal of a keeper read as the client's mistake with its own
// message, and any other failure wrapped with what the call was doing.
func TestKeepError(t *testing.T) {
	t.Parallel()

	refusals := []error{
		accounts.ErrNoAccount, stations.ErrExists, stations.ErrNoStation, stations.ErrBadName,
		stations.ErrBadURL, stations.ErrBadGenre, stations.ErrBadCountry, scan.ErrNoFolders,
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

// TestKeepers covers the keepers of an instance standing in for one keeper: each call reaches the
// keeper of its kind.
func TestKeepers(t *testing.T) {
	t.Parallel()

	picker, keeper, scanner := mocks.NewMockSourcePicker(t), mocks.NewMockStationKeeper(t), mocks.NewMockLibraryScanner(t)
	keepers := Keepers{SourcePicker: picker, StationKeeper: keeper, LibraryScanner: scanner}

	picker.EXPECT().SetInSearch(t.Context(), "Navidrome", true).Return("Navidrome", nil).Once()
	keeper.EXPECT().RemoveStation(t.Context(), "FIP").Return(nil).Once()
	scanner.EXPECT().ScanLibrary(t.Context(), mock.Anything).Return(scan.Result{Added: 1}, nil).Once()

	shown, err := keepers.SetInSearch(t.Context(), "Navidrome", true)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", shown)
	require.NoError(t, keepers.RemoveStation(t.Context(), "FIP"))

	res, err := keepers.ScanLibrary(t.Context(), func(int, int) {})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added)
}
