// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// The hosts of the backup tests.
const (
	// assignedHost is the host YouTube assigned.
	assignedHost = "rr1---sn-near.googlevideo.com"
	// backupHost is the first other host that the URL names.
	backupHost = "rr3---sn-far.googlevideo.com"
	// lastHost is the second other host that the URL names.
	lastHost = "rr3---sn-farther.googlevideo.com"
)

// fakeDNS answers lookups from a table and records them.
type fakeDNS struct {
	// known maps each host in DNS to the failure of its lookup, or to nil for one with an address.
	known map[string]error
	// asked are the hosts looked up, in order, without the final dot.
	asked []string
}

// lookup answers one lookup.
//
// Parameters:
//   - name: the host with a final dot. A name without the dot has no address.
//
// Returns:
//   - []string: an address for a known host.
//   - error: the host's failure, or a [net.DNSError] that reports no address for an unknown host.
func (d *fakeDNS) lookup(_ context.Context, name string) ([]string, error) {
	host, rooted := strings.CutSuffix(name, ".")

	d.asked = append(d.asked, host)

	err, ok := d.known[host]
	if !ok || !rooted {
		err = &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}

	if err != nil {
		return nil, err
	}

	return []string{"192.0.2.1"}, nil
}

// noProxy reports that no proxy applies to an address.
//
// Returns:
//   - bool: false.
func noProxy(*url.URL) bool {
	return false
}

// mediaAt returns a media URL.
//
// Parameters:
//   - host: the URL's host.
//   - query: the start of the query, such as "mn=sn-near,sn-far&fvip=3".
//
// Returns:
//   - string: the URL.
func mediaAt(host, query string) string {
	return "https://" + host + "/videoplayback?" + query + "&expire=1&sig=a%3D%3D"
}

// TestResolveBackupHost covers the host of a resolved URL. It is a backup host only when DNS has no
// address for the assigned one and has one for the backup. The info for a download names the same
// URL.
func TestResolveBackupHost(t *testing.T) {
	t.Parallel()

	const sites = "mn=sn-near%2Csn-far,sn-farther&fvip=3"

	slow := &net.DNSError{Err: "i/o timeout", Name: assignedHost, IsTimeout: true, IsTemporary: true}

	for name, tt := range map[string]struct {
		known map[string]error
		want  string
		asked []string
	}{
		"assigned host has an address": {
			known: map[string]error{assignedHost: nil, backupHost: nil},
			want:  assignedHost, asked: []string{assignedHost},
		},
		"assigned host has none": {
			known: map[string]error{backupHost: nil, lastHost: nil},
			want:  backupHost, asked: []string{assignedHost, backupHost},
		},
		"first backup has none either": {
			known: map[string]error{lastHost: nil},
			want:  lastHost, asked: []string{assignedHost, backupHost, lastHost},
		},
		"no host has one": {
			known: nil,
			want:  assignedHost, asked: []string{assignedHost, backupHost, lastHost},
		},
		"lookup times out": {
			known: map[string]error{assignedHost: slow, backupHost: nil},
			want:  assignedHost, asked: []string{assignedHost},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			chosen := youtubetest.ResolvedFormat("webm", 4096)
			chosen["url"] = mediaAt(assignedHost, sites)

			yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveLine(t, chosen)})
			dns := &fakeDNS{known: tt.known, asked: nil}

			found, err := New(yt.Runner(), nil, trustsMedia, dns.lookup, noProxy).
				resolvePlay(t.Context(), testVideo, ytdlp.AudioFormat)
			require.NoError(t, err)

			assert.Equal(t, mediaAt(tt.want, sites), found.URL)
			assert.True(t, found.Fetchable())
			assert.Equal(t, tt.asked, dns.asked)

			var info struct {
				Formats []format `json:"formats"`
			}

			require.NoError(t, json.Unmarshal(found.Info, &info))
			require.Len(t, info.Formats, 1)
			assert.Equal(t, found.URL, info.Formats[0].URL)
		})
	}
}

