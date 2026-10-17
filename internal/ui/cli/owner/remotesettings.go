// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// SettingsInstance is the running gofi's settings as its socket reaches them.
type SettingsInstance interface {
	// Setting returns a setting.
	Setting(ctx context.Context, key string) (ipc.Setting, error)
	// Settings returns every setting, in the instance's registry order.
	Settings(ctx context.Context) ([]ipc.Setting, error)
	// SetSetting changes a setting.
	SetSetting(ctx context.Context, key string, args []string) (ipc.Setting, error)
	// ResetSetting restores a setting, or every setting when key is "", to its default.
	ResetSetting(ctx context.Context, key string) error
	// ImportSettings changes several settings in one write, returning the keys set.
	ImportSettings(ctx context.Context, values map[string][]string) ([]string, error)
}

// remoteSettings reads and changes the settings of the running gofi, which writes each change itself
// and so applies it at once. It checks every key and value against this gofi's own settings
// before it sends them, so a mistake fails as it does without an instance, and it sends the
// paths of a path list made absolute here, since the instance resolves nothing against this
// command's working directory.
type remoteSettings struct {
	// instance is the running gofi.
	instance SettingsInstance
	// registry defines the settings, as the instance's own registry does.
	registry *settings.Registry
}

// The running gofi's settings are what the commands read and change while it runs.
var (
	_ SettingsInstance = (*ipc.Client)(nil)
	_ SettingsWriter   = (*remoteSettings)(nil)
)

// newRemoteSettings returns the settings of the running gofi.
//
// Parameters:
//   - instance: the running gofi.
//   - registry: the settings this gofi defines.
//
// Returns:
//   - *remoteSettings: the settings.
func newRemoteSettings(instance SettingsInstance, registry *settings.Registry) *remoteSettings {
	return &remoteSettings{instance: instance, registry: registry}
}

// Get returns the value of key, as the running gofi holds it.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the setting's key.
//
// Returns:
//   - settings.Value: the value.
//   - error: [settings.ErrUnknownKey] before any call, or the call failure.
func (r *remoteSettings) Get(ctx context.Context, key string) (settings.Value, error) {
	def, err := r.registry.Lookup(key)
	if err != nil {
		return settings.Value{}, err //nolint:wrapcheck // The lookup names the key already.
	}

	value, err := r.instance.Setting(ctx, key)
	if err != nil {
		return settings.Value{}, fmt.Errorf("running gofi: %w", err)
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
//   - []settings.Value: the values, in the instance's order.
//   - error: the call failure.
func (r *remoteSettings) List(ctx context.Context) ([]settings.Value, error) {
	all, err := r.instance.Settings(ctx)
	if err != nil {
		return nil, fmt.Errorf("running gofi: %w", err)
	}

	values := make([]settings.Value, 0, len(all))

	for i := range all {
		def, lookupErr := r.registry.Lookup(all[i].Key)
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
//   - error: [settings.ErrUnknownKey] before any call, or the call failure.
func (r *remoteSettings) Reset(ctx context.Context, key string) error {
	if key != "" {
		_, err := r.registry.Lookup(key)
		if err != nil {
			return err //nolint:wrapcheck // The lookup names the key already.
		}
	}

	err := r.instance.ResetSetting(ctx, key)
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
//   - settings.Value: the value stored.
//   - error: [settings.ErrUnknownKey] or [settings.ErrInvalidValue] before any call, or the call
//     failure.
func (r *remoteSettings) Set(ctx context.Context, key string, args []string) (settings.Value, error) {
	def, err := r.registry.Lookup(key)
	if err != nil {
		return settings.Value{}, err //nolint:wrapcheck // The lookup names the key already.
	}

	sent, err := canonicalArgs(&def, args)
	if err != nil {
		return settings.Value{}, err
	}

	value, err := r.instance.SetSetting(ctx, key, sent)
	if err != nil {
		return settings.Value{}, fmt.Errorf("running gofi: %w", err)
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
//   - error: [settings.ErrUnknownKey] or [settings.ErrInvalidValue] before any call, naming the
//     first bad key in order, or the call failure.
func (r *remoteSettings) SetAll(ctx context.Context, values map[string][]string) ([]string, error) {
	sent := make(map[string][]string, len(values))

	for _, key := range slices.Sorted(maps.Keys(values)) {
		def, err := r.registry.Lookup(key)
		if err != nil {
			return nil, err //nolint:wrapcheck // The lookup names the key already.
		}

		sent[key], err = canonicalArgs(&def, values[key])
		if err != nil {
			return nil, err
		}
	}

	keys, err := r.instance.ImportSettings(ctx, sent)
	if err != nil {
		return nil, fmt.Errorf("running gofi: %w", err)
	}

	return keys, nil
}

// canonicalArgs validates args for a setting and returns them as the setting stores them: the
// paths of a path list made absolute and without repeats, and any other value in its canonical
// text.
//
// Parameters:
//   - def: the setting.
//   - args: the value, one argument per path of a path list.
//
// Returns:
//   - []string: the arguments, which parse to the same value anywhere.
//   - error: [settings.ErrInvalidValue] for a value the setting does not take.
func canonicalArgs(def *settings.Def, args []string) ([]string, error) {
	text, err := def.Parse(args)
	if err != nil {
		return nil, err //nolint:wrapcheck // The parse names the setting already.
	}

	if def.Kind != settings.KindPaths {
		return []string{text}, nil
	}

	decoded, err := def.Decode(text)
	if err != nil {
		return nil, err //nolint:wrapcheck // The decode names the setting already.
	}

	paths, ok := decoded.([]string)
	if !ok {
		return nil, fmt.Errorf("%w: %s is not a path list", settings.ErrInvalidValue, def.Key)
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
//   - settings.Value: the value.
func valueOf(def *settings.Def, setting *ipc.Setting) settings.Value {
	return settings.Value{Text: setting.Value, Def: *def, Default: setting.Default}
}
