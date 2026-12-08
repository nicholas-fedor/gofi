// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"errors"
)

// errWindowLoad is the failure of a source that cannot be reached.
var errWindowLoad = errors.New("connection refused")
