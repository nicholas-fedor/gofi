// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// TestBind covers the add, delete and play flags: off by default, and set when given in their
// long and short forms.
func TestBind(t *testing.T) {
	t.Parallel()

	// tests lists each command line and the flags it sets.
	tests := []struct {
		// name names the case.
		name string
		// args is the command line.
		args []string
		// want are the flags it sets: current, queue, yes and shuffle.
		want [4]bool
	}{
		{name: "none", args: nil, want: [4]bool{}},
		{name: "long", args: []string{"--current", "--queue", "--yes", "--shuffle"}, want: [4]bool{true, true, true, true}},
		{name: "short", args: []string{"-c", "-y"}, want: [4]bool{true, false, true, false}},
		{name: "short others", args: []string{"-q", "-s"}, want: [4]bool{false, true, false, true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				add    AddFlags
				remove DeleteFlags
				play   PlayFlags
			)

			set := pflag.NewFlagSet("playlist", pflag.ContinueOnError)
			add.Bind(set)
			remove.Bind(set)
			play.Bind(set)

			require.NoError(t, set.Parse(tt.args))
			assert.Equal(t, tt.want, [4]bool{add.Current, add.Queue, remove.Yes, play.Shuffle})
		})
	}
}

// TestBindList covers the sort of playlist list: the default order unless given, and the order
// named when given.
func TestBindList(t *testing.T) {
	t.Parallel()

	// tests lists each command line with the order it names.
	tests := []struct {
		// name names the case.
		name string
		// args is the command line.
		args []string
		// want is the order's name.
		want string
	}{
		{name: "default", args: nil, want: "added"},
		{name: "given", args: []string{"--sort", "tracks"}, want: "tracks"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var list ListFlags

			set := pflag.NewFlagSet("playlist list", pflag.ContinueOnError)
			list.Bind(set)

			require.NoError(t, set.Parse(tt.args))
			assert.Equal(t, tt.want, list.Sort)
		})
	}
}

// TestBindListHelp covers the help of --sort, which gives the orders gofi lists its own playlists
// in, as the playlists library names them.
func TestBindListHelp(t *testing.T) {
	t.Parallel()

	var list ListFlags

	set := pflag.NewFlagSet("playlist list", pflag.ContinueOnError)
	list.Bind(set)

	assert.Equal(t, "Order of the playlists: "+playlists.SortNames(), set.Lookup("sort").Usage)
}