// TestFormatLookupCanceled covers a caller that stops waiting during the lookup of a backup host.
//
// The cache does not keep the URL, whose host has no address. The next caller gets the backup host.
func TestFormatLookupCanceled(t *testing.T) {
	t.Parallel()

	chosen := youtubetest.ResolvedFormat("webm", 4096)
	chosen["url"] = "https://" + assignedHost + "/videoplayback?mn=sn-near,sn-far&fvip=3&expire=9999999999"

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveLine(t, chosen)})
	dns := &fakeDNS{known: map[string]error{backupHost: nil}, asked: nil}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	resolver := New(yt.Runner(), nil, trustsMedia, func(lookupCtx context.Context, name string) ([]string, error) {
		if name == backupHost+"." {
			cancel()
		}

		if lookupCtx.Err() != nil {
			return nil, &net.DNSError{Err: "operation was canceled", Name: name}
		}

		return dns.lookup(lookupCtx, name)
	}, noProxy)

	_, _, err := resolver.Format(ctx, testVideo)
	require.ErrorIs(t, err, context.Canceled)

	found, cached, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.False(t, cached)
	assert.Contains(t, found.URL, backupHost)
}

// TestReachableNoAnswer covers a DNS server that never answers. The URL stays as it is after three
// seconds.
func TestReachableNoAnswer(t *testing.T) {
	t.Parallel()

	runner := ytdlptest.New(t).Runner()

	synctest.Test(t, func(t *testing.T) {
		resolver := New(runner, nil, trustsMedia, func(ctx context.Context, name string) ([]string, error) {
			<-ctx.Done()

			return nil, &net.DNSError{Err: "i/o timeout", Name: name, IsTimeout: true}
		}, noProxy)
		address := mediaAt(assignedHost, "mn=sn-near,sn-far&fvip=3")
		start := time.Now()

		assert.Equal(t, address, resolver.reachable(t.Context(), address))
		assert.Equal(t, 3*time.Second, time.Since(start))
	})
}

// TestReachableProxied covers a URL that gofi fetches through a proxy, whose host it does not look
// up. The URL stays as it is.
func TestReachableProxied(t *testing.T) {
	t.Parallel()

	dns := &fakeDNS{known: map[string]error{backupHost: nil}, asked: nil}
	resolver := New(ytdlptest.New(t).Runner(), nil, trustsMedia, dns.lookup, func(target *url.URL) bool {
		return target.Hostname() == assignedHost
	})
	address := mediaAt(assignedHost, "mn=sn-near,sn-far&fvip=3")

	assert.Equal(t, address, resolver.reachable(t.Context(), address))
	assert.Empty(t, dns.asked)
}

// TestReachableUntrusted covers a URL at a host gofi does not fetch from, which it looks up nothing
// for.
func TestReachableUntrusted(t *testing.T) {
	t.Parallel()

	dns := &fakeDNS{known: nil, asked: nil}
	resolver := New(ytdlptest.New(t).Runner(), nil, trustsMedia, dns.lookup, noProxy)

	for _, address := range []string{
		"", "https://%zz/", mediaAt("rr1---sn-near.example.com", "mn=sn-near,sn-far&fvip=3"),
	} {
		assert.Equal(t, address, resolver.reachable(t.Context(), address))
	}

	assert.Empty(t, dns.asked)
}

// TestBackups covers the hosts a media URL names besides its own. It names none when the query
// leaves out the other sites or the server, or has a value that is not a site or a number.
func TestBackups(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		host  string
		query string
		want  []string
	}{
		"two others": {
			host: assignedHost, query: "mn=sn-near,sn-far,sn-farther&fvip=3", want: []string{backupHost, lastHost},
		},
		"assigned site listed last": {host: assignedHost, query: "mn=sn-far,sn-near&fvip=3", want: []string{backupHost}},
		"no sites":                  {host: assignedHost, query: "fvip=3", want: nil},
		"one site":                  {host: assignedHost, query: "mn=sn-near&fvip=3", want: nil},
		"no server":                 {host: assignedHost, query: "mn=sn-near,sn-far", want: nil},
		"server not a number":       {host: assignedHost, query: "mn=sn-near,sn-far&fvip=3.evil.example%2F", want: nil},
		"server too long":           {host: assignedHost, query: "mn=sn-near,sn-far&fvip=1000", want: nil},
		"server with a site":        {host: assignedHost, query: "mn=sn-near,sn-far&fvip=3---sn-x", want: nil},
		"site with a host":          {host: assignedHost, query: "mn=sn-near,sn-x.evil.example%2F&fvip=3", want: nil},
		"site with a user":          {host: assignedHost, query: "mn=sn-near,sn-x@evil&fvip=3", want: nil},
		"site with a line break":    {host: assignedHost, query: "mn=sn-near,sn-far%0A&fvip=3", want: nil},
		"host without a site":       {host: "manifest.googlevideo.com", query: "mn=sn-near,sn-far&fvip=3", want: nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			target, err := url.Parse(mediaAt(tt.host, tt.query))
			require.NoError(t, err)

			assert.Equal(t, tt.want, backups(target))
		})
	}
}
