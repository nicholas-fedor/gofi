// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfmtest

import (
	"crypto/md5" //nolint:gosec // The fake checks Last.fm's MD5 signatures.
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Error codes the fake returns.
const (
	// codeInvalidParameters means a required parameter is missing.
	codeInvalidParameters = 6
	// codeInvalidSession means the session key is wrong.
	codeInvalidSession = 9
	// codeInvalidKey means the API key is wrong.
	codeInvalidKey = 10
	// codeBadSignature means the signature is wrong.
	codeBadSignature = 13
	// codeUnauthorizedToken means the user has not allowed the token.
	codeUnauthorizedToken = 14
)

// method answers a call whose API key and signature are right.
//
// Parameters:
//   - resp: the response.
//   - form: the call's parameters.
func (f *Fake) method(resp http.ResponseWriter, form url.Values) {
	f.mu.Lock()
	defer f.mu.Unlock()

	switch form.Get("method") {
	case "auth.getToken":
		token := TokenPrefix + strconv.Itoa(len(f.tokens)+1)

		f.tokens[token] = f.allowAll

		reply(resp, fmt.Sprintf(`{"token":%q}`, token))
	case "auth.getSession":
		if !f.tokens[form.Get("token")] {
			fail(resp, codeUnauthorizedToken, "Unauthorized Token - This token has not been issued")

			return
		}

		delete(f.tokens, form.Get("token"))

		f.sessions++

		reply(resp, fmt.Sprintf(`{"session":{"name":%q,"key":%q,"subscriber":0}}`, f.account.User,
			f.account.Session))
	case "track.updateNowPlaying", "track.scrobble":
		f.track(resp, form)
	default:
		fail(resp, codeInvalidParameters, "Invalid Method")
	}
}

// scrobble answers a batch of scrobbles as Last.fm does, with one outcome for one scrobble and a
// list for several. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - form: the call's parameters.
func (f *Fake) scrobble(resp http.ResponseWriter, form url.Values) {
	var outcomes []string

	for i := 0; form.Has("artist[" + strconv.Itoa(i) + "]"); i++ {
		at := "[" + strconv.Itoa(i) + "]"

		if form.Get("track"+at) == "" || form.Get("timestamp"+at) == "" {
			fail(resp, codeInvalidParameters, "Invalid parameters")

			return
		}

		code := 0
		if len(f.ignores) > 0 {
			code, f.ignores = f.ignores[0], f.ignores[1:]
		}

		if code == 0 {
			f.scrobbles = append(f.scrobbles, Scrobble{
				Artist: form.Get("artist" + at), Track: form.Get("track" + at), Album: form.Get("album" + at),
				Timestamp: form.Get("timestamp" + at), Duration: form.Get("duration" + at),
			})
		}

		outcomes = append(outcomes, fmt.Sprintf(`{"ignoredMessage":{"code":"%d","#text":""}}`, code))
	}

	f.batches = append(f.batches, len(outcomes))

	body := strings.Join(outcomes, ",")
	if len(outcomes) != 1 {
		body = "[" + body + "]"
	}

	reply(resp, `{"scrobbles":{"scrobble":`+body+`,"@attr":{"accepted":0,"ignored":0}}}`)
}

// serve answers one call, which must be a signed form post to the API root with the API key. Its
// query must be empty, which keeps every credential out of the URL.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serve(resp http.ResponseWriter, req *http.Request) {
	resp.Header().Set("Content-Type", "application/json")

	if req.Method != http.MethodPost || req.URL.Path != "/2.0/" || req.URL.RawQuery != "" || req.ParseForm() != nil {
		fail(resp, codeInvalidParameters, "post a form to the API root")

		return
	}

	form := req.PostForm

	switch {
	case form.Get("api_key") != f.account.Key:
		fail(resp, codeInvalidKey, "Invalid API key")
	case form.Get("api_sig") != Sign(form, f.account.Secret) || form.Get("format") != "json":
		fail(resp, codeBadSignature, "Invalid method signature supplied")
	default:
		f.method(resp, form)
	}
}

// track answers now playing and scrobble calls for the user's session key. The caller holds
// mu.
//
// Parameters:
//   - resp: the response.
//   - form: the call's parameters.
func (f *Fake) track(resp http.ResponseWriter, form url.Values) {
	if form.Get("sk") != f.account.Session {
		fail(resp, codeInvalidSession, "Invalid session key - Please re-authenticate")

		return
	}

	if len(f.failures) > 0 {
		code := f.failures[0]

		f.failures = f.failures[1:]

		fail(resp, code, "failing")

		return
	}

	if form.Get("method") == "track.updateNowPlaying" {
		f.playing = append(f.playing, Scrobble{
			Artist: form.Get("artist"), Track: form.Get("track"), Album: form.Get("album"), Timestamp: "",
			Duration: form.Get("duration"),
		})

		reply(resp, `{"nowplaying":{"ignoredMessage":{"code":"0","#text":""}}}`)

		return
	}

	f.scrobble(resp, form)
}

// Sign returns the signature Last.fm expects for a call. It is the MD5 of every parameter but
// api_sig, format, and callback, sorted by name. Each name is followed by its value, and the shared
// secret comes last.
//
// Parameters:
//   - form: the call's parameters.
//   - secret: the shared secret.
//
// Returns:
//   - string: the signature, in lower-case hex.
func Sign(form url.Values, secret string) string {
	parts := make([]string, 0, len(form)+1)

	for _, name := range slices.Sorted(maps.Keys(form)) {
		if name != "api_sig" && name != "format" && name != "callback" {
			parts = append(parts, name+form.Get(name))
		}
	}

	sum := md5.Sum([]byte(strings.Join(append(parts, secret), ""))) //nolint:gosec // Last.fm's signature is MD5.

	return hex.EncodeToString(sum[:])
}

// fail writes a Last.fm error.
//
// Parameters:
//   - resp: the response.
//   - code: the error code.
//   - message: the message.
func fail(resp http.ResponseWriter, code int, message string) {
	resp.WriteHeader(http.StatusForbidden)
	reply(resp, fmt.Sprintf(`{"error":%d,"message":%q}`, code, message))
}

// reply writes a body.
//
// Parameters:
//   - resp: the response.
//   - body: the body.
func reply(resp http.ResponseWriter, body string) {
	_, _ = io.WriteString(resp, body) //nolint:errcheck // The client side of the test reports a failed write.
}
