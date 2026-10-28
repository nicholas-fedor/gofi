// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// wireSetting is one setting's value as the socket carries it. Settings never hold credentials,
// which live in the secrets store, so a value is safe to send.
type wireSetting struct {
	// Key is the setting's dotted name, such as audio.replaygain.
	Key string `json:"key"`
	// Value is the canonical text of the value.
	Value string `json:"value"`
	// Default reports whether the value is the default because none was set.
	Default bool `json:"default"`
}

// keyParams names a setting.
type keyParams struct {
	// Key is the setting's dotted name, or "" for every setting where the method allows it.
	Key string `json:"key"`
}

// setParams changes a setting.
type setParams struct {
	// Key is the setting's dotted name.
	Key string `json:"key"`
	// Args are the new value's arguments, one per path of a path list. Paths are absolute, since
	// the server resolves nothing against the client's working directory.
	Args []string `json:"args"`
}

// importParams changes several settings at once.
type importParams struct {
	// Values holds the arguments of each setting, by key.
	Values map[string][]string `json:"values"`
}

// importResult lists the settings an import changed.
type importResult struct {
	// Keys are the keys set, sorted.
	Keys []string `json:"keys"`
}

// The config methods.
var (
	// getMethod returns one setting.
	getMethod = ipc.Method[keyParams, wireSetting]{Name: "config.get"}
	// listMethod returns every setting, in registry order.
	listMethod = ipc.Method[ipc.None, []wireSetting]{Name: "config.list"}
	// setMethod changes one setting.
	setMethod = ipc.Method[setParams, wireSetting]{Name: "config.set"}
	// resetMethod restores one setting, or every setting, to its default.
	resetMethod = ipc.Method[keyParams, ipc.None]{Name: "config.reset"}
	// importMethod changes several settings in one write.
	importMethod = ipc.Method[importParams, importResult]{Name: "config.import"}
)

// Serve registers the config methods, which read and change cfg. Every change goes through cfg,
// so its watchers hear of it. An unknown key or an invalid value is the caller's mistake, and the
// call answers it with the settings' own message.
//
// Parameters:
//   - reg: the server.
//   - cfg: the running gofi's settings.
func Serve(reg ipc.Registrar, cfg *Settings) {
	ipc.Register(reg, getMethod, func(ctx context.Context, params keyParams) (wireSetting, error) {
		value, err := cfg.Get(ctx, params.Key)
		if err != nil {
			return wireSetting{}, ipc.Fail("get setting", err)
		}

		return wireOf(&value), nil
	})

	ipc.Register(reg, listMethod, func(ctx context.Context, _ ipc.None) ([]wireSetting, error) {
		values, err := cfg.List(ctx)
		if err != nil {
			return nil, ipc.Fail("list settings", err)
		}

		out := make([]wireSetting, 0, len(values))
		for i := range values {
			out = append(out, wireOf(&values[i]))
		}

		return out, nil
	})

	ipc.Register(reg, setMethod, func(ctx context.Context, params setParams) (wireSetting, error) {
		value, err := cfg.Set(ctx, params.Key, params.Args)
		if err != nil {
			return wireSetting{}, ipc.Fail("set setting", err)
		}

		return wireOf(&value), nil
	})

	ipc.Register(reg, resetMethod, func(ctx context.Context, params keyParams) (ipc.None, error) {
		err := cfg.Reset(ctx, params.Key)
		if err != nil {
			return ipc.None{}, ipc.Fail("reset setting", err)
		}

		return ipc.None{}, nil
	})

	ipc.Register(reg, importMethod, func(ctx context.Context, params importParams) (importResult, error) {
		keys, err := cfg.SetAll(ctx, params.Values)
		if err != nil {
			return importResult{}, ipc.Fail("import settings", err)
		}

		return importResult{Keys: keys}, nil
	})
}

// wireOf turns a setting's value into its wire form.
//
// Parameters:
//   - value: the value.
//
// Returns:
//   - wireSetting: the wire form.
func wireOf(value *Value) wireSetting {
	return wireSetting{Key: value.Def.Key, Value: value.Text, Default: value.Default}
}
