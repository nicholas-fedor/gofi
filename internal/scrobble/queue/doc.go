// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package queue keeps the plays that wait in the database to be sent to a scrobbling service or
// a music server. Each play waits in its own row for one service, with what that service needs
// to record it and never a credential.
//
// A play is due at once when it is added. A submission that fails puts it off: the wait is a
// minute at first and doubles each time, up to an hour. A play older than 14 days, the oldest
// play Last.fm takes, is dropped. One read takes up to the most plays one submission to the
// service takes.
package queue
