// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// wireSetting is one setting's value as it is sent over the socket. A value is safe to send,
// since settings never hold credentials, which live in the secrets store.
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

// Remote reads and changes the settings of the running gofi, which writes each change itself and so
// applies it at once. It checks every key and value against this gofi's own registry before it
// sends them. A mistake then fails as it does without an instance. It sends the paths of a path
// list made absolute here, since the instance resolves nothing against this command's working
// directory.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
	// Registry defines the settings, as the instance's own registry does.
	Registry *Registry
}

// Defaults is the settings of a data directory without a database yet: every setting at its
// default.
type Defaults struct {
	// Registry defines the settings.
	Registry *Registry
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

// The running gofi's settings are read and changed as a database's are, and the defaults are
// read alike.
var (
	_ Service = Remote{Client: nil, Registry: nil}
	_ Lister  = Defaults{Registry: nil}
)

// Serve registers the config methods, which read and change the settings. Every change goes
// through the settings, whose watchers hear of it. An unknown key or an invalid value is the
// caller's mistake, and the call answers it with the settings' own message.
//
// Parameters:
//   - srv: the server.
//   - cfg: the running gofi's settings.
func Serve(srv *ipc.Server, cfg *Settings) {
	ipc.Register(srv, getMethod, func(ctx context.Context, params keyParams) (wireSetting, error) {
		value, err := cfg.Get(ctx, params.Key)
		if err != nil {
			return wireSetting{}, ipc.Fail("get setting", err)
		}

		return wireOf(&value), nil
	})

	ipc.Register(srv, listMethod, func(ctx context.Context, _ ipc.None) ([]wireSetting, error) {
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

	ipc.Register(srv, setMethod, func(ctx context.Context, params setParams) (wireSetting, error) {
		value, err := cfg.Set(ctx, params.Key, params.Args)
		if err != nil {
			return wireSetting{}, ipc.Fail("set setting", err)
		}

		return wireOf(&value), nil
	})

	ipc.Register(srv, resetMethod, func(ctx context.Context, params keyParams) (ipc.None, error) {
		err := cfg.Reset(ctx, params.Key)
		if err != nil {
			return ipc.None{}, ipc.Fail("reset setting", err)
		}

		return ipc.None{}, nil
	})

	ipc.Register(srv, importMethod, func(ctx context.Context, params importParams) (importResult, error) {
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

// Get returns the value of key, as the running gofi holds it.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the setting's key.
//
// Returns:
//   - Value: the value.
//   - error: [ErrUnknownKey] before any call, or the call failure.
func (r Remote) Get(ctx context.Context, key string) (Value, error) {
	def, err := r.Registry.Lookup(key)
	if err != nil {
		return Value{}, err
	}

	value, err := ipc.Call(ctx, r.Client, getMethod, keyParams{Key: key})
	if err != nil {
		return Value{}, fmt.Errorf("running gofi: %w", err)
	}

	return valueOf(&def, &value), nil
}

// List returns every setting's value, as the running gofi holds them. A setting this gofi does
// not define is left out, as one in the database is.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Value: the values, in the instance's order.
//   - error: the call failure.
func (r Remote) List(ctx context.Context) ([]Value, error) {
	all, err := ipc.Call(ctx, r.Client, listMethod, ipc.None{})
	if err != nil {
		return nil, fmt.Errorf("running gofi: %w", err)
	}

	values := make([]Value, 0, len(all))

	for i := range all {
		def, lookupErr := r.Registry.Lookup(all[i].Key)
		if lookupErr != nil {
			continue
		}

		values = append(values, valueOf(&def, &all[i]))
	}

	return values, nil
}

// Reset restores key, or every setting when key is "", to its default in the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the setting's key, or "".
//
// Returns:
//   - error: [ErrUnknownKey] before any call, or the call failure.
func (r Remote) Reset(ctx context.Context, key string) error {
	if key != "" {
		_, err := r.Registry.Lookup(key)
		if err != nil {
			return err
		}
	}

	_, err := ipc.Call(ctx, r.Client, resetMethod, keyParams{Key: key})
	if err != nil {
		return fmt.Errorf("running gofi: %w", err)
	}

	return nil
}

// Set changes key in the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the setting's key.
//   - args: the new value, one argument per path of a path list.
//
// Returns:
//   - Value: the value stored.
//   - error: [ErrUnknownKey] or [ErrInvalidValue] before any call, or the call failure.
func (r Remote) Set(ctx context.Context, key string, args []string) (Value, error) {
	def, err := r.Registry.Lookup(key)
	if err != nil {
		return Value{}, err
	}

	sent, err := canonicalArgs(&def, args)
	if err != nil {
		return Value{}, err
	}

	value, err := ipc.Call(ctx, r.Client, setMethod, setParams{Key: key, Args: sent})
	if err != nil {
		return Value{}, fmt.Errorf("running gofi: %w", err)
	}

	return valueOf(&def, &value), nil
}

// SetAll changes several settings in the running gofi in one write.
//
// Parameters:
//   - ctx: bounds the call.
//   - values: the arguments of each setting, by key.
//
// Returns:
//   - []string: the keys set, sorted.
//   - error: [ErrUnknownKey] or [ErrInvalidValue] before any call, naming the first bad key in
//     order, or the call failure.
func (r Remote) SetAll(ctx context.Context, values map[string][]string) ([]string, error) {
	sent := make(map[string][]string, len(values))

	for _, key := range slices.Sorted(maps.Keys(values)) {
		def, err := r.Registry.Lookup(key)
		if err != nil {
			return nil, err
		}

		sent[key], err = canonicalArgs(&def, values[key])
		if err != nil {
			return nil, err
		}
	}

	result, err := ipc.Call(ctx, r.Client, importMethod, importParams{Values: sent})
	if err != nil {
		return nil, fmt.Errorf("running gofi: %w", err)
	}

	return result.Keys, nil
}

// Get returns the default of key.
//
// Parameters:
//   - _: the context, which the defaults do not need.
//   - key: the setting's key.
//
// Returns:
//   - Value: the default value.
//   - error: [ErrUnknownKey] for an unknown key.
func (d Defaults) Get(_ context.Context, key string) (Value, error) {
	def, err := d.Registry.Lookup(key)
	if err != nil {
		return Value{}, err
	}

	return Value{Text: def.Default, Def: def, Default: true}, nil
}

// List returns every setting at its default, in registry order.
//
// Parameters:
//   - _: the context, which the defaults do not need.
//
// Returns:
//   - []Value: the default values.
//   - error: always nil.
func (d Defaults) List(_ context.Context) ([]Value, error) {
	defs := d.Registry.Defs()
	values := make([]Value, 0, len(defs))

	for _, def := range defs {
		values = append(values, Value{Text: def.Default, Def: def, Default: true})
	}

	return values, nil
}

// canonicalArgs validates the arguments for a setting and returns them as the setting stores
// them: the paths of a path list made absolute and without repeats, and any other value in its
// canonical text.
//
// Parameters:
//   - def: the setting.
//   - args: the value, one argument per path of a path list.
//
// Returns:
//   - []string: the arguments, which parse to the same value anywhere.
//   - error: [ErrInvalidValue] for a value the setting does not take.
func canonicalArgs(def *Def, args []string) ([]string, error) {
	text, err := def.Parse(args)
	if err != nil {
		return nil, err
	}

	if def.Kind != kindPaths {
		return []string{text}, nil
	}

	decoded, err := def.decode(text)
	if err != nil {
		return nil, err
	}

	paths, ok := decoded.([]string)
	if !ok {
		return nil, fmt.Errorf("%w: %s is not a path list", ErrInvalidValue, def.Key)
	}

	return paths, nil
}

// valueOf turns a setting as the instance sends it into its value.
//
// Parameters:
//   - def: the setting's definition.
//   - setting: the setting as the instance sent it.
//
// Returns:
//   - Value: the value.
func valueOf(def *Def, setting *wireSetting) Value {
	return Value{Text: setting.Value, Def: *def, Default: setting.Default}
}
