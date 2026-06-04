package configs

import (
	"encoding/json"
	"fmt"
	"os"
	"shirazMetro/internal/models"

	"github.com/joho/godotenv"
)

var MetroSchedules models.MetroSchedules

var LineOneStations models.RichStationsList
var LineTwoStations models.RichStationsList

// Lines metadata
var MetroLines models.MetroLinesList

// Fares
var MetroFares models.FareList

// Network info
var MetroNetworkInfo models.NetworkInfoWrapper


func LoadSchedule() error {
	const configPath = "internal/configs/metroSchedule.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &MetroSchedules); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}

func LoadLineOneStations() error {
	const configPath = "internal/configs/lineOneStations.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &LineOneStations); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}

func LoadLineTwoStations() error {
	const configPath = "internal/configs/lineTwoStations.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &LineTwoStations); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}

func LoadLines() error {
	const configPath = "internal/configs/lines.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &MetroLines); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}

func LoadFares() error {
	const configPath = "internal/configs/fares.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &MetroFares); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}

func LoadNetworkInfo() error {
	const configPath = "internal/configs/networkInfo.json"

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", configPath, err)
	}

	if err := json.Unmarshal(data, &MetroNetworkInfo); err != nil {
		return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
	}

	return nil
}


type EnvConfig struct {
	APIBaseURL string
	RedisURL   string
	Port       string
}

var Env EnvConfig

func LoadEnv() error {
	_ = godotenv.Load()

	Env = EnvConfig{
		APIBaseURL: getEnv("OSM_URL", ""),
		RedisURL:   getEnv("REDIS_URL", ""),
		Port:       getEnv("PORT", "8080"),
	}

	if Env.APIBaseURL == "" {
		return fmt.Errorf("API_BASE_URL is required")
	}

	return nil
}

func getEnv(key, defaultVal string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return defaultVal
}
