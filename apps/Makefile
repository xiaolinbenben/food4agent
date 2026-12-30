.PHONY: install web-install admin-install web-dev admin-dev server-dev web-build admin-build server-build linux-build test build deploy agents-build agents-linux deploy-agents

install: web-install admin-install

web-install:
	cd web && pnpm install --frozen-lockfile

admin-install:
	cd admin && pnpm install --frozen-lockfile

web-dev:
	cd web && pnpm run dev

admin-dev:
	cd admin && pnpm run dev

server-dev:
	@set -eu; cd server; \
	if [ -f ../.env ]; then \
		set -a; . ../.env; set +a; \
	elif [ -z "$${ENCRYPTION_KEY+x}$${SQLITE_PATH+x}" ]; then \
		umask 077; mkdir -p data-local; \
		if [ ! -f data-local/key ]; then \
			test ! -e data-local/app.db || { echo "本地开发库缺少原密钥" >&2; exit 1; }; \
			(set -C; openssl rand -hex 32 > data-local/key); \
		fi; \
		ENCRYPTION_KEY=$$(cat data-local/key); \
		export ENCRYPTION_KEY SQLITE_PATH=data-local/app.db; \
		echo "使用独立本地开发库 server/$$SQLITE_PATH"; \
	fi; \
	exec go run ./cmd/server

web-build:
	cd web && pnpm run typecheck && pnpm run build

admin-build:
	cd admin && pnpm run typecheck && pnpm run build

server-build:
	cd server && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/server ./cmd/server

linux-build: web-build admin-build
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=$${GOARCH:-amd64} go build -trimpath -ldflags="-s -w" -o bin/food4agent-linux-$${GOARCH:-amd64} ./cmd/server

agents-build:
	cd agents && CGO_ENABLED=0 go build -trimpath -o bin/agents ./cmd/agents

agents-linux:
	cd agents && CGO_ENABLED=0 GOOS=linux GOARCH=$${GOARCH:-amd64} go build -trimpath -ldflags="-s -w" -o bin/agents-linux-$${GOARCH:-amd64} ./cmd/agents

test:
	cd server && go test ./...
	cd agents && go test ./...

build: web-build admin-build server-build agents-build

deploy:
	@test -n "$(HOST)" || { echo "用法: make deploy HOST=user@host"; exit 1; }
	../scripts/deploy.sh "$(HOST)"

deploy-agents:
	@test -n "$(HOST)" || { echo "用法: make deploy-agents HOST=user@host"; exit 1; }
	../scripts/deploy.sh "$(HOST)" agents
