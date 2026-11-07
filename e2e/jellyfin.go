// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// Jellyfin is a fake Jellyfin server that serves fixture albums to [Jellyfin.User], who signs in
// with [Jellyfin.Password] or through Quick Connect with [Jellyfin.Code]. It accepts only the
// token it handed out last. It holds each Quick Connect sign-in until [Jellyfin.Approve], as a
// person approving the code in Jellyfin would.
type Jellyfin struct {
	// server is the HTTP server.
	server *httptest.Server
	// User is the account name the server accepts.
	User string
	// Password is the password the server accepts.
	Password string
	// Code is the Quick Connect code the server hands out.
	Code string
	// Secret is the Quick Connect secret the server hands out with the code.
	Secret string
	// token is the token the server accepts, or "" for none.
	token string
	// albums are the albums the server holds, newest first.
	albums []fixture.Album
	// issued counts the tokens handed out.
	issued int
	// mu guards token, issued and approved.
	mu sync.Mutex
	// approved reports whether the Quick Connect sign-in was approved.
	approved bool
}

// Jellyfin protocol values.
const (
	// jellyfinUserID identifies the account.
	jellyfinUserID = "e2e-user"
	// jellyfinPassword is the password of a new fake.
	jellyfinPassword = "e2e-jellyfin-password"
	// jellyfinCode is the Quick Connect code of a new fake.
	jellyfinCode = "314159"
	// jellyfinSecret is the Quick Connect secret of a new fake.
	jellyfinSecret = "e2e-quick-connect-secret"
	// jellyfinToken prefixes the tokens the fake hands out.
	jellyfinToken = "e2e-jellyfin-token-"
	// jellyfinTick is one tick of the clock Jellyfin measures lengths in.
	jellyfinTick = 100 * time.Nanosecond
)

// NewJellyfin starts a fake Jellyfin server that holds albums, newest first. The caller closes
// it.
//
// Parameters:
//   - albums: the albums, such as [fixture.RemoteLibrary].
//
// Returns:
//   - *Jellyfin: the running server.
func NewJellyfin(albums []fixture.Album) *Jellyfin {
	fake := &Jellyfin{
		server: nil, User: fakeUser, Password: jellyfinPassword, Code: jellyfinCode, Secret: jellyfinSecret,
		token: "", albums: albums, issued: 0, mu: sync.Mutex{}, approved: false,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /System/Info", fake.info)
	mux.HandleFunc("GET /Items", fake.items)
	mux.HandleFunc("POST /Users/AuthenticateByName", fake.login)
	mux.HandleFunc("GET /QuickConnect/Enabled", func(resp http.ResponseWriter, _ *http.Request) {
		writeJSON(resp, true)
	})
	mux.HandleFunc("POST /QuickConnect/Initiate", fake.initiate)
	mux.HandleFunc("GET /QuickConnect/Connect", fake.state)
	mux.HandleFunc("POST /Users/AuthenticateWithQuickConnect", fake.finish)

	fake.server = httptest.NewServer(mux)

	return fake
}

// AddJellyfin adds server to the sandbox as a music server named name. It keeps credentials in
// an encrypted secrets file locked with passphrase. It creates the file with gofi auth init when
// the sandbox has none. Then it logs in with a password through gofi source add jellyfin. Start
// gofi with the same [Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Den.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddJellyfin(ctx context.Context, sb *Sandbox, name string, server *Jellyfin, passphrase string) error {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, passphrase+"\n"+server.Password+"\n",
		"source", "add", "jellyfin", name, server.URL(), "--user", server.User)

	return err
}

// Approve approves the Quick Connect sign-in, as the user does in Jellyfin.
func (f *Jellyfin) Approve() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.approved = true
}

// Close stops the server.
func (f *Jellyfin) Close() {
	f.server.Close()
}

// Revoke refuses every token handed out so far, as after the user signs gofi out in Jellyfin.
// The next sign-in hands out a new one.
func (f *Jellyfin) Revoke() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.token = ""
}

// Token returns the token the server accepts now.
//
// Returns:
//   - string: the token, or "" for none.
func (f *Jellyfin) Token() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.token
}

