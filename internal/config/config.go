package config

import (
	"os"
	"strings"
)

type Config struct {
	DataDir 	  string
	AdminToken    string
	SessionSecret string
	CookieSecure  bool
	WebAddr       string
	AdminAddr     string
	OwnerUser     string
	OwnerPassword string
}

func Load() Config {
	return Config{
		DataDir:       env("BLOG_DATA_DIR", "/data"),
		AdminToken:    os.Getenv("BLOG_ADMIN_TOKEN"),
		SessionSecret: os.Getenv("BLOG_SESSION_SECRET"),
		CookieSecure:  strings.ToLower(env("BLOG_COOKIE_SECURE", "true")) != "false",
		WebAddr:       env("BLOG_WEB_ADDR", ":8080"),
		AdminAddr:     env("BLOG_ADMIN_ADDR", ":8081"),
		OwnerUser:     os.Getenv("BLOG_OWNER_USER"),
		OwnerPassword: os.Getenv("BLOG_OWNER_PASSWORD"),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}