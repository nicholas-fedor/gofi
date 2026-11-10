// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// The fake server's account.
const (
	// password is the account's password.
	password = "correct horse"
	// apiKey is a key the server accepts.
	apiKey = "key-123"
)

// testKinds returns the kinds the tests sign in with, each against the address its test reaches
// it at:
//   - Jellyfin's Quick Connect checks every millisecond.
//   - SoundCloud listens on a free port.
//   - YouTube finds yt-dlp.
//
// Returns:
//   - map[string]accounts.Kind: the kinds, by kind.
func testKinds() map[string]accounts.Kind {
	return map[string]accounts.Kind{
		accounts.KindSubsonic:   subsonic.Kind{},
		accounts.KindJellyfin:   jellyfin.Kind{Poll: time.Millisecond, FFmpeg: false},
		accounts.KindPlex:       plex.Kind{TV: "", Poll: time.Millisecond},
		accounts.KindSoundCloud: soundcloud.Kind{Listen: "127.0.0.1:0", Base: ""},
		accounts.KindYouTube:    youTubeKind(true, 0),
	}
}

// withKind has opts sign in with signer for a kind, beside the test kinds.
//
// Parameters:
//   - opts: the options, whose connector changes.
//   - kind: the kind, such as [accounts.KindPlex].
//   - signer: the kind's implementation.
func withKind(opts *options, kind string, signer accounts.Kind) {
	kinds := testKinds()
	kinds[kind] = signer
	opts.Kinds = kinds
}

// readyYouTube is the YouTube kind with the readiness the test gives, so an add checks no yt-dlp
// it would run.
type readyYouTube struct {
	youtube.Kind

	// ready is what Ready returns.
	ready error
}

// Ready reports what the test gives.
//
// Returns:
//   - error: the test's readiness.
func (k readyYouTube) Ready(context.Context) error {
	return k.ready
}

// youTubeKind returns a YouTube kind that finds yt-dlp, or does not, without running it.
//
// Parameters:
//   - found: whether yt-dlp is found.
//   - poll: how often a Google sign-in checks for approval, or 0 for as often as Google asks.
//
// Returns:
//   - readyYouTube: the kind.
func youTubeKind(found bool, poll time.Duration) readyYouTube {
	ready := error(nil)
	if !found {
		ready = toolchain.ErrNoYtdlp
	}

	return readyYouTube{
		Find: func() (*ytdlp.Runner, error) {
			if !found {
				return nil, toolchain.ErrNoYtdlp
			}

			return nil, nil
		},
		Ends: youtube.Endpoints{Google: "", LoopbackMedia: false}, Poll: poll, ready: ready,
	}
}

// addSubsonic adds a Subsonic server as gofi source add subsonic NAME URL does.
//
// Parameters:
//   - ctx: bounds the add.
//   - out: where the add writes.
//   - sess: the session.
//   - name: the source's name.
//   - rawURL: the server's address.
//   - af: the flags.
//   - opts: the options.
//
// Returns:
//   - error: the add's failure.
func addSubsonic(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, af sourceflags.AddFlags,
	opts *options,
) error {
	return addSource(ctx, out, sess, additionOf(accounts.KindSubsonic), name, []string{rawURL}, &af, opts)
}

// addJellyfin adds a Jellyfin server as gofi source add jellyfin NAME URL does.
//
// Parameters:
//   - ctx: bounds the add.
//   - out: where the add writes.
//   - sess: the session.
//   - name: the source's name.
//   - rawURL: the server's address.
//   - af: the flags.
//   - opts: the options.
//
// Returns:
//   - error: the add's failure.
func addJellyfin(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, af sourceflags.AddFlags,
	opts *options,
) error {
	return addSource(ctx, out, sess, additionOf(accounts.KindJellyfin), name, []string{rawURL}, &af, opts)
}

// addPlex adds a Plex server as gofi source add plex NAME does.
//
// Parameters:
//   - ctx: bounds the add.
//   - out: where the add writes.
//   - sess: the session.
//   - name: the source's name.
//   - af: the flags.
//   - opts: the options.
//
// Returns:
//   - error: the add's failure.
func addPlex(
	ctx context.Context, out io.Writer, sess *session.Session, name string, af sourceflags.AddFlags, opts *options,
) error {
	return addSource(ctx, out, sess, additionOf(accounts.KindPlex), name, nil, &af, opts)
}