// URL returns the server's address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234.
func (f *Jellyfin) URL() string {
	return f.server.URL
}

// authorized reports whether a request carries the token the server accepts.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - bool: whether the token is accepted.
func (f *Jellyfin) authorized(req *http.Request) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.token != "" && strings.Contains(req.Header.Get("Authorization"), `Token="`+f.token+`"`)
}

// finish answers the end of a Quick Connect sign-in with a new token, once it was approved.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Jellyfin) finish(resp http.ResponseWriter, req *http.Request) {
	var body map[string]string

	err := json.NewDecoder(req.Body).Decode(&body)

	approved := f.isApproved()

	if err != nil || body["Secret"] != f.Secret || !approved {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	writeJSON(resp, f.issue())
}

// info answers the server's name and version to a signed-in client.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Jellyfin) info(resp http.ResponseWriter, req *http.Request) {
	if !f.authorized(req) {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	writeJSON(resp, map[string]any{"ServerName": "E2e", "Version": "10.11.0"})
}

// initiate starts a Quick Connect sign-in, which waits for approval.
//
// Parameters:
//   - resp: the response.
func (f *Jellyfin) initiate(resp http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.approved = false

	writeJSON(resp, map[string]any{"Secret": f.Secret, "Code": f.Code, "Authenticated": false})
}

// isApproved reports whether the Quick Connect sign-in was approved.
//
// Returns:
//   - bool: whether it was approved.
func (f *Jellyfin) isApproved() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.approved
}

// issue hands out a new token, which replaces the one the server accepted.
//
// Returns:
//   - map[string]any: the sign-in's response body.
func (f *Jellyfin) issue() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.issued++

	f.token = jellyfinToken + strconv.Itoa(f.issued)

	return map[string]any{"User": map[string]any{"Id": jellyfinUserID, "Name": f.User}, "AccessToken": f.token}
}

// items answers a page of the user's albums, in the order the server holds them, whatever the
// order asked for. It lists no other kind of item.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Jellyfin) items(resp http.ResponseWriter, req *http.Request) {
	if !f.authorized(req) {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	query := req.URL.Query()
	if query.Get("IncludeItemTypes") != "MusicAlbum" {
		http.Error(resp, "only albums are listed", http.StatusBadRequest)

		return
	}

	start := min(max(atoi(query.Get("StartIndex"), 0), 0), len(f.albums))
	end := min(start+max(atoi(query.Get("Limit"), len(f.albums)), 0), len(f.albums))

	items := make([]map[string]any, 0, end-start)

	for index, album := range f.albums[start:end] {
		var length time.Duration

		for _, track := range album.Tracks {
			length += track.Length
		}

		items = append(items, map[string]any{
			"Id": "album-" + strconv.Itoa(start+index), "Name": album.Title, "AlbumArtist": album.Artist,
			"ProductionYear": album.Year, "RunTimeTicks": int64(length / jellyfinTick),
		})
	}

	writeJSON(resp, map[string]any{"Items": items, "TotalRecordCount": len(f.albums)})
}

// login answers a password sign-in with a new token.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Jellyfin) login(resp http.ResponseWriter, req *http.Request) {
	var body map[string]string

	err := json.NewDecoder(req.Body).Decode(&body)
	if err != nil || body["Username"] != f.User || body["Pw"] != f.Password {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	writeJSON(resp, f.issue())
}

// state answers whether the Quick Connect sign-in with the secret was approved.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Jellyfin) state(resp http.ResponseWriter, req *http.Request) {
	if req.URL.Query().Get("secret") != f.Secret {
		http.NotFound(resp, req)

		return
	}

	approved := f.isApproved()

	writeJSON(resp, map[string]any{"Secret": f.Secret, "Code": f.Code, "Authenticated": approved})
}

// writeJSON writes a response body as JSON.
//
// Parameters:
//   - resp: the response.
//   - body: the response body.
func writeJSON(resp http.ResponseWriter, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		http.Error(resp, err.Error(), http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write(data) //nolint:errcheck // A client that hung up needs no answer.
}
