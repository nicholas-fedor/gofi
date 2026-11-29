// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	hlsplaylist "github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// TestAPIAnswer covers reading the API's error answers: the statuses gofi tells apart, and any
// other with SoundCloud's message cut short.
func TestAPIAnswer(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, apiAnswer(http.StatusUnauthorized, nil), errUnauthorized)
	require.ErrorIs(t, apiAnswer(http.StatusForbidden, nil), errForbidden)
	require.ErrorIs(t, apiAnswer(http.StatusNotFound, nil), errNotFound)
	require.ErrorIs(t, apiAnswer(http.StatusTooManyRequests, nil), auth.ErrRateLimited)

	err := apiAnswer(http.StatusBadGateway, []byte(`{"code":502,"message":"`+strings.Repeat("x", 300)+`"}`))

	var apiErr *apiError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Status)
	assert.Len(t, []rune(apiErr.Message), messageLimit+1)
	assert.Equal(t, "SoundCloud's API answered HTTP 500", (&apiError{Message: "", Status: 500}).Error())
}

// TestSignedOut covers marking the failures that signing in again fixes, and leaving the rest.
func TestSignedOut(t *testing.T) {
	t.Parallel()

	require.NoError(t, signedOut(nil))
	require.ErrorIs(t, signedOut(auth.ErrSignedOut), source.ErrSignIn)
	require.ErrorIs(t, signedOut(fmt.Errorf("read: %w", secrets.ErrNotFound)), source.ErrSignIn)

	marked := signedOut(auth.ErrSignedOut)
	assert.Equal(t, marked, signedOut(marked), "a marked failure stays as it is")

	other := errors.New("offline")
	assert.Equal(t, other, signedOut(other))
}

// TestStreamFailure covers a DRM refusal, which also says errDRM, and any other.
func TestStreamFailure(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, streamFailure(fmt.Errorf("%w: %w", hlsplaylist.ErrEncrypted, hlsplaylist.ErrDRM)), errDRM)
	assert.NotErrorIs(t, streamFailure(hlsplaylist.ErrEncrypted), errDRM)
}
