// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers each kind's add flags defaulting to empty and taking values, and a kind's flag
// set holding only its own flags.
func TestBind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// bind binds the kind's flags.
		bind func(af *AddFlags, flags *pflag.FlagSet)
		// args are the flags given.
		args []string
		// want is what they set.
		want AddFlags
		// absent is a flag the kind does not take.
		absent string
	}{
		{
			name: "subsonic", bind: (*AddFlags).BindSubsonic, args: []string{"-u", "nick", "--api-key"},
			want: AddFlags{User: "nick", APIKey: true}, absent: "quick-connect",
		},
		{
			name: "jellyfin", bind: (*AddFlags).BindJellyfin, args: []string{"-u", "nick", "--quick-connect"},
			want: AddFlags{User: "nick", QuickConnect: true}, absent: "api-key",
		},
		{
			name: "plex", bind: (*AddFlags).BindPlex, args: []string{"--server", "Den"},
			want: AddFlags{Server: "Den"}, absent: "user",
		},
		{
			name: "youtube", bind: (*AddFlags).BindYouTube, args: []string{"--" + CookiesFlag, "firefox", "--google"},
			want: AddFlags{Cookies: "firefox", Google: true}, absent: "user",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var flags AddFlags

			set := pflag.NewFlagSet(tt.name, pflag.ContinueOnError)
			tt.bind(&flags, set)
			assert.Equal(t, AddFlags{}, flags)
			assert.Nil(t, set.Lookup(tt.absent))

			require.NoError(t, set.Parse(tt.args))
			assert.Equal(t, tt.want, flags)
		})
	}
}
