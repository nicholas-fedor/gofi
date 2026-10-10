// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sessionbus

import "errors"

// ErrUnreachable is returned when the session has no bus, or its bus does not answer. gofi runs
// on without the desktop integrations then.
var ErrUnreachable = errors.New("no session bus")
