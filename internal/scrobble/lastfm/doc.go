// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lastfm scrobbles to Last.fm with the user's own API account, and signs gofi in through
// the desktop authorization flow. Then it reports what plays now and the plays that count.
//
// Every call is a signed form post, whose api_sig is the MD5 of the parameters sorted by name, with
// each name followed by its value and the shared secret last.
//
// A call sends the API key and the session key only in its post body, and never sends the shared
// secret. No URL or error of a call ever contains them.
//
// [Service] is Last.fm as one of gofi's scrobbling services. It signs in with the user's API
// account and opens the sender that reports to Last.fm.
package lastfm
