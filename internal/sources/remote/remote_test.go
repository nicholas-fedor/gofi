// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// testKey is the API key the fake server accepts.
const testKey = "key-123"

// recorder collects registered sources.
type recorder map[string]sources.Source

// Register records a source.
//
// Parameters:
//   - name: the key.
//   - src: the source.
func (r recorder) Register(name string, src sources.Source) {
	r[name] = src
}

// fakeLibrary is what the fake server holds. Tests change it between syncs.
type fakeLibrary struct {
	// lastScan is the scan time getScanStatus reports, or "" to report none.
	lastScan string
	// songs is how many songs the server holds.
	songs int
	// scanning reports a scan in progress.
	scanning bool
	// mu guards the fields.
	mu sync.Mutex
}

// set changes what the server holds.
//
// Parameters:
//   - songs: the song count.
//   - lastScan: the scan time.
//   - scanning: whether a scan is running.
func (l *fakeLibrary) set(songs int, lastScan string, scanning bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.songs, l.lastScan, l.scanning = songs, lastScan, scanning
}

// get returns what the server holds.
//
// Returns:
//   - int: the song count.
//   - string: the scan time.
//   - bool: whether a scan is running.
func (l *fakeLibrary) get() (int, string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.songs, l.lastScan, l.scanning
}

// navidrome is a fake server with songCount songs, paged like search3, that reports no scan
// state.
//
// Parameters:
//   - t: the test.
//   - songCount: how many songs the server holds.
//
// Returns:
//   - *httptest.Server: the server.
func navidrome(t *testing.T, songCount int) *httptest.Server {
	t.Helper()

	lib := &fakeLibrary{lastScan: "", songs: songCount, scanning: false, mu: sync.Mutex{}}

	return scanningServer(t, lib)
}

// scanningServer is a fake server serving lib, including its scan state.
//
// Parameters:
//   - t: the test.
//   - lib: what the server holds.
//
// Returns:
//   - *httptest.Server: the server.
func scanningServer(t *testing.T, lib *fakeLibrary) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")

		if query.Get("apiKey") != testKey {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))

			return
		}

		songCount, lastScan, scanning := lib.get()

		switch r.URL.Path {
		case "/rest/getScanStatus":
			if lastScan == "" {
				_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":0,"message":"no"}}}`))

				return
			}

			_, _ = fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","scanStatus":{"lastScan":%q,"scanning":%t}}}`,
				lastScan, scanning)
		case "/rest/ping":
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","type":"navidrome","serverVersion":"0.53"}}`))
		case "/rest/search3":
			offset, _ := strconv.Atoi(query.Get("songOffset"))
			count, _ := strconv.Atoi(query.Get("songCount"))

			body := `{"subsonic-response":{"status":"ok","searchResult3":{"song":[`
			var bodySb70 strings.Builder
			for i := offset; i < min(offset+count, songCount); i++ {
				if i > offset {
					bodySb70.WriteString(",")
				}

				fmt.Fprintf(&bodySb70, `{"id":"s%d","title":"Song %d","album":"Album","artist":"Band",`+
					`"suffix":"flac","duration":60,"created":"2024-05-01T10:00:00Z"}`, i, i)
			}
			body += bodySb70.String()

			_, _ = w.Write([]byte(body + `]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))

	t.Cleanup(server.Close)

	return server
}

// fixture opens a database and adds one Subsonic source for server, keyed by an API key.
//
// Parameters:
//   - t: the test.
//   - url: the server address.
//
// Returns:
//   - *store.Store: the database.
//   - *secretstest.Memory: the secrets store.
//   - accounts.Account: the source.
func fixture(t *testing.T, url string) (*store.Store, *secretstest.Memory, accounts.Account) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	acct := accounts.Account{Kind: KindSubsonic, Name: "home", URL: url}

	added, err := accounts.Add(t.Context(), db, creds, &acct, map[string]secrets.Secret{"apikey": secrets.New(testKey)})
	require.NoError(t, err)

	return db, creds, added
}

// TestSync covers syncing every song across pages into the library, recording the server
// software, and the source's albums then playing from its key.
func TestSync(t *testing.T) {
	t.Parallel()

	server := navidrome(t, pageSize+3)
	db, creds, acct := fixture(t, server.URL)
	ctx := t.Context()

	report, err := Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.NoError(t, err)
	assert.Equal(t, pageSize+3, report.Result.Added)
	assert.False(t, report.UpToDate, "a server without a scan state is always fetched")

	acct, err = accounts.Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, "navidrome", acct.Server)
	assert.Equal(t, "navidrome:1", Key(&acct))

	albums, err := library.Albums(ctx, db)
	require.NoError(t, err)
	require.Len(t, albums, 1)
	assert.Equal(t, "navidrome:1", albums[0].Source)
	assert.Equal(t, pageSize+3, albums[0].Tracks)

	registered := recorder{}
	require.NoError(t, Register(ctx, db, creds, registered, httpx.NewClient()))
	assert.Contains(t, registered, "navidrome:1")
}

// TestSyncFailures covers a server that refuses the key, missing credentials, and an unknown
// kind, each failing without touching the library.
func TestSyncFailures(t *testing.T) {
	t.Parallel()

	server := navidrome(t, 1)
	db, creds, acct := fixture(t, server.URL)
	ctx := t.Context()

	require.NoError(t, creds.Set(ctx, secrets.Item(acct.ID, "apikey"), secrets.New("wrong")))

	_, err := Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.Error(t, err)

	require.NoError(t, creds.Delete(ctx, secrets.Item(acct.ID, "apikey")))

	_, err = Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.ErrorIs(t, err, secrets.ErrNotFound)
	require.Error(t, Register(ctx, db, creds, recorder{}, httpx.NewClient()))

	other := acct
	other.Kind = "jukebox"

	_, err = Sync(ctx, db, creds, &other, httpx.NewClient(), nil)
	require.ErrorIs(t, err, ErrUnknownKind)

	_, err = Connect(ctx, creds, &other, httpx.NewClient())
	require.ErrorIs(t, err, ErrUnknownKind)

	bad := acct
	bad.URL = "music.example"
	require.NoError(t, creds.Set(ctx, secrets.Item(acct.ID, "apikey"), secrets.New(testKey)))

	_, err = Sync(ctx, db, creds, &bad, httpx.NewClient(), nil)
	require.Error(t, err)

	keyless := acct
	keyless.Fields = []string{}

	_, err = Sync(ctx, db, creds, &keyless, httpx.NewClient(), nil)
	require.Error(t, err, "no credential fields")

	albums, err := library.Albums(ctx, db)
	require.NoError(t, err)
	assert.Empty(t, albums)

	server.Close()

	_, err = Sync(ctx, db, creds, &acct, httpx.NewClient(), nil)
	require.Error(t, err)
}

// TestKey covers a source keyed by its kind when the server did not say what it runs.
func TestKey(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "subsonic:4", Key(&accounts.Account{Kind: "subsonic", ID: 4}))
}
