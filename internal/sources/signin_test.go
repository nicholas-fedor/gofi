// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSignInError covers a failure a new sign-in fixes: it keeps its own message, matches
// ErrSignIn through any wrapping, and matches no other error.
func TestSignInError(t *testing.T) {
	t.Parallel()

	refused := SignInError("the server refused the password")
	wrapped := fmt.Errorf("ping: %w", refused)

	require.EqualError(t, wrapped, "ping: the server refused the password")
	require.ErrorIs(t, wrapped, ErrSignIn)
	require.ErrorIs(t, wrapped, refused)
	require.NotErrorIs(t, wrapped, ErrUnknownSource)
	require.NotErrorIs(t, wrapped, errors.New("the server refused the password"))
}
