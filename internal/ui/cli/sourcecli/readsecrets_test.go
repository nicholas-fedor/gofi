// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/mocks"
)

// TestReadOnlySecrets covers the credentials source test reads: a check and a read reach the
// store, a renewed credential is dropped without reaching it, and a delete is refused without
// reaching it. The mock expects only the check and the read, so a write that got through fails
// the test.
func TestReadOnlySecrets(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := mocks.NewMockStore(t)
	store.EXPECT().Check(mock.Anything).Return(secrets.ErrUnavailable).Once()
	store.EXPECT().Get(mock.Anything, "source.1.token").Return(secrets.New("stored"), nil).Once()

	lent := readOnlySecrets{store: store}

	require.ErrorIs(t, lent.Check(ctx), secrets.ErrUnavailable)

	value, err := lent.Get(ctx, "source.1.token")
	require.NoError(t, err)
	assert.Equal(t, "stored", value.Reveal())

	require.NoError(t, lent.Set(ctx, "source.1.token", secrets.New("renewed")), "a renewal still works")
	require.ErrorIs(t, lent.Delete(ctx, "source.1.token"), errChangesNoCredential)
}
