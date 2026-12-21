//go:build linux

// cache.go: {"timestamp", "data"}; (value, ok) tells a cached null from a miss.
package update

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func ReadCache(path string, ttl, now float64) (data any, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var raw any
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, false
	}
	m, isMap := raw.(map[string]any)
	if !isMap {
		return nil, false
	}
	ts, ok := m["timestamp"].(float64)
	if !ok {
		return nil, false
	}
	if now-ts < ttl {
		d, present := m["data"]
		if !present {
			return nil, false
		}
		return d, true
	}
	return nil, false
}

func WriteCache(path string, data any, now float64) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(map[string]any{"timestamp": now, "data": data})
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
