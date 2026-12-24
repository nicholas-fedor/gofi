// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
)

// playerOf answers a request for a video by the app that sends it.
//
// Parameters:
//   - opus: the answer to the app that gets Opus, or nil to refuse it.
//   - aac: the answer to the app that gets AAC, or nil to refuse it.
//
// Returns:
//   - func(asked *youtubetest.Request) any: the answers.
func playerOf(opus, aac any) func(asked *youtubetest.Request) any {
	return func(asked *youtubetest.Request) any {
		switch asked.Context.Client.Name {
		case youtubetest.OpusApp:
			return opus
		case youtubetest.AACApp:
			return aac
		default:
			return nil
		}
	}
}

// TestAudio covers the files of a video. Opus comes first and is the original track, in stereo and
// without YouTube's loudness compression. AAC comes second, from the one format with an address.
func TestAudio(t *testing.T) {
	t.Parallel()

	client, api := newTestClient(t, playerOf(fixture(t, "opus.json"), fixture(t, "aac.json")))

	found, err := client.Audio(t.Context(), testVideo)
	require.NoError(t, err)

	assert.Equal(t, []Audio{
		{
			URL: "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=1&itag=251&sig=fake", ID: "251",
			Extension: "webm", Agent: headset.agent, Size: 3500000, Duration: 213040 * time.Millisecond,
		},
		{
			URL: "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=1&itag=140&sig=fake", ID: "140",
			Extension: "m4a", Agent: producer.agent, Size: 3440000, Duration: 213040 * time.Millisecond,
		},
	}, found)

	assert.Len(t, api.Requests(), 2)
}

// TestAudioOneApp covers a video that one of the two apps plays, such as a video made for children.
func TestAudioOneApp(t *testing.T) {
	t.Parallel()

	unplayable := youtubetest.RefusedPage("UNPLAYABLE", "Not here")

	client, _ := newTestClient(t, playerOf(unplayable, fixture(t, "aac.json")))

	found, err := client.Audio(t.Context(), testVideo)
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "140", found[0].ID)

	client, _ = newTestClient(t, playerOf(fixture(t, "opus.json"), nil))

	found, err = client.Audio(t.Context(), testVideo)
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "251", found[0].ID)
}

// TestAudioFailures covers a video whose audio gofi does not get from YouTube itself. The caller then
// turns to yt-dlp.
func TestAudioFailures(t *testing.T) {
	t.Parallel()

	video := youtubetest.Video{ID: testVideo, Title: "Night Drive", Seconds: 213}
	format := youtubetest.AudioFormat(251, youtubetest.OpusType, "https://media.test/", 4096)

	live := youtubetest.PlayerPage(&video, format)
	details, ok := live["videoDetails"].(map[string]any)
	require.True(t, ok)

	details["isLive"] = true

	swapped := youtubetest.PlayerPage(&youtubetest.Video{ID: "fakeVideo02", Title: "Night Drive"}, format)
	signIn := youtubetest.RefusedPage("LOGIN_REQUIRED", "Sign in to confirm your age")

	noSize, noURL := maps.Clone(format), maps.Clone(format)

	delete(noSize, "contentLength")
	delete(noURL, "url")

	for name, tt := range map[string]struct {
		answer any
		want   error
		says   string
	}{
		"needs an account": {answer: signIn, want: refusal.ErrSignIn, says: "Sign in to confirm your age"},
		"another video":    {answer: swapped, want: errUnreadable, says: "another video"},
		"live":             {answer: live, want: errUnreadable, says: "no audio file"},
		"no formats":       {answer: youtubetest.PlayerPage(&video), want: errUnreadable, says: "no audio file"},
		"no size":          {answer: youtubetest.PlayerPage(&video, noSize), want: errUnreadable, says: "no audio file"},
		"no address":       {answer: youtubetest.PlayerPage(&video, noURL), want: errUnreadable, says: "no audio file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, _ := newTestClient(t, playerOf(tt.answer, nil))

			_, err := client.Audio(t.Context(), testVideo)

			require.ErrorIs(t, err, tt.want)
			assert.ErrorContains(t, err, tt.says)
		})
	}
}

// TestAudioUnavailable covers a video one of YouTube's apps reports unavailable. It is unavailable when the
// other app refuses it too, and not when that app fails for a reason that may pass.
func TestAudioUnavailable(t *testing.T) {
	t.Parallel()

	const gone = "This video is unavailable"

	// tests are the other app's answer with whether the video is unavailable.
	for name, tt := range map[string]struct {
		other any
		want  bool
	}{
		"unavailable in other words": {other: youtubetest.RefusedPage("ERROR", "Video unavailable"), want: true},
		"refused without a name":     {other: youtubetest.RefusedPage("UNPLAYABLE", "Not here"), want: true},
		"not answered":               {other: nil, want: false},
		"rate-limited":               {other: youtubetest.RefusedPage("ERROR", "Please try again later"), want: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			refused := youtubetest.RefusedPage("ERROR", gone)

			for _, answer := range []func(*youtubetest.Request) any{playerOf(refused, tt.other), playerOf(tt.other, refused)} {
				client, _ := newTestClient(t, answer)

				_, err := client.Audio(t.Context(), testVideo)
				require.ErrorContains(t, err, gone)
				assert.Equal(t, tt.want, errors.Is(err, refusal.ErrUnavailable), "%v", err)
			}
		})
	}
}

// TestAudioRefusedOnce covers a video both of YouTube's apps refuse for the same reason, which the failure
// tells once in YouTube's words. It matches a refusal only for a reason that is known.
func TestAudioRefusedOnce(t *testing.T) {
	t.Parallel()

	for reason, names := range map[string]error{"This video is unavailable": refusal.ErrUnavailable, "Not here": nil} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()

			refused := youtubetest.RefusedPage("ERROR", reason)
			client, _ := newTestClient(t, playerOf(refused, refused))

			_, err := client.Audio(t.Context(), testVideo)
			require.EqualError(t, err, "YouTube does not play the video: "+reason)

			found, ok := errors.AsType[*unplayable](err)
			require.True(t, ok)
			assert.Equal(t, names, found.Unwrap())
		})
	}
}
