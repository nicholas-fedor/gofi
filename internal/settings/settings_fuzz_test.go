// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"bytes"
	"strings"
	"testing"
)

// FuzzReadTOML feeds arbitrary bytes to the settings importer, as gofi config import reads from a
// file. It checks that the importer fails with an import error or reads settings by dotted keys.
// A key is never empty, and it never starts or ends with a dot.
//
// The seed corpus has an export with every kind of value, nested tables, an array of tables
// and a value of a type that settings do not take.
func FuzzReadTOML(f *testing.F) {
	for _, seed := range []string{
		"[ui]\ntheme = \"gofi\"\nmouse = true\n[audio]\nsample_rate = 48000\n[local]\nfolders = [\"/a\", \"/b\"]\n",
		"[a.b.c]\nd = 1.5\n",
		"[[podcasts]]\nurl = \"x\"\n",
		"when = 1979-05-27T07:32:00Z\n",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		values, err := ReadTOML(bytes.NewReader(data))
		if err != nil {
			if !strings.Contains(err.Error(), "import settings") && !strings.Contains(err.Error(), ErrInvalidValue.Error()) {
				t.Fatalf("failed with %v", err)
			}

			return
		}

		for key := range values {
			if key == "" || strings.HasPrefix(key, ".") || strings.HasSuffix(key, ".") {
				t.Fatalf("read the key %q", key)
			}
		}
	})
}
