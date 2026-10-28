// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"github.com/nicholas-fedor/gofi/internal/source"
)

// The source registry reads the links the commands name.
var _ LinkResolver = (*source.Registry)(nil)
