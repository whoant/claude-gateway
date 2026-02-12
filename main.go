package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
)

type Config struct {
	Port        int
	OAuthToken  string
	VirtualKeys []string
	UpstreamURL string
}

// loadConfig loads and validates configuration from environment variables
func loadConfig() (*Config, error) {
	var errs []string

	// Port (default: 8080)
	port := 8080
	if portStr := os.Getenv("PORT"); portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err != nil {
			errs = append(errs, "PORT must be a valid integer")
		} else if p < 1 || p > 65535 {
			errs = append(errs, "PORT must be between 1 and 65535")
		} else {
			port = p
		}
	}

	// OAuth Token (required)
	oauthToken := os.Getenv("CLAUDE_OAUTH_TOKEN")
	if oauthToken == "" {
		errs = append(errs, "CLAUDE_OAUTH_TOKEN environment variable is required")
	}

	// Virtual Keys (required, comma-separated)
	virtualKeysStr := os.Getenv("VIRTUAL_KEYS")
	if virtualKeysStr == "" {
		errs = append(errs, "VIRTUAL_KEYS environment variable is required (comma-separated list)")
	}
	virtualKeys := strings.Split(virtualKeysStr, ",")
	for i, key := range virtualKeys {
		virtualKeys[i] = strings.TrimSpace(key)
		if virtualKeys[i] == "" {
			errs = append(errs, "VIRTUAL_KEYS contains empty key")
			break
		}
	}

	// Upstream URL (default: https://api.anthropic.com)
	upstreamURL := os.Getenv("UPSTREAM_URL")
	if upstreamURL == "" {
		upstreamURL = "https://api.anthropic.com"
	}
	if _, err := url.Parse(upstreamURL); err != nil {
		errs = append(errs, fmt.Sprintf("UPSTREAM_URL is invalid: %v", err))
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("configuration errors:\n  - %s", strings.Join(errs, "\n  - "))
	}

	return &Config{
		Port:        port,
		OAuthToken:  oauthToken,
		VirtualKeys: virtualKeys,
		UpstreamURL: upstreamURL,
	}, nil
}

func main() {
	log := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.DateTime}).
		With().Timestamp().Logger().Level(zerolog.DebugLevel)

	// Load .env file if it exists (optional, doesn't override existing env vars)
	if err := godotenv.Load(); err != nil {
		log.Debug().Msg(".env file not found, using environment variables only")
	} else {
		log.Debug().Msg("loaded configuration from .env file")
	}

	// Load and validate configuration
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal().Msg(err.Error())
	}

	upstream, err := url.Parse(cfg.UpstreamURL)
	if err != nil {
		log.Fatal().Err(err).Msg("invalid upstream URL")
	}

	// Build valid keys map
	validKeys := buildValidKeysMap(cfg.VirtualKeys)

	log.Info().
		Int("port", cfg.Port).
		Int("virtual_keys", len(validKeys)).
		Str("upstream", cfg.UpstreamURL).
		Msg("starting claude gateway")

	// Create proxy
	proxy := createProxy(upstream, cfg.OAuthToken, log)

	// Create handler with authentication
	handler := createAuthHandler(validKeys, proxy, log)

	// Start server
	addr := fmt.Sprintf(":%d", cfg.Port)
	log.Info().Str("addr", addr).Msg("listening")
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal().Err(err).Msg("server error")
	}
}

// buildValidKeysMap creates a map of valid virtual keys for O(1) lookup
func buildValidKeysMap(keys []string) map[string]bool {
	validKeys := make(map[string]bool, len(keys))
	for _, k := range keys {
		validKeys[k] = true
	}
	return validKeys
}

// createProxy creates a reverse proxy with OAuth token injection
func createProxy(upstream *url.URL, oauthToken string, log zerolog.Logger) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = upstream.Scheme
			req.URL.Host = upstream.Host
			req.Host = upstream.Host

			// Inject OAuth token
			req.Header.Set("Authorization", "Bearer "+oauthToken)
			req.Header.Del("X-Api-Key")

			// Add or append anthropic-beta header
			if exist := req.Header.Get("anthropic-beta"); exist != "" {
				req.Header.Set("anthropic-beta", exist+",oauth-2025-04-20")
			} else {
				req.Header.Set("anthropic-beta", "oauth-2025-04-20")
			}

			log.Debug().
				Str("method", req.Method).
				Str("path", req.URL.Path).
				Str("anthropic-beta", req.Header.Get("anthropic-beta")).
				Msg("injected oauth headers")
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Error().
				Err(err).
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Msg("upstream error")
			http.Error(w, `{"error":{"message":"upstream error","type":"proxy_error"}}`, http.StatusBadGateway)
		},
	}
}

// createAuthHandler creates an HTTP handler with virtual key authentication
func createAuthHandler(validKeys map[string]bool, proxy *httputil.ReverseProxy, log zerolog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Extract virtual key from Authorization header
		var virtualKey string
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			virtualKey = strings.TrimPrefix(auth, "Bearer ")
		}

		// Validate virtual key
		if !validKeys[virtualKey] {
			log.Warn().
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Str("remote", r.RemoteAddr).
				Msg("rejected — invalid virtual key")
			http.Error(w, `{"error":{"message":"invalid virtual key","type":"authentication_error"}}`, http.StatusUnauthorized)
			return
		}

		log.Info().
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Msg("forwarding")

		// Forward to upstream
		proxy.ServeHTTP(w, r)

		log.Info().
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Dur("duration", time.Since(start)).
			Msg("completed")
	})
}
