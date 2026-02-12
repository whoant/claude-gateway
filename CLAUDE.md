# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a Go-based authentication gateway/proxy for the Claude API. It provides virtual key authentication in front of the Anthropic API, allowing multiple clients to use virtual API keys that are mapped to a single OAuth token on the backend.

## Development Commands

### Setup
1. Copy the environment template:
```bash
cp .env.example .env
```

2. Edit `.env` and set your configuration:
   - `CLAUDE_OAUTH_TOKEN`: Your OAuth token from Anthropic console (required)
   - `VIRTUAL_KEYS`: Comma-separated list of virtual keys (required)
   - `PORT`: Listen port (optional, default: 8080)
   - `UPSTREAM_URL`: Upstream API URL (optional, default: https://api.anthropic.com)

### Running the Application

The application automatically loads `.env` file if present:

```bash
# Loads .env automatically
go run main.go

# Override with environment variables
PORT=9090 go run main.go

# Use only environment variables (no .env file)
CLAUDE_OAUTH_TOKEN=xxx VIRTUAL_KEYS=key1,key2 go run main.go
```

Environment variables always take precedence over `.env` file values.

### Building
```bash
go build -o claude-gateway main.go
```

### Running the Binary
```bash
# With environment file
source .env && ./claude-gateway

# Or with inline environment variables
CLAUDE_OAUTH_TOKEN=xxx VIRTUAL_KEYS=key1,key2 ./claude-gateway
```

### Dependency Management
```bash
# Install/update dependencies
go mod tidy

# Add a new dependency
go get github.com/example/package
```

### Code Formatting
```bash
go fmt ./...
```

## Architecture

### Single-File Design
This is intentionally a simple, single-file application (`main.go`). The entire proxy logic, authentication, and configuration is contained in one file for simplicity and easy deployment.

### Code Organization
Despite being a single file, the code is organized into focused functions:
- `loadConfig()`: Loads and validates environment variables
- `buildValidKeysMap()`: Creates the virtual key lookup map
- `createProxy()`: Configures the reverse proxy with header injection
- `createAuthHandler()`: Wraps the proxy with authentication middleware
- `main()`: Orchestrates startup and serves HTTP

### Request Flow
1. Client sends request with `Authorization: Bearer <virtual-key>`
2. Gateway validates the virtual key against configured list
3. If valid, gateway rewrites the request:
   - Replaces Authorization header with the OAuth token
   - Adds/appends `anthropic-beta: oauth-2025-04-20` header
   - Removes any `X-Api-Key` headers
4. Proxies request to `api.anthropic.com`
5. Returns response to client

### Key Components

**Config struct**: Loaded from environment variables, contains:
- `Port`: Listen port (default 8080)
- `OAuthToken`: The actual Anthropic OAuth token
- `VirtualKeys`: List of allowed virtual keys for clients
- `UpstreamURL`: Upstream API URL (default: https://api.anthropic.com)

**Authentication middleware**: The handler function validates virtual keys before forwarding requests.

**Reverse Proxy**: Uses `httputil.ReverseProxy` with custom `Director` to rewrite headers.

**Logging**: Uses zerolog with console output and debug level for request tracking.

## Security Considerations

### OAuth Token Storage
The OAuth token is loaded from the `CLAUDE_OAUTH_TOKEN` environment variable and should NEVER be committed to the repository.

**Best practices**:
- Store token in `.env` file (already in `.gitignore`)
- Use secrets management in production (AWS Secrets Manager, HashiCorp Vault, etc.)
- Rotate tokens periodically
- Never log the full token value

### Virtual Key Management
Virtual keys control access to the gateway and should be:
- Loaded from `VIRTUAL_KEYS` environment variable (comma-separated)
- Treated as secrets (never committed)
- Rotated when compromised
- Unique and hard to guess (use UUIDs or similar)

### Environment Variables
All sensitive configuration is validated on startup:
- Missing required variables cause immediate failure
- Invalid port ranges are rejected
- Invalid upstream URLs are rejected
- Empty virtual keys are rejected

## Configuration Pattern

The application uses `godotenv` to automatically load `.env` file on startup. Environment variables take precedence over `.env` file values.

All configuration is loaded and validated in the `loadConfig()` function. When adding new configuration options:

1. Add field to the `Config` struct
2. Load from environment variable in `loadConfig()`
3. Validate the value (required/optional, format, range)
4. Append validation errors to the `errs` slice
5. Provide sensible defaults for optional values
6. Log non-sensitive values on startup

Example pattern from `loadConfig()`:
```go
// Optional with default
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

// Required value
oauthToken := os.Getenv("CLAUDE_OAUTH_TOKEN")
if oauthToken == "" {
    errs = append(errs, "CLAUDE_OAUTH_TOKEN environment variable is required")
}
```

The function returns an error with all validation issues collected, allowing users to fix all problems at once rather than one at a time.

## Error Handling

The proxy returns JSON error responses matching Anthropic API format:
```json
{"error": {"message": "...", "type": "..."}}
```

Error types used:
- `authentication_error`: Invalid virtual key (401)
- `proxy_error`: Upstream connection failure (502)

## Logging

All requests are logged with:
- Method, path, remote address
- Duration for completed requests
- Debug logs for header injection
- Errors for upstream failures

Log levels follow zerolog conventions (Debug, Info, Warn, Error, Fatal).
