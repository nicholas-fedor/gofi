// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfintest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// signIn is a Jellyfin server that takes nick's password or a Quick Connect, which it approves
// after a set count of checks. It also serves its own name and version.
type signIn struct {
	// checksLeft is how many Quick Connect checks stay pending before approval.
	checksLeft int
	// mu guards checksLeft.
	mu sync.Mutex
}

// The account of the server [NewServer] starts.
const (
	// ServerUser is the account the server knows.
	ServerUser = "nick"
	// ServerPassword is that account's password.
	ServerPassword = "correct horse"
	// ServerToken is the token a login returns.
	ServerToken = "tok-abc123"
	// ServerDevice is the device ID the server expects every request to name.
	ServerDevice = "device-1"
)

// The account of the server [NewSignIn] starts.
const (
	// SignInToken is the token every sign-in brings.
	SignInToken = "jf-token-9"
	// SignInCode is the Quick Connect code.
	SignInCode = "482193"
)

// NewServer starts a server that answers like Jellyfin. Logins as [ServerUser] with
// [ServerPassword] get [ServerToken] and the user ID [CatalogUserID]. Every other request needs
// the token in the Authorization header, never in the URL, and goes to handle. Every request
// names [ServerDevice].
//
// Parameters:
//   - t: the test.
//   - handle: answers authenticated requests.
//
// Returns:
//   - *[httptest.Server]: the server, closed when the test ends.
func NewServer(t *testing.T, handle func(resp http.ResponseWriter, req *http.Request)) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		auth := req.Header.Get("Authorization")

		if strings.Contains(req.URL.String(), ServerToken) || strings.Contains(req.URL.String(), ServerPassword) {
			t.Errorf("a credential was sent in the URL: %s", req.URL)
		}

		if !strings.Contains(auth, `Client="gofi"`) || !strings.Contains(auth, `DeviceId="`+ServerDevice+`"`) {
			http.Error(resp, "missing client", http.StatusBadRequest)

			return
		}

		if req.URL.Path == "/Users/AuthenticateByName" {
			answerLogin(resp, req)

			return
		}

		if !strings.Contains(auth, `Token="`+ServerToken+`"`) {
			resp.WriteHeader(http.StatusUnauthorized)

			return
		}

		handle(resp, req)
	}))

	t.Cleanup(server.Close)

	return server
}

// NewSignIn starts a server that takes [ServerPassword], or a Quick Connect with [SignInCode].
// It approves the Quick Connect once the count of checks the caller sets have found it pending.
// Each sign-in brings [SignInToken] for the user user-9, named nick. The server names itself den,
// on Jellyfin 10.11.0.
//
// Parameters:
//   - t: the test.
//   - checks: how many Quick Connect checks stay pending.
//
// Returns:
//   - *[httptest.Server]: the server, closed when the test ends.
func NewSignIn(t *testing.T, checks int) *httptest.Server {
	t.Helper()

	fake := &signIn{checksLeft: checks, mu: sync.Mutex{}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)

	return server
}

// login answers AuthenticateByName with authorized for [ServerPassword], and refuses any other
// password.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - authorized: the reply to a login it takes.
func (*signIn) login(resp http.ResponseWriter, req *http.Request, authorized string) {
	var body map[string]string

	err := json.NewDecoder(req.Body).Decode(&body)
	if err != nil || body["Pw"] != ServerPassword {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	writeRaw(resp, authorized)
}

// serve answers the sign-in calls and the server's description.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *signIn) serve(resp http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	authorized := `{"User":{"Id":"user-9","Name":"nick"},"AccessToken":"` + SignInToken + `"}`

	switch req.URL.Path {
	case "/Users/AuthenticateByName":
		f.login(resp, req, authorized)
	case "/QuickConnect/Enabled":
		writeRaw(resp, "true")
	case "/QuickConnect/Initiate":
		writeRaw(resp, `{"Secret":"qc-1","Code":"`+SignInCode+`"}`)
	case "/QuickConnect/Connect":
		approved := f.checksLeft <= 0
		f.checksLeft--

		writeRaw(resp, `{"Authenticated":`+map[bool]string{true: "true", false: "false"}[approved]+`}`)
	case "/Users/AuthenticateWithQuickConnect":
		writeRaw(resp, authorized)
	case "/System/Info":
		if !strings.Contains(req.Header.Get("Authorization"), SignInToken) {
			resp.WriteHeader(http.StatusUnauthorized)

			return
		}

		writeRaw(resp, `{"ServerName":"den","Version":"10.11.0"}`)
	default:
		http.NotFound(resp, req)
	}
}

// answerLogin answers AuthenticateByName for [ServerUser] with [ServerPassword] by returning
// [CatalogUserID] and [ServerToken], and refuses anyone else.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func answerLogin(resp http.ResponseWriter, req *http.Request) {
	var body struct {
		Username string `json:"Username"` //nolint:tagliatelle // The Jellyfin wire format.
		Pw       string `json:"Pw"`       //nolint:tagliatelle // The Jellyfin wire format.
	}

	err := json.NewDecoder(req.Body).Decode(&body)
	if err != nil || body.Username != ServerUser || body.Pw != ServerPassword {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	writeRaw(resp, `{"User":{"Id":"`+CatalogUserID+`","Name":"Nick"},"AccessToken":"`+ServerToken+`"}`)
}

// writeRaw writes a JSON body as it is.
//
// Parameters:
//   - resp: the response.
//   - body: the JSON.
func writeRaw(resp http.ResponseWriter, body string) {
	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write([]byte(body)) //nolint:errcheck // A client that hung up needs no answer.
}
