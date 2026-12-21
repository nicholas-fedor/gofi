// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"fmt"
	"strconv"
	"testing"

	managermocks "github.com/nicholas-fedor/gofi/internal/accounts/manager/mocks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestSearch covers putting a server or the music folders in search and leaving them out in the
// session's database.
//
// The name local and the value may come in any case. An unknown name or a value other than on or
// off is refused without changing anything. The secrets store is down, which shows that the change
// does not need it.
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
		// want is what the change calls the source.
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
			want: "attic", wantServer: false, wantLocal: true,
		},
		{
			name: "server on in any case", source: "attic", value: "ON", start: false,
			want: "attic", wantServer: true, wantLocal: false,
		},
		{
			name: "server off again", source: "attic", value: "off", start: false,
			want: "attic", wantServer: false, wantLocal: false,
		},
		{
			name: "local off", source: "local", value: "off", start: true,
			want: "local", wantServer: true, wantLocal: false,
		},
		{
			name: "local on in any case", source: "LOCAL", value: "On", start: false,
			want: "local", wantServer: false, wantLocal: true,
		},
		{
			name: "unknown name", source: "nope", value: "off", start: true,
			wantErr: accounts.ErrNoAccount, wantServer: true, wantLocal: true,
		},
		{
			name: "bad value", source: "attic", value: "maybe", start: true,
			wantErr: errNotOnOff, wantServer: true, wantLocal: true,
		},
		{
			name: "bad value for local", source: "local", value: "false", start: true,
			wantErr: errNotOnOff, wantServer: true, wantLocal: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			sess, store, _ := fixture(t)

			server := &accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: "https://music.example", InSearch: tt.start}
			accountstest.Add(t, sess.Store, store, server, map[string]secrets.Secret{"apikey": secrets.New("k")})

			_, err := sess.Settings.Set(ctx, settings.SearchLocalKey, []string{strconv.FormatBool(tt.start)})
			require.NoError(t, err)

			store.SetDown(true)

			var shown string

			on, err := parseOnOff(tt.value)
			if err == nil {
				shown, err = manager.NewStorePicker(sess.Store, sess.Settings).SetInSearch(ctx, tt.source, on)
			}

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.want, shown)

			found, err := accounts.Find(ctx, sess.Store, "attic")
			require.NoError(t, err)
			assert.Equal(t, tt.wantServer, found.InSearch, "the server")

			local, err := settings.LocalSearch(ctx, sess.Settings)
			require.NoError(t, err)
			assert.Equal(t, tt.wantLocal, local, "the music folders")
		})
	}
}

// TestSearchWithInstance covers source search while gofi runs.
//
// The running gofi puts the source in search or leaves it out. The command reports what it calls
// the source, as it does without an instance. A value other than on or off fails before the command
// connects to the running gofi, and a refusal of the running gofi reads as its own message.
func TestSearchWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	picker := managermocks.NewMockPicker(t)
	picker.EXPECT().SetInSearch(mock.Anything, "Local", false).Return("local", nil).Once()
	picker.EXPECT().SetInSearch(mock.Anything, "attic", true).Return("attic", nil).Once()
	picker.EXPECT().SetInSearch(mock.Anything, "nope", true).
		Return("", fmt.Errorf("%w: nope", accounts.ErrNoAccount)).Once()

	ipctest.ServeSearch(t, data, picker)

	var out bytes.Buffer

	require.NoError(t, setSearch(t.Context(), &out, data, "Local", "OFF"))
	require.NoError(t, setSearch(t.Context(), &out, data, "attic", "on"))
	assert.Equal(t, "local: not in search\nattic: in search\n", out.String())

	err := setSearch(t.Context(), &out, data, "nope", "on")
	require.Error(t, err)
	assert.Equal(t, "no source with that name: nope", err.Error())

	require.ErrorIs(t, setSearch(t.Context(), &out, data, "attic", "maybe"), errNotOnOff)
}

// TestSearchWithoutInstance covers source search without a running gofi, which opens the data
// directory's session itself and changes the database under the instance lock.
func TestSearchWithoutInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, setSearch(t.Context(), &out, data, "local", "off"))
	assert.Equal(t, "local: not in search\n", out.String())

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	local, err := settings.LocalSearch(t.Context(), sess.Settings)
	require.NoError(t, err)
	assert.False(t, local)
}

// TestParseOnOff covers the values on and off in any case, and refusing anything else, even words
// that mean the same.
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
				require.ErrorIs(t, err, errNotOnOff)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
