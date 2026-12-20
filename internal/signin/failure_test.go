// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errAgain is a category of the test, as a source's sign-in-again sentinel is.
var errAgain = errors.New("sign in again")

// TestFailure covers a failure that shows its message unchanged and matches each of its
// categories, wrapped or not. It matches no other error, and reads as what its categories say went
// wrong.
func TestFailure(t *testing.T) {
	t.Parallel()

	refused := Failure("the server refused the user name or password", errAgain, ErrRefused)
	wrapped := fmt.Errorf("log in: %w", refused)

	assert.Equal(t, "the server refused the user name or password", refused.Error())
	require.ErrorIs(t, wrapped, refused)
	require.ErrorIs(t, wrapped, errAgain)
	require.ErrorIs(t, wrapped, ErrRefused)
	require.NotErrorIs(t, wrapped, ErrCodeExpired)
	require.NotErrorIs(t, Failure("plain"), ErrRefused)
	assert.Equal(t, cause.SignIn, cause.Of(wrapped))
}