// addSoundCloud adds a SoundCloud account as gofi source add soundcloud [NAME] does.
//
// Parameters:
//   - ctx: bounds the add.
//   - out: where the add writes.
//   - sess: the session.
//   - name: the source's name, or "" for SoundCloud.
//   - opts: the options.
//
// Returns:
//   - error: the add's failure.
func addSoundCloud(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *options) error {
	return addSource(ctx, out, sess, additionOf(accounts.KindSoundCloud), name, nil, &sourceflags.AddFlags{}, opts)
}

// addYouTube turns YouTube on as gofi source add youtube [NAME] does.
//
// Parameters:
//   - ctx: bounds the add.
//   - out: where the add writes.
//   - sess: the session.
//   - name: the source's name, or "" for YouTube.
//   - af: the flags.
//   - opts: the options.
//
// Returns:
//   - error: the add's failure.
func addYouTube(
	ctx context.Context, out io.Writer, sess *session.Session, name string, af sourceflags.AddFlags, opts *options,
) error {
	return addSource(ctx, out, sess, additionOf(accounts.KindYouTube), name, nil, &af, opts)
}

// navidrome is a fake Navidrome that accepts the test password as a token, or the API key.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server.
func navidrome(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		sum := md5.Sum([]byte(password + query.Get("s")))

		w.Header().Set("Content-Type", "application/json")

		if query.Get("t") != hex.EncodeToString(sum[:]) && query.Get("apiKey") != apiKey {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))

			return
		}

		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.53.3","openSubsonic":true}}`))
	}))

	t.Cleanup(server.Close)

	return server
}

// TestAddReservedName covers every add command refusing the name of the local music folders,
// in any case. Each refuses before it asks for anything or opens the secrets store, which is down
// here. Nothing is added.
func TestAddReservedName(t *testing.T) {
	t.Parallel()

	// tests lists each add command, run with the given name.
	tests := []struct {
		// add runs the command.
		add func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error
		// name names the case.
		name string
		// source is the name the source is added under.
		source string
	}{
		{
			name: "subsonic", source: "local",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error {
				t.Helper()

				return addSubsonic(t.Context(), out, sess, name, "https://music.example",
					sourceflags.AddFlags{User: "nick", APIKey: false}, opts)
			},
		},
		{
			name: "jellyfin", source: "Local",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error {
				t.Helper()

				return addJellyfin(t.Context(), out, sess, name, "https://jellyfin.example", nickLogin(), opts)
			},
		},
		{
			name: "plex", source: "LOCAL",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error {
				t.Helper()

				return addPlex(t.Context(), out, sess, name, sourceflags.AddFlags{}, opts)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sess, store, opts := fixture(t)
			store.SetDown(true)

			var out bytes.Buffer
			require.ErrorIs(t, tt.add(t, &out, sess, tt.source, opts), accounts.ErrReservedName)
			assert.Empty(t, out.String())

			all, err := accounts.List(t.Context(), sess.Store)
			require.NoError(t, err)
			assert.Empty(t, all)
		})
	}
}

// TestAddSubsonicAPIKey covers adding a server with an API key.
func TestAddSubsonicAPIKey(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, apiKey)

	var out bytes.Buffer
	require.NoError(t, addSubsonic(t.Context(), &out, sess, "home", server.URL, sourceflags.AddFlags{User: "", APIKey: true}, opts))
	assert.Len(t, store.Items(), 1)
}

// TestAddSubsonicRefusals covers the ways an add fails before anything is stored: no user, an
// unavailable store, no answer, a bad URL and a refused login.
func TestAddSubsonicRefusals(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	ctx := t.Context()
	user := sourceflags.AddFlags{User: "nick", APIKey: false}

	var out bytes.Buffer

	sess, store, opts := fixture(t, "wrong", password)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, sourceflags.AddFlags{}, opts), ErrNoUser)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, user, opts), api.ErrBadCredentials)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", "music.example", user, opts), api.ErrBadURL)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, user, opts), errNoAnswer)

	keyless := sourceflags.AddFlags{User: "", APIKey: true}
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, keyless, opts), errNoAnswer)

	store.SetDown(true)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, user, opts), secrets.ErrUnavailable)

	_, err := accounts.Find(ctx, sess.Store, "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount, "nothing was added")
}

