// Package config xizmat sozlamalarini muhit o'zgaruvchilaridan o'qiydi.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL     string
	HTTPAddr        string
	DataDir         string
	AllowedOrigins  []string
	ShutdownTimeout time.Duration
	LogLevel        string
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL:     env("INDEX_DATABASE_URL", "postgres://index@localhost:5433/index?sslmode=disable"),
		HTTPAddr:        env("INDEX_HTTP_ADDR", ":8080"),
		DataDir:         env("INDEX_DATA_DIR", "data"),
		AllowedOrigins:  splitList(env("INDEX_ALLOWED_ORIGINS", "http://localhost:3000")),
		ShutdownTimeout: 15 * time.Second,
		LogLevel:        env("INDEX_LOG_LEVEL", "info"),
	}
	if v := os.Getenv("INDEX_SHUTDOWN_TIMEOUT_SEC"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return c, fmt.Errorf("INDEX_SHUTDOWN_TIMEOUT_SEC: musbat butun son kutilgan, %q berildi", v)
		}
		c.ShutdownTimeout = time.Duration(n) * time.Second
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
