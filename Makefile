export PATH := /usr/local/go/bin:$(HOME)/go/bin:/opt/node24/bin:$(PATH)

.PHONY: gen web build test dev dev-web clean

# Regenerate Go and TS code from proto/.
gen:
	buf lint
	buf generate

# Build the web client into server/hub/webui/dist.
web:
	pnpm --filter @molchuan/web build

# Build the hub with the web client embedded, and the node daemon, into bin/.
build: web
	cd server && go build -tags embedweb -o ../bin/ ./cmd/molchuan
	cd server && go build -o ../bin/ ./cmd/molchuan-node

test:
	cd server && go vet ./... && go test -race ./...
	pnpm --filter @molchuan/web typecheck

# Run the hub on 127.0.0.1:47900 with a local node; pair with `make dev-web`.
dev:
	cd server && go build -o ../bin/ ./cmd/molchuan-node && go run ./cmd/molchuan --node-bin ../bin/molchuan-node

# Vite on 127.0.0.1:5733, proxying the API to the hub.
dev-web:
	pnpm --filter @molchuan/web dev

clean:
	rm -rf bin server/hub/webui/dist
