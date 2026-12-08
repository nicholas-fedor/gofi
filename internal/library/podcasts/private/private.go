// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package private

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// Private feeds.
const (
	// maxSecretURL is the longest address gofi keeps for a private feed. It is the largest value
	// one item of the smallest secrets store accepts.
	maxSecretURL = 2560
	// keyDigits is how many hex digits of a private feed address's SHA-256 tell its row apart
	// from another private feed's with the same address shown.
	keyDigits = 16
	// guidDigits is how many hex digits of an address's SHA-256 stand for a private feed's GUID
	// that is an address.
	guidDigits = 32
	// guidPrefix starts the GUID a private feed's episode keeps in place of an address.
	guidPrefix = "sha256:"
	// hiddenURL stands for an address that does not parse.
	hiddenURL = "(url)"
)

var (
	// ErrNoSecrets is returned for a private feed when the secrets store is not available. A
	// private feed's address never falls back to the database.
	ErrNoSecrets = errors.New("private feeds need the secrets store")
	// ErrTooLong is returned for a private feed address longer than the secrets store keeps. It
	// is the caller's mistake.
	ErrTooLong = refusal.New("the feed URL is too long for the secrets store")
	// ErrPrivateFeed is returned for a private feed through the running gofi, the caller's
	// mistake. Its address has credentials in it, which never cross gofi's socket. The running
	// gofi's podcasts.Remote sends none. The running gofi refuses one that arrives and does not repeat
	// it. Such a feed is added while gofi is closed.
	ErrPrivateFeed = refusal.New("already running: quit it first to add a private feed")
)

// Is reports whether a feed's address has credentials in it: user info, such as
// https://user:pass@host/feed, or a query string, such as Patreon's ?auth=. A feed whose token
// is in its path looks public. The user marks such a feed private when adding it.
//
// Parameters:
//   - rawURL: the address.
//
// Returns:
//   - bool: whether it has credentials in it.
func Is(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}

	return parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery
}

// FeedItem names the secrets store item that keeps the full feed address of the private podcast
// with id.
//
// Parameters:
//   - id: the podcast's ID.
//
// Returns:
//   - string: the item name, such as podcast/3/feed.
func FeedItem(id int64) string {
	return "podcast/" + strconv.FormatInt(id, 10) + "/feed"
}

// Shown returns a feed's address as gofi shows it: without user info, query string and
// fragment. A private podcast's row keeps no more than that, besides the fragment that tells it
// apart.
//
// Parameters:
//   - rawURL: the address, as the row keeps it or as the user gave it.
//
// Returns:
//   - string: the address shown, or "(url)" when it does not parse.
func Shown(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return hiddenURL
	}

	parsed.User, parsed.RawQuery, parsed.ForceQuery = nil, "", false
	parsed.Fragment, parsed.RawFragment = "", ""

	return parsed.String()
}

// SafeName returns a command's name for a podcast in a form that can be sent to the running gofi.
// A name that is a feed address with credentials becomes what a private podcast's row keeps of it.
// podcasts.Find takes that for the same podcast, and it has no credentials in it. Any other name is
// returned as it is.
//
// Parameters:
//   - name: the name, as podcasts.Find takes it.
//
// Returns:
//   - string: the name to send.
func SafeName(name string) string {
	name = strings.TrimSpace(name)
	if feed.CheckURL(name) != nil || !Is(name) {
		return name
	}

	return Kept(name)
}

// Hide replaces the address in a [*url.Error] with a text to show in its place, since the address
// can include a private feed's credentials. It leaves other errors alone.
//
// Parameters:
//   - err: the error, or nil.
//   - shown: what the error shows in place of the address.
//
// Returns:
//   - error: the error with the address replaced, or nil.
func Hide(err error, shown string) error {
	var urlErr *url.Error

	if !errors.As(err, &urlErr) {
		return err
	}

	return &url.Error{Op: urlErr.Op, URL: shown, Err: urlErr.Err}
}

// OriginOf returns the scheme and host of an address. That is all an error shows of a private
// feed's audio, whose path can hold the feed's token.
//
// Parameters:
//   - rawURL: the address.
//
// Returns:
//   - string: such as https://cdn.example, or "(url)" when it does not parse.
func OriginOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return hiddenURL
	}

	return parsed.Scheme + "://" + parsed.Host
}

// Kept returns what a private podcast's row keeps of its feed's address. It keeps the
// address without user info and query string. When neither marks it private, it keeps only its
// scheme and host, since its token is then in its path. A fragment of 16 hex digits of the full
// address's SHA-256 follows. With it, private feeds that are shown alike keep rows of their own,
// and adding the same feed again finds its row. The fragment is never sent, and reveals nothing of
// the token.
//
// Parameters:
//   - rawURL: the full address, which [feed.CheckURL] accepts.
//
// Returns:
//   - string: the address the row keeps.
func Kept(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return hiddenURL
	}

	kept := url.URL{
		Scheme: parsed.Scheme, Opaque: "", User: nil, Host: parsed.Host, Path: "", RawPath: "", OmitHost: false,
		ForceQuery: false, RawQuery: "", Fragment: digest(rawURL, keyDigits), RawFragment: "",
	}

	if Is(rawURL) {
		kept.Path, kept.RawPath = parsed.Path, parsed.RawPath
	}

	return kept.String()
}

// SealGUID returns the GUID a private feed's episode keeps. That is its own GUID, unless it is
// an http or https address, which can include the feed's token. The enclosure address an item
// without a GUID gets is such an address. Such a GUID becomes a hash of the address without its
// user info, query string and fragment. A token in its query string that changes from fetch to
// fetch then keeps the same GUID, and a token in its path is not kept.
//
// Parameters:
//   - guid: the GUID, as the feed gives it, or the enclosure address when the feed gives none.
//
// Returns:
//   - string: the GUID to keep.
func SealGUID(guid string) string {
	parsed, err := url.Parse(guid)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return guid
	}

	return guidPrefix + digest(Shown(guid), guidDigits)
}

// Check reports whether a private feed's address can be kept in the secrets store.
//
// Parameters:
//   - rawURL: the address.
//
// Returns:
//   - error: [feed.ErrBadURL], [ErrTooLong] naming the limit, or nil.
func Check(rawURL string) error {
	err := feed.CheckURL(rawURL)
	if err != nil {
		return err //nolint:wrapcheck // The feed package says what failed.
	}

	if len(rawURL) > maxSecretURL {
		return fmt.Errorf("%w: the limit is %d bytes", ErrTooLong, maxSecretURL)
	}

	return nil
}

// digest returns the first hex digits of the SHA-256 of text.
//
// Parameters:
//   - text: the text.
//   - digits: how many hex digits, at most 64.
//
// Returns:
//   - string: the digits.
func digest(text string, digits int) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:])[:digits]
}
