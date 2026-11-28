export PATH := /usr/local/go/bin:$(HOME)/go/bin:/opt/node24/bin:$(PATH)

.PHONY: gen web dist build test dev dev-web android android-test clean

# Regenerate Go and TS code from proto/.
gen:
	buf lint
	buf generate

# Build the web client into server/hub/webui/dist.
web:
	pnpm --filter @molchuan/web build

# Build the node program for one platform into bin/dist, where the hub finds
# the programs it installs on ssh nodes.
node-dist = cd server && CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) go build -trimpath -o ../bin/dist/molchuan-node_$(1)_$(2) ./cmd/molchuan-node

dist:
	$(call node-dist,linux,amd64)
	$(call node-dist,linux,arm64)
	$(call node-dist,darwin,amd64)
	$(call node-dist,darwin,arm64)

# Build into bin/: the hub with the web client embedded, the node program for
# this machine, and the node programs for ssh nodes.
build: web dist
	cd server && go build -tags embedweb -o ../bin/ ./cmd/molchuan
	cd server && go build -o ../bin/ ./cmd/molchuan-node

test:
	cd server && go vet ./... && MOLCHUAN_TEST_SSHD=1 go test -race ./...
	pnpm --filter @molchuan/web typecheck

# Run the hub on 127.0.0.1:47900 with a local node; pair with `make dev-web`,
# whose origin may use passkeys too.
dev: dist
	cd server && go build -o ../bin/ ./cmd/molchuan-node && go run ./cmd/molchuan --node-bin ../bin/molchuan-node --node-dist ../bin/dist --origin http://localhost:5733

# Vite on 127.0.0.1:5733, proxying the API to the hub.
dev-web:
	pnpm --filter @molchuan/web dev

# The Android client, shrunk like a release; needs ANDROID_HOME or
# android/local.properties.
android:
	cd android && ./gradlew :app:assembleRelease

# Drives the hub that `make build` made from the Android client's code.
android-test: build
	cd android && ./gradlew :app:testDebugUnitTest

clean:
	rm -rf bin server/hub/webui/dist
