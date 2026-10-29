// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
)

// TestPasted covers the address a user pastes. One from the sign-in gives its code, with or
// without its scheme and with a trailing slash. Every other is refused, without the error
// quoting it:
//   - another host, port or path.
//   - another state or none.
//   - no code.
//   - a refusal.
//   - another error.
//   - text that is no address.
func TestPasted(t *testing.T) {
	t.Parallel()

	redirect, err := url.Parse(testRedirect)
	require.NoError(t, err)

	const state = "STATE1"

	tests := []struct {
		// name names the case.
		name string
		// raw is the pasted text.
		raw string
		// code is the code expected, when err is nil.
		code string
		// err is the error expected.
		err error
	}{
		{name: "address", raw: testRedirect + "?code=sc-code-1&state=STATE1", code: "sc-code-1", err: nil},
		{name: "no scheme", raw: " 127.0.0.1:8765/callback?state=STATE1&code=sc-code-2\n", code: "sc-code-2", err: nil},
		{name: "slash", raw: "http://127.0.0.1:8765/callback/?code=c&state=STATE1", code: "c", err: nil},
		{name: "other port", raw: "http://127.0.0.1:9999/callback?code=c&state=STATE1", code: "", err: soundcloudkind.ErrNotRedirect},
		{
			name: "other host", raw: "http://evil.example:8765/callback?code=c&state=STATE1", code: "",
			err: soundcloudkind.ErrNotRedirect,
		},
		{name: "other path", raw: "http://127.0.0.1:8765/other?code=c&state=STATE1", code: "", err: soundcloudkind.ErrNotRedirect},
		{name: "https", raw: "https://127.0.0.1:8765/callback?code=c&state=STATE1", code: "", err: soundcloudkind.ErrNotRedirect},
		{name: "bad state", raw: testRedirect + "?code=c&state=OTHER", code: "", err: soundcloudkind.ErrState},
		{name: "no state", raw: testRedirect + "?code=c", code: "", err: soundcloudkind.ErrState},
		{name: "no code", raw: testRedirect + "?state=STATE1", code: "", err: soundcloudkind.ErrNoCode},
		{name: "denied", raw: testRedirect + "?error=access_denied&state=STATE1", code: "", err: soundcloudkind.ErrDenied},
		{name: "not an address", raw: "http://[::1", code: "", err: soundcloudkind.ErrNotRedirect},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			code, pasteErr := Pasted(tt.raw, redirect, state)
			if tt.err != nil {
				require.ErrorIs(t, pasteErr, tt.err)
				assert.NotContains(t, pasteErr.Error(), "code=")

				return
			}

			require.NoError(t, pasteErr)
			assert.Equal(t, tt.code, code.Reveal())
		})
	}

	_, err = Pasted(testRedirect+"?error=server_error&state=STATE1", redirect, state)

	var signInErr *SignInError

	require.ErrorAs(t, err, &signInErr)
	assert.Equal(t, "server_error", signInErr.Code)
	assert.Equal(t, "SoundCloud's sign-in answered: server_error", err.Error())

	_, err = Values(url.Values{"state": {""}, "code": {"c"}}, "")
	require.ErrorIs(t, err, soundcloudkind.ErrState, "an empty state never matches")
}
