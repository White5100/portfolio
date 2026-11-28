package config

import (
	"os"
	"strings"
)

// Config is the common configuration for every service. Each service reads only
// the variables it needs; the rest stay empty.
type Config struct {
	Service       string
	Port          string
	DatabaseURL   string
	InternalToken string
	RoutesURL     string
	SimulatorURL  string
	CheckerURL    string
	ReportsURL    string
	MigrationsDir string
	DemoRoutesDir string
	Version       string
	Commit        string
}

func Load(service string) Config {
	upper := strings.ToUpper(service)
	return Config{
		Service:       service,
		Port:          env(upper+"_PORT", defaultPort(service)),
		DatabaseURL:   os.Getenv(upper + "_DATABASE_URL"),
		InternalToken: env("INTERNAL_TOKEN", "dev-internal-token"),
		RoutesURL:     env("ROUTES_URL", "http://127.0.0.1:8091"),
		SimulatorURL:  env("SIMULATOR_URL", "http://127.0.0.1:8092"),
		CheckerURL:    env("CHECKER_URL", "http://127.0.0.1:8093"),
		ReportsURL:    env("REPORTS_URL", "http://127.0.0.1:8094"),
		MigrationsDir: env("MIGRATIONS_DIR", "migrations/"+service),
		DemoRoutesDir: env("DEMO_ROUTES_DIR", "../demo/routes"),
		Version:       env("VERSION", "0.1.0"),
		Commit:        env("COMMIT", "dev"),
	}
}

func (c Config) Addr() string {
	return ":" + c.Port
}

func defaultPort(service string) string {
	switch service {
	case "gateway":
		return "8080"
	case "routes":
		return "8091"
	case "simulator":
		return "8092"
	case "checker":
		return "8093"
	case "reports":
		return "8094"
	default:
		return "8080"
	}
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
