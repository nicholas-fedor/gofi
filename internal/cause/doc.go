// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package cause reads what went wrong from a failure's chain, such as a server name that was not
// found or a disk that is full, for a frontend to word in plain language.
//
// It reads the standard library's errors itself. Code that reads a cause from elsewhere, such as
// from a tool's message or an HTTP status, marks its failure with [Mark] or [Status].
package cause
