// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	hlsplaylist "github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// TestAPIAnswer covers reading the API's error answers. It covers the statuses gofi tells apart,
// and any other with SoundCloud's message cut short.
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

// TestStreamFailure covers a DRM refusal and any other, the first of which also says errDRM.
func TestStreamFailure(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, streamFailure(fmt.Errorf("%w: %w", hlsplaylist.ErrEncrypted, hlsplaylist.ErrDRM)), errDRM)
	assert.NotErrorIs(t, streamFailure(hlsplaylist.ErrEncrypted), errDRM)
}