// TestAddTakenName covers a name the user typed that another source has, in any case: it is
// refused before anything is asked or signed in to.
func TestAddTakenName(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	ctx := t.Context()
	user := sourceflags.AddFlags{User: "nick", APIKey: false}

	var out bytes.Buffer

	sess, _, opts := fixture(t, password)
	require.NoError(t, addSubsonic(ctx, &out, sess, "home", server.URL, user, opts))

	_, _, unasked := fixture(t)
	unasked.Secrets = opts.Secrets

	out.Reset()
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "HOME", server.URL, user, unasked), accounts.ErrExists)
	assert.Empty(t, out.String())
}

// reroute is a transport that sends every request to one test server, whatever its address.
// So an add can name a public host without leaving the machine.
type reroute struct {
	// to is the test server's address.
	to *url.URL
	// next sends the rerouted request.
	next http.RoundTripper
}

// failingWriter refuses every write.
type failingWriter struct{}

// errWrite stands in for output that cannot be written.
var errWrite = errors.New("closed")

// RoundTrip sends the request to the test server.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the test server's answer.
//   - error: the transport failure.
func (r reroute) RoundTrip(req *http.Request) (*http.Response, error) {
	rerouted := req.Clone(req.Context())
	rerouted.URL.Scheme, rerouted.URL.Host, rerouted.Host = r.to.Scheme, r.to.Host, r.to.Host

	return r.next.RoundTrip(rerouted)
}

// Write refuses the write.
//
// Returns:
//   - int: always 0.
//   - error: always the failure of output that cannot be written.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// rerouted returns an HTTP client that sends every request to server.
//
// Parameters:
//   - t: the test.
//   - server: the test server's address.
//
// Returns:
//   - *http.Client: the client.
func rerouted(t *testing.T, server string) *http.Client {
	t.Helper()

	to, err := url.Parse(server)
	require.NoError(t, err)

	return &http.Client{Transport: reroute{to: to, next: http.DefaultTransport}, CheckRedirect: nil, Jar: nil, Timeout: 0}
}

// TestWarnPlain covers the warning showing for plain http to a public address or name. It does
// not show for https, a private address or a local name. A write failure is reported.
func TestWarnPlain(t *testing.T) {
	t.Parallel()

	for rawURL, want := range map[string]string{
		"http://music.example.com:4533": plainWarning,
		"http://203.0.113.7:8096":       plainWarning,
		"https://music.example.com":     "",
		"http://192.168.1.5:4533":       "",
		"http://nas.local:8096":         "",
	} {
		var out bytes.Buffer

		require.NoError(t, warnPlain(&out, rawURL))
		assert.Equal(t, want, out.String(), rawURL)
	}

	require.ErrorIs(t, warnPlain(failingWriter{}, "http://music.example.com"), errWrite)
	require.NoError(t, warnPlain(failingWriter{}, "https://music.example.com"))
}

// TestAddWarnsAboutPlainHTTP covers adding a Subsonic and a Jellyfin server at plain http on a
// public name. The warning comes before the login, on one line. The add still works, since some
// servers have no TLS.
func TestAddWarnsAboutPlainHTTP(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	sess, _, opts := fixture(t, password, password)

	var out bytes.Buffer

	opts.HTTP = rerouted(t, navidrome(t).URL)
	require.NoError(t, addSubsonic(ctx, &out, sess, "home", "http://music.example.com:4533",
		sourceflags.AddFlags{User: "nick", APIKey: false}, opts))
	assert.Equal(t, plainWarning+"Added home (Navidrome 0.53.3).\n", out.String())

	out.Reset()

	opts.HTTP = rerouted(t, fakeJellyfin(t, true).URL)
	require.NoError(t, addJellyfin(ctx, &out, sess, "den", "http://jellyfin.example.com:8096", nickLogin(), opts))
	assert.Equal(t, plainWarning+"Added den (Jellyfin 10.11.0).\n", out.String())

	require.ErrorIs(t, addSubsonic(ctx, failingWriter{}, sess, "again", "http://music.example.com",
		sourceflags.AddFlags{User: "nick", APIKey: false}, opts), errWrite, "a warning that cannot be shown stops the add")
	require.ErrorIs(t, addJellyfin(ctx, failingWriter{}, sess, "again", "http://jellyfin.example.com",
		nickLogin(), opts), errWrite)
}
