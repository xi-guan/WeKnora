set shell := ["bash", "-euo", "pipefail", "-c"]
# dev recipes take their ports from APP_PORT / FRONTEND_PORT in .env
set dotenv-load

# match the host arch, overriding any global DOCKER_DEFAULT_PLATFORM.
# override for cross-arch builds: just DOCKER_DEFAULT_PLATFORM=linux/amd64 start
export DOCKER_DEFAULT_PLATFORM := "linux/" + if arch() == "aarch64" { "arm64" } else { "amd64" }

# force the docker-driver builder: a docker-container builder leaves freshly
# built images dangling, so compose silently runs the stale wechatopenai tag
export BUILDX_BUILDER := "default"

# fixed local dev account, created by dev-seed; dev servers bind 0.0.0.0, so the LAN can reach it too
dev_email := env("WEKNORA_DEV_EMAIL", "dev@weknora.local")
dev_password := env("WEKNORA_DEV_PASSWORD", "")  # set it in .env; the fork is public, so no default here

# langfuse (LLM tracing) for `just dev` only; `just start` keeps the docker-network values from .env
langfuse_port := "5177"
langfuse_pk := "pk-lf-weknora-dev"
langfuse_sk := "sk-lf-weknora-dev"

[private]
_default:
    @just --list --unsorted --list-heading '' --list-prefix='- '

# sync fork with upstream (Tencent/WeKnora) and rebase local commits
pull:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "→ fetching upstream"
    git fetch upstream
    echo "→ rebasing local commits onto upstream/main"
    git rebase --autostash upstream/main
    echo "✓ pull complete; publish with: git push --force-with-lease origin main"

# prepare .env and install go/frontend dependencies
setup:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -f .env ]; then
        echo "→ .env already present"
    else
        echo "→ creating .env from .env.example"
        cp .env.example .env
    fi
    echo "→ downloading go modules"
    go mod download
    echo "→ installing frontend dependencies"
    (cd frontend && npm install)
    echo "✓ setup complete"

# dev target: all (default) | infra | app | frontend — all runs everything in this terminal
dev target="all":
    @just _dev-{{target}}

[private]
_dev-all:
    #!/usr/bin/env bash
    set -euo pipefail
    just _dev-infra
    # one of backend/frontend exiting takes the other down, so a dead half never lingers
    trap 'kill 0' EXIT
    just _dev-app &
    app=$!
    # vite answers proxied /api calls with 500 until the backend listens, so start it after
    until curl -sf "http://localhost:${APP_PORT:-8080}/health" >/dev/null; do
        kill -0 "$app" 2>/dev/null || exit 1
        sleep 2
    done
    just _dev-frontend &
    frontend=$!
    just dev-seed || echo "⚠ dev-seed failed; rerun: just dev-seed"
    wait -n "$app" "$frontend"

# create the dev account and log the weknora CLI into it; safe to rerun
dev-seed:
    #!/usr/bin/env bash
    set -euo pipefail
    [ -n "{{dev_password}}" ] || { echo "✗ set WEKNORA_DEV_PASSWORD in .env"; exit 1; }
    api="http://localhost:${APP_PORT:-8080}/api/v1"
    cli=cli/bin/weknora
    [ -x "$cli" ] || make -C cli build
    creds=$(jq -n --arg e "{{dev_email}}" --arg p "{{dev_password}}" '{username: "dev", email: $e, password: $p}')
    # 400 means the account already exists
    code=$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "$creds" "$api/auth/register")
    case "$code" in 201|400) ;; *) echo "✗ register returned HTTP $code"; exit 1 ;; esac
    login=$(curl -sf -H 'Content-Type: application/json' -d "$creds" "$api/auth/login")
    token=$(jq -r .token <<<"$login")
    tenant=$(jq -r .active_tenant.id <<<"$login")
    # the key list returns plaintext, so reuse dev-cli instead of minting a new key per run
    key=$(curl -sf -H "Authorization: Bearer $token" "$api/tenants/$tenant/api-keys" \
        | jq -r 'first(.data[]? | select(.name == "dev-cli") | .api_key) // empty')
    if [ -z "$key" ]; then
        key=$(curl -sf -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
            -d '{"name": "dev-cli", "full_access": true}' "$api/tenants/$tenant/api-keys" | jq -r .data.token)
    fi
    if "$cli" profile list --format json | jq -e '.data[]? | select(.name == "local")' >/dev/null; then
        "$cli" profile use local >/dev/null
    else
        "$cli" profile add local --host "http://localhost:${APP_PORT:-8080}" --use >/dev/null
    fi
    printf '%s' "$key" | "$cli" auth login --with-token >/dev/null
    echo "✓ dev account {{dev_email}} ready; web login at http://localhost:${FRONTEND_PORT:-5173}, CLI profile 'local' logged in"

[private]
_dev-infra:
    #!/usr/bin/env bash
    set -euo pipefail
    [ -n "{{dev_password}}" ] || { echo "✗ set WEKNORA_DEV_PASSWORD in .env"; exit 1; }
    # 9100 (compose default for langfuse minio) is often taken by dart devtools
    export LANGFUSE_WEB_PORT={{langfuse_port}} LANGFUSE_NEXTAUTH_URL=http://localhost:{{langfuse_port}} \
        LANGFUSE_MINIO_S3_PORT=5178 LANGFUSE_MINIO_CONSOLE_PORT=5179 \
        LANGFUSE_S3_MEDIA_UPLOAD_ENDPOINT=http://localhost:5178 \
        LANGFUSE_INIT_ORG_ID=weknora-dev LANGFUSE_INIT_ORG_NAME=weknora-dev \
        LANGFUSE_INIT_PROJECT_ID=weknora-dev LANGFUSE_INIT_PROJECT_NAME=weknora-dev \
        LANGFUSE_INIT_PROJECT_PUBLIC_KEY={{langfuse_pk}} LANGFUSE_INIT_PROJECT_SECRET_KEY={{langfuse_sk}} \
        LANGFUSE_INIT_USER_EMAIL={{dev_email}} LANGFUSE_INIT_USER_NAME=dev LANGFUSE_INIT_USER_PASSWORD={{dev_password}}
    ./scripts/dev.sh start --langfuse --neo4j

# SERVER_PORT overrides server.port in config.yaml via viper AutomaticEnv
# neo4j credentials are the docker-compose defaults; .env / .env.local still override them
# GROUNDING_CHECK_MODEL: span detector on omlx that checks answers against the passages; empty = number check
[private]
_dev-app:
    SERVER_PORT="${APP_PORT:-8080}" LANGFUSE_HOST=http://localhost:{{langfuse_port}} \
        GROUNDING_CHECK_MODEL="${GROUNDING_CHECK_MODEL-lettucedect-v2-qwen-2b}" \
        LANGFUSE_PUBLIC_KEY={{langfuse_pk}} LANGFUSE_SECRET_KEY={{langfuse_sk}} \
        NEO4J_ENABLE=true NEO4J_USERNAME=neo4j NEO4J_PASSWORD=password ./scripts/dev.sh app

[private]
_dev-frontend:
    VITE_DEV_PROXY_TARGET="http://localhost:${APP_PORT:-8080}" ./scripts/dev.sh frontend

# start the full stack via docker compose (--no-pull: build fork code locally,
# never let upstream wechatopenai:latest images shadow local builds)
start:
    ./scripts/build_frontend_dist.sh
    ./scripts/start_all.sh --no-pull

# stop the full stack
stop:
    ./scripts/start_all.sh --stop
