// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Configurer reads and changes the settings of the running instance. The server writes every
// change through it, so the instance's own watchers of the settings hear of it.
type Configurer interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (settings.Value, error)
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]settings.Value, error)
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (settings.Value, error)
	// Reset restores key to its default, or every setting when key is "".
	Reset(ctx context.Context, key string) error
	// SetAll validates and stores several settings in one write, returning the keys set.
	SetAll(ctx context.Context, values map[string][]string) ([]string, error)
}

// Setting is one setting's value as the protocol carries it. Settings never hold credentials,
// which live in the secrets store, so a value is safe to send.
type Setting struct {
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

// The settings of a gofi are what the server reads and changes.
var _ Configurer = (*settings.Settings)(nil)

// ImportSettings changes several settings of the instance in one write, so either every value
// is stored or none is.
//
// Parameters:
//   - ctx: bounds the call.
//   - values: the arguments of each setting, by key, with paths absolute.
//
// Returns:
//   - []string: the keys set, sorted.
//   - error: the call failure, a [CodeInvalidParams] error for an unknown key or invalid value.
func (c *Client) ImportSettings(ctx context.Context, values map[string][]string) ([]string, error) {
	var result importResult

	err := c.call(ctx, methodConfigImport, importParams{Values: values}, &result)
	if err != nil {
		return nil, err
	}

	return result.Keys, nil
}

// ResetSetting restores a setting of the instance to its default.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the setting's key, or "" for every setting.
//
// Returns:
//   - error: the call failure, a [CodeInvalidParams] error for an unknown key.
func (c *Client) ResetSetting(ctx context.Context, key string) error {
	return c.call(ctx, methodConfigReset, keyParams{Key: key}, nil)
}

// SetSetting changes a setting of the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the setting's key.
//   - args: the new value's arguments, with paths absolute.
//
// Returns:
//   - Setting: the value stored.
//   - error: the call failure, a [CodeInvalidParams] error for an unknown key or invalid value.
func (c *Client) SetSetting(ctx context.Context, key string, args []string) (Setting, error) {
	var value Setting

	err := c.call(ctx, methodConfigSet, setParams{Key: key, Args: args}, &value)
	if err != nil {
		return Setting{}, err
	}

	return value, nil
}

// Setting returns a setting of the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the setting's key.
//
// Returns:
//   - Setting: the value.
//   - error: the call failure, a [CodeInvalidParams] error for an unknown key.
func (c *Client) Setting(ctx context.Context, key string) (Setting, error) {
	var value Setting

	err := c.call(ctx, methodConfigGet, keyParams{Key: key}, &value)
	if err != nil {
		return Setting{}, err
	}

	return value, nil
}

// Settings returns every setting of the instance, in its registry order.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Setting: the values.
//   - error: the call failure.
func (c *Client) Settings(ctx context.Context) ([]Setting, error) {
	var values []Setting

	err := c.call(ctx, methodConfigList, nil, &values)
	if err != nil {
		return nil, err
	}

	return values, nil
}

// configHandlers returns the handlers of the config methods.
//
// Returns:
//   - map[string]RawHandler: the handlers by method name.
func (s *Server) configHandlers() map[string]RawHandler {
	return map[string]RawHandler{
		methodConfigGet:    withResult(s.configGet),
		methodConfigList:   s.configList,
		methodConfigSet:    withResult(s.configSet),
		methodConfigReset:  withParams(s.configReset),
		methodConfigImport: withResult(s.configImport),
	}
}

// configGet returns one setting.
//
// Parameters:
//   - ctx: cancellation for the read.
//   - params: the key.
//
// Returns:
//   - Setting: the value.
//   - error: the read failure.
func (s *Server) configGet(ctx context.Context, params keyParams) (Setting, error) {
	value, err := s.cfg.Get(ctx, params.Key)
	if err != nil {
		return Setting{}, settingError("get setting", err)
	}

	return settingOf(&value), nil
}

// configImport changes several settings in one write.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - params: the arguments of each setting.
//
// Returns:
//   - importResult: the keys set.
//   - error: the validation or write failure.
func (s *Server) configImport(ctx context.Context, params importParams) (importResult, error) {
	keys, err := s.cfg.SetAll(ctx, params.Values)
	if err != nil {
		return importResult{}, settingError("import settings", err)
	}

	return importResult{Keys: keys}, nil
}

// configList returns every setting.
//
// Parameters:
//   - ctx: cancellation for the read.
//   - _: the params, which the list ignores.
//
// Returns:
//   - any: the []Setting.
//   - error: the read failure.
func (s *Server) configList(ctx context.Context, _ json.RawMessage) (any, error) {
	values, err := s.cfg.List(ctx)
	if err != nil {
		return nil, settingError("list settings", err)
	}

	out := make([]Setting, 0, len(values))
	for i := range values {
		out = append(out, settingOf(&values[i]))
	}

	return out, nil
}

// configReset restores one setting, or every setting, to its default.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - params: the key, or "" for every setting.
//
// Returns:
//   - error: the validation or write failure.
func (s *Server) configReset(ctx context.Context, params keyParams) error {
	return settingError("reset setting", s.cfg.Reset(ctx, params.Key))
}

// configSet changes one setting.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - params: the key and the arguments.
//
// Returns:
//   - Setting: the value stored.
//   - error: the validation or write failure.
func (s *Server) configSet(ctx context.Context, params setParams) (Setting, error) {
	value, err := s.cfg.Set(ctx, params.Key, params.Args)
	if err != nil {
		return Setting{}, settingError("set setting", err)
	}

	return settingOf(&value), nil
}

// settingError turns a settings failure into its wire form: an unknown key or an invalid value
// is the client's mistake, and anything else failed in the instance.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure, or nil.
//
// Returns:
//   - error: a [CodeInvalidParams] error for an unknown key or invalid value, the wrapped
//     failure otherwise, or nil.
func settingError(action string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, settings.ErrUnknownKey), errors.Is(err, settings.ErrInvalidValue):
		return &Error{Message: err.Error(), Code: CodeInvalidParams}
	default:
		return fmt.Errorf("%s: %w", action, err)
	}
}

// settingOf converts a setting's value to its wire form.
//
// Parameters:
//   - value: the value.
//
// Returns:
//   - Setting: the wire form.
func settingOf(value *settings.Value) Setting {
	return Setting{Key: value.Def.Key, Value: value.Text, Default: value.Default}
}

// withParams adapts a call that takes decoded params to a handler.
//
// Parameters:
//   - fn: the call.
//
// Returns:
//   - RawHandler: the handler, which rejects params that do not decode into P.
func withParams[P any](fn func(ctx context.Context, params P) error) RawHandler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var params P

		err := json.Unmarshal(raw, &params)
		if err != nil {
			return nil, &Error{Message: "invalid params", Code: CodeInvalidParams}
		}

		return nil, fn(ctx, params)
	}
}

// withResult adapts a call that takes decoded params and returns a result to a handler.
//
// Parameters:
//   - fn: the call.
//
// Returns:
//   - RawHandler: the handler, which rejects params that do not decode into P.
func withResult[P, R any](fn func(ctx context.Context, params P) (R, error)) RawHandler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var params P

		err := json.Unmarshal(raw, &params)
		if err != nil {
			return nil, &Error{Message: "invalid params", Code: CodeInvalidParams}
		}

		result, err := fn(ctx, params)
		if err != nil {
			return nil, err
		}

		return result, nil
	}
}
