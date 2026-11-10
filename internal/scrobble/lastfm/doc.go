// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lastfm scrobbles to Last.fm with the user's own API account. It signs gofi in through
// the desktop authorization flow. Then it reports what plays now and the plays that count.
//
// Every call is a signed form post. Its api_sig is the MD5 of the parameters sorted by name, with
// each name followed by its value. The shared secret comes last. The API key, the shared secret
// and the session key travel only in the post body, so no URL or error ever holds them.
//
// [Service] is Last.fm as one of gofi's scrobbling services. It signs in with the user's API
// account and opens the sender that reports to Last.fm.
package lastfm
