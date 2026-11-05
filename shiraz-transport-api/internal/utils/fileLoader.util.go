package utils

import (
	"encoding/json"
	"fmt"
	"io/fs"
)

// FSLoader reads a JSON file from an fs.FS — an embed.FS in production — and
// unmarshals it into target.
func FSLoader(fsys fs.FS, configPath string, target any) error {
	data, err := fs.ReadFile(fsys, configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}
	return UnmarshalJSON(configPath, data, target)
}

// UnmarshalJSON decodes data into target, tagging the error with the source name.
func UnmarshalJSON(name string, data []byte, target any) error {
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", name, err)
	}
	return nil
}
