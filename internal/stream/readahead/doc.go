// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package readahead reads remote audio ahead of the decoder, so network reads stay off the audio
// thread.
//
// A [Reader] fills a bounded buffer on its own goroutine. [Open] puts a file's body under it with a
// reader that resumes after the connection drops. A [StallGuard] ends a read from a server that
// keeps the connection open but stops sending.
package readahead
