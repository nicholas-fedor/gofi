// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package refusal declares the failures that are the caller's mistake, such as a name nothing
// has or a value a setting does not take, rather than a failure of gofi itself. A domain
// declares its refusals with [New], and the running gofi's socket answers each as the caller's
// mistake, with its own message.
package refusal
