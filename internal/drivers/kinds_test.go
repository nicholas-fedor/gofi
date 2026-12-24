// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package drivers

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// TestKinds covers the table of kinds. It has every kind gofi includes, each under its own name,
// with the defaults the zero Config leaves to them and the values a Config sets.
func TestKinds(t *testing.T) {
	t.Parallel()

	runner := new(ytdlp.Runner)

	tests := []struct {
		name       string
		cfg        Config
		jellyfin   jellyfin.Kind
		plex       plex.Kind
		soundcloud soundcloud.Kind
		ends       youtube.Endpoints
		ytdlp      *ytdlp.Runner
	}{
		{
			name:       "zero config takes the defaults",
			cfg:        Config{},
			jellyfin:   jellyfin.Kind{Poll: accounts.SignInPoll, FFmpeg: false},
			plex:       plex.Kind{TV: tv.DefaultTV, Poll: accounts.SignInPoll},
			soundcloud: soundcloud.Kind{Listen: auth.ListenAddress, Base: ""},
			ends:       youtube.Endpoints{YouTube: "", Google: "", LoopbackMedia: false},
			ytdlp:      nil,
		},
		{
			name: "config sets every value",
			cfg: Config{
				Ytdlp: runner, PlexTV: "http://plex.test", SoundCloud: "http://sc.test", Listen: "127.0.0.1:0",
				Google: "http://google.test", YouTube: "http://yt.test", Poll: time.Millisecond, LoopbackMedia: true, FFmpeg: true,
			},
			jellyfin:   jellyfin.Kind{Poll: time.Millisecond, FFmpeg: true},
			plex:       plex.Kind{TV: "http://plex.test", Poll: time.Millisecond},
			soundcloud: soundcloud.Kind{Listen: "127.0.0.1:0", Base: "http://sc.test"},
			ends:       youtube.Endpoints{YouTube: "http://yt.test", Google: "http://google.test", LoopbackMedia: true},
			ytdlp:      runner,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kinds := Kinds(&tt.cfg)

			require.Len(t, kinds, 5)
			assert.Equal(t, subsonic.Kind{}, kinds[accounts.KindSubsonic])
			assert.Equal(t, tt.jellyfin, kinds[accounts.KindJellyfin])
			assert.Equal(t, tt.plex, kinds[accounts.KindPlex])
			assert.Equal(t, tt.soundcloud, kinds[accounts.KindSoundCloud])

			yt, ok := kinds[accounts.KindYouTube].(youtube.Kind)
			require.True(t, ok)
			assert.Equal(t, tt.ends, yt.Ends)
			require.NotNil(t, yt.Ytdlp, "without a runner, the sources run the yt-dlp on the PATH")

			if tt.ytdlp != nil {
				assert.Same(t, tt.ytdlp, yt.Ytdlp)
			}
		})
	}
}
