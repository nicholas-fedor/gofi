// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

// FuzzLimitJSON checks that for valid JSON the reader counts exactly the objects and arrays the
// decoder opens, read whole or a byte at a time, so a limit never refuses JSON within it and
// never lets more through.
func FuzzLimitJSON(f *testing.F) {
	for _, seed := range []string{
		`{}`, `[]`, `[{"a":[1,{"b":"}"}]}]`, `"\\\""`, `{"a":"["}`, `[[[[]]]]`, `null`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if !json.Valid(data) {
			return
		}

		opened := countOpened(t, data)

		for _, wrap := range []func(io.Reader) io.Reader{
			func(r io.Reader) io.Reader { return r }, iotest.OneByteReader,
		} {
			got, err := io.ReadAll(LimitJSON(wrap(bytes.NewReader(data)), opened))
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("a limit of %d refused %q: %v", opened, data, err)
			}

			if opened == 0 {
				continue
			}

			_, err = io.ReadAll(LimitJSON(wrap(bytes.NewReader(data)), opened-1))
			if !errors.Is(err, ErrTooManyValues) {
				t.Fatalf("a limit of %d passed %q, which opens %d", opened-1, data, opened)
			}
		}
	})
}

// countOpened returns how many objects and arrays valid JSON opens, as the decoder sees them.
//
// Parameters:
//   - t: the test.
//   - data: the JSON.
//
// Returns:
//   - int: the count.
func countOpened(t *testing.T, data []byte) int {
	t.Helper()

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	opened := 0

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return opened
		}

		if err != nil {
			t.Fatalf("decode valid JSON %q: %v", data, err)
		}

		if delim, ok := tok.(json.Delim); ok && (delim == '{' || delim == '[') {
			opened++
		}
	}
}
