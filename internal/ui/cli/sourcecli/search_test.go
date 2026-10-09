// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestSearch covers putting a server or the music folders in search and leaving them out, with
// local and the value in any case, and refusing an unknown name or a value other than on or off
// without changing anything. The secrets store is down, so the command never needs it.
func TestSearch(t *testing.T) {
	t.Parallel()

	// tests lists each command, where the server and the music folders start, and what the
	// command reports and leaves behind.
	tests := []struct {
		// wantErr is the error the command wraps, or nil.
		wantErr error
		// name names the case.
		name string
		// source is the NAME argument.
		source string
		// value is the on or off argument.
		value string
		// want is what the command writes.
		want string
		// start is whether the server and the music folders start in search.
		start bool
		// wantServer is whether the server ends up in search.
		wantServer bool
		// wantLocal is whether the music folders end up in search.
		wantLocal bool
	}{
		{
			name: "server off", source: "attic", value: "off", start: true,
			want: "attic: not in search\n", wantServer: false, wantLocal: true,
		},
		{
			name: "server on in any case", source: "attic", value: "ON", start: false,
			want: "attic: in search\n", wantServer: true, wantLocal: false,
		},
		{
			name: "server off again", source: "attic", value: "off", start: false,
			want: "attic: not in search\n", wantServer: false, wantLocal: false,
		},
		{
			name: "local off", source: "local", value: "off", start: true,
			want: "local: not in search\n", wantServer: true, wantLocal: false,
		},
		{
			name: "local on in any case", source: "LOCAL", value: "On", start: false,
			want: "local: in search\n", wantServer: false, wantLocal: true,
		},
		{
			name: "unknown name", source: "nope", value: "off", start: true,
			wantErr: accounts.ErrNoAccount, wantServer: true, wantLocal: true,
		},
		{
			name: "bad value", source: "attic", value: "maybe", start: true,
			wantErr: ErrNotOnOff, wantServer: true, wantLocal: true,
		},
		{
			name: "bad value for local", source: "local", value: "false", start: true,
			wantErr: ErrNotOnOff, wantServer: true, wantLocal: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			sess, store, _ := fixture(t)

			server := &accounts.Account{Kind: KindSubsonic, Name: "attic", URL: "https://music.example", InSearch: tt.start}
			_, err := accounts.Add(ctx, sess.Store, store, server, map[string]secrets.Secret{"apikey": secrets.New("k")})
			require.NoError(t, err)

			_, err = sess.Settings.Set(ctx, searchLocalKey, []string{strconv.FormatBool(tt.start)})
			require.NoError(t, err)

			store.SetDown(true)

			var out bytes.Buffer

			err = Search(ctx, &out, sess, tt.source, tt.value)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.want, out.String())

			found, err := accounts.Find(ctx, sess.Store, "attic")
			require.NoError(t, err)
			assert.Equal(t, tt.wantServer, found.InSearch, "the server")

			local, err := sess.Settings.Bool(ctx, searchLocalKey)
			require.NoError(t, err)
			assert.Equal(t, tt.wantLocal, local, "the music folders")
		})
	}
}

// TestParseOnOff covers the values on and off in any case, and refusing anything else, even
// words that mean the same.
func TestParseOnOff(t *testing.T) {
	t.Parallel()

	// tests lists each value and what it reads as.
	tests := []struct {
		// value is the argument.
		value string
		// want is the value read.
		want bool
		// ok is whether the value is accepted.
		ok bool
	}{
		{value: "on", want: true, ok: true},
		{value: "Off", want: false, ok: true},
		{value: "true", want: false, ok: false},
		{value: "1", want: false, ok: false},
		{value: "", want: false, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Parallel()

			got, err := parseOnOff(tt.value)
			if !tt.ok {
				require.ErrorIs(t, err, ErrNotOnOff)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
