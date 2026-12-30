package platform

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Host              string
	Port              int
	DataDir           string
	DatabaseURL       string
	AccessPIN         string
	OllamaURL         string
	StaticDir         string
	MaxWorkers        int
	IndexMaxFileBytes int64
	LogLevel          string
}

func LoadConfig() Config {
	host := getenv("AXIOM_HOST", "127.0.0.1")
	port := getenvInt("AXIOM_PORT", 8787)
	dataDir := getenv("AXIOM_DATA_DIR", "./data")
	absData, err := filepath.Abs(dataDir)
	if err == nil {
		dataDir = absData
	}

	return Config{
		Host:              host,
		Port:              port,
		DataDir:           dataDir,
		DatabaseURL:       strings.TrimSpace(os.Getenv("AXIOM_DATABASE_URL")),
		AccessPIN:         strings.TrimSpace(os.Getenv("AXIOM_ACCESS_PIN")),
		OllamaURL:         getenv("AXIOM_OLLAMA_URL", "http://127.0.0.1:11434"),
		StaticDir:         strings.TrimSpace(os.Getenv("AXIOM_STATIC_DIR")),
		MaxWorkers:        max(1, min(getenvInt("AXIOM_MAX_WORKERS", 2), 4)),
		IndexMaxFileBytes: int64(getenvInt("AXIOM_INDEX_MAX_FILE_BYTES", 1048576)),
		LogLevel:          getenv("AXIOM_LOG_LEVEL", "info"),
	}
}

func (c Config) Addr() string {
	return c.Host + ":" + strconv.Itoa(c.Port)
}

func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "axiom.db")
}

func getenv(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func getenvInt(k string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
