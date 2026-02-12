# claude-gateway

Lightweight gateway that lets you share a single Claude API subscription across multiple clients using virtual keys.

claude-gateway receives requests with a virtual key, validates it, and forwards to Anthropic injecting the real OAuth token from the subscription.

## Setup

### 1. Get the OAuth token

```bash
claude setup-token
```

Copy the generated token (format `sk-ant-oat01-...`) into `.env`.

> **Note:** the token lasts ~1 year. When it expires, run `claude setup-token` again and update `.env`.

### 2. Configure

**Using .env file (recommended for local development):**

```bash
# .env
CLAUDE_OAUTH_TOKEN=sk-ant-oat01-YOUR-TOKEN-HERE
VIRTUAL_KEYS=sk-proxy-key-1,sk-proxy-key-2,sk-proxy-key-3
PORT=8080
```

**Or environment variables directly (recommended for production):**

```bash
export CLAUDE_OAUTH_TOKEN=sk-ant-oat01-YOUR-TOKEN-HERE
export VIRTUAL_KEYS=sk-proxy-key-1,sk-proxy-key-2,sk-proxy-key-3
export PORT=8080
```

Each virtual key is a credential that a client uses to authenticate with the gateway.

> **Note:** Environment variables always take precedence over `.env` file. This makes it easy to override settings in different environments.

### 3. Run

**From source:**

```bash
go build -o claude-gateway .
./claude-gateway
```

**Docker:**

```bash
docker run -d \
  -p 8080:8080 \
  -e CLAUDE_OAUTH_TOKEN=sk-ant-oat01-YOUR-TOKEN-HERE \
  -e VIRTUAL_KEYS=sk-proxy-key-1,sk-proxy-key-2 \
  yourname/claude-gateway
```

**Docker Compose:**

```yaml
services:
  claude-gateway:
    build: .
    ports:
      - "8080:8080"
    environment:
      CLAUDE_OAUTH_TOKEN: sk-ant-oat01-YOUR-TOKEN-HERE
      VIRTUAL_KEYS: sk-proxy-key-1,sk-proxy-key-2
```

### 4. Use the gateway

**From curl or any HTTP client:**

```bash
curl http://localhost:8080/v1/messages \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer sk-proxy-key-1" \
  -H "anthropic-version: 2023-06-01" \
  -d '{
    "model": "claude-sonnet-4-5-20250929",
    "max_tokens": 1024,
    "messages": [{"role": "user", "content": "Hello!"}]
  }'
```

**From Python SDK:**

```python
from anthropic import Anthropic

client = Anthropic(
    base_url="http://localhost:8080",
    api_key="sk-proxy-key-1"  # Your virtual key
)

message = client.messages.create(
    model="claude-sonnet-4-5-20250929",
    max_tokens=1024,
    messages=[{"role": "user", "content": "Hello!"}]
)
```

**From Claude Code:**

```bash
ANTHROPIC_BASE_URL=http://localhost:8080 \
ANTHROPIC_AUTH_TOKEN=sk-proxy-key-1 \
claude
```

- `Authorization` header contains the virtual key
- claude-gateway validates it, swaps it for the real OAuth token, and forwards to Anthropic

For multiple clients, use different virtual keys (`sk-proxy-key-2`, etc.).

## Configuration Options

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `CLAUDE_OAUTH_TOKEN` | Yes | - | Your Anthropic OAuth token from `claude setup-token` |
| `VIRTUAL_KEYS` | Yes | - | Comma-separated list of virtual keys for clients |
| `PORT` | No | `8080` | Port to listen on |
| `UPSTREAM_URL` | No | `https://api.anthropic.com` | Upstream API URL (useful for testing) |

**Validation:**
- Missing required variables cause startup failure with clear error messages
- Invalid port numbers (< 1 or > 65535) are rejected
- Empty virtual keys are rejected

## Flow

### Request Flow (Multi-Client Support)
```
curl / Python SDK /             claude-gateway                  Anthropic API
Claude Code / Any Client
      │                            │                                │
      │  Authorization: Bearer     │                                │
      │  sk-proxy-key-1            │                                │
      ├───────────────────────────►│                                │
      │                            │  1. Extract virtual key        │
      │                            │                                │
      │                            │  2. Validate against map       │
      │                            │     (O(1) lookup)              │
      │                            │                                │
      │   ✗ 401 Unauthorized       │  3a. If invalid:               │
      │◄───────────────────────────┤      - Return JSON error       │
      │   + Warning log            │      - Log warning             │
      │                            │                                │
      │                            │  3b. If valid:                 │
      │                            │      - Swap to OAuth token     │
      │                            │      - Delete X-Api-Key        │
      │                            │      - Add/append              │
      │                            │        anthropic-beta header   │
      │                            │                                │
      │                            │  Authorization: Bearer         │
      │                            │  sk-ant-oat01-...              │
      │                            │  anthropic-beta: oauth-2025... │
      │                            ├───────────────────────────────►│
      │                            │                                │
      │                            │  4. Proxy response             │
      │                            │◄───────────────────────────────┤
      │  Response (with streaming) │     (supports streaming)       │
      │◄───────────────────────────┤                                │
      │                            │  5. Log completion + duration  │
```

### Key Differentiators
- **Flexible Config**: Env vars + `.env` file with precedence rules
- **Startup Validation**: All config validated before serving traffic
- **Universal Client Support**: Works with any HTTP client/SDK/CLI
- **Performance**: O(1) virtual key validation
- **Observability**: Structured logging at debug/info/warn/error levels
