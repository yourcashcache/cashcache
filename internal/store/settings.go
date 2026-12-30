package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// GetSettingJSON loads a JSON-encoded app setting into a value of type T.
// Returns (zero, false, nil) when the key is missing or blank.
func GetSettingJSON[T any](ctx context.Context, st Store, key string) (T, bool, error) {
	var zero T
	raw, err := st.GetAppSetting(ctx, key)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return zero, false, nil
		}
		return zero, false, err
	}
	if strings.TrimSpace(raw) == "" {
		return zero, false, nil
	}
	var out T
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return zero, false, err
	}
	return out, true, nil
}

// LoadSettingJSON loads a JSON-encoded app setting on top of defaultVal so omitted
// JSON fields retain their default values. Returns (defaultVal, false, nil) when missing or blank.
func LoadSettingJSON[T any](ctx context.Context, st Store, key string, defaultVal T) (T, bool, error) {
	raw, err := st.GetAppSetting(ctx, key)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return defaultVal, false, nil
		}
		return defaultVal, false, err
	}
	if strings.TrimSpace(raw) == "" {
		return defaultVal, false, nil
	}
	out := defaultVal
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return defaultVal, false, err
	}
	return out, true, nil
}

// SetSettingJSON marshals val as JSON and persists it under key in app_settings.
func SetSettingJSON[T any](ctx context.Context, st Store, key string, val T) error {
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return st.SetAppSetting(ctx, key, string(raw))
}
