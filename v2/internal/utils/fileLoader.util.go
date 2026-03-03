package utils

import (
	"encoding/json"
	"fmt"
	"os"
)

func FileLoader (configPath string, configType any) error {

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &configType); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}
	return  nil
}