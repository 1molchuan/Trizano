export PATH := /usr/local/go/bin:$(HOME)/go/bin:/opt/node24/bin:$(PATH)

.PHONY: gen web native-web native-embeds dist plugins plugins-release build hub-release release test dev dev-web desktop-go android android-test clean

# Regenerate Go and TS code from proto/.
gen:
	buf lint
	buf generate

# Build the web client into server/hub/webui/dist.
web:
	pnpm --filter @trizano/web build

# Add the native client's browser build, which the hub serves at /native/,
# after web, whose build empties the directory. Its WebAssembly goes in
# compressed only: the hub sends it in brotli to a client taking it, in gzip
# to one taking gzip, and unzips it for one taking neither. The best brotli
# takes minutes; BROTLI_QUALITY=9 takes seconds, and makes it a sixth larger.
BROTLI_QUALITY ?= 11

native-web: web
	native/web/build.sh
	mkdir -p server/hub/webui/dist/native/vendor
	cp -r native/web/dist/index.html native/web/dist/wasm_exec.js native/web/dist/xterm native/web/dist/fonts native/web/dist/embed server/hub/webui/dist/native/
	gzip -9n < native/web/dist/vendor/mermaid.min.js > server/hub/webui/dist/native/vendor/mermaid.min.js.gz
	gzip -9n < native/web/dist/vendor/tex-svg.js > server/hub/webui/dist/native/vendor/tex-svg.js.gz
	gzip -9n < native/web/dist/app.wasm > server/hub/webui/dist/native/app.wasm.gz
	go run -C native/web/brotli . -q $(BROTLI_QUALITY) < native/web/dist/app.wasm > server/hub/webui/dist/native/app.wasm.br

# Put in place what the desktop program embeds and the repository leaves out
# (mermaid, the Word page's libraries), without building the browser client;
# native-web does it too.
native-embeds:
	native/web/prepare-embeds.sh

VERSION ?= $(shell \
	if tag=$$(git describe --tags --match 'v*' --exact-match 2>/dev/null); then \
		printf '%s' "$${tag#v}"; \
	elif tag=$$(git describe --tags --match 'v*' --abbrev=0 2>/dev/null); then \
		printf '%s-dev' "$${tag#v}"; \
	else \
		printf '0.0.0-dev'; \
	fi)
LDFLAGS = -X github.com/1molchuan/trizano/server/internal/version.Version=$(VERSION)

# Build the node program for one platform into bin/dist, where the hub finds
# the programs it installs on ssh nodes.
node-dist = cd server && CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) go build -trimpath -ldflags '$(LDFLAGS)' -o ../bin/dist/trizano-h3_$(1)_$(2)$(if $(filter windows,$(1)),.exe) ./cmd/trizano-h3

PLUGINS := $(notdir $(wildcard server/cmd/trizano-notify-*))

# Build notification channel plugins for one platform into bin/plugins-release/.
plugins-dist = cd server && for p in $(PLUGINS); do \
	CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) go build -trimpath -ldflags '$(LDFLAGS)' -o ../bin/plugins-release/$${p}_$(1)_$(2)$(if $(filter windows,$(1)),.exe) ./cmd/$$p || exit 1; \
done

dist:
	$(call node-dist,linux,amd64)
	$(call node-dist,linux,arm64)
	$(call node-dist,darwin,amd64)
	$(call node-dist,darwin,arm64)
	$(call node-dist,windows,amd64)
	$(call node-dist,windows,arm64)

# Build notification channel plugins for this machine into bin/plugins/.
plugins:
	mkdir -p bin/plugins
	cd server && go build -ldflags '$(LDFLAGS)' -o ../bin/plugins/ $(addprefix ./cmd/,$(PLUGINS))

# Build notification channel plugins for all release platforms into
# bin/plugins-release/; they are published as their own GitHub Release, tagged
# notify-v<version>, from which the hub downloads them.
plugins-release:
	rm -rf bin/plugins-release && mkdir -p bin/plugins-release
	$(call plugins-dist,linux,amd64)
	$(call plugins-dist,linux,arm64)
	$(call plugins-dist,darwin,amd64)
	$(call plugins-dist,darwin,arm64)
	$(call plugins-dist,windows,amd64)

# Build into bin/: the hub with the web clients embedded, the node program for
# this machine, the node programs for ssh nodes, and the notification plugins.
build: native-web dist plugins
	cd server && go build -tags embedweb -ldflags '$(LDFLAGS)' -o ../bin/ ./cmd/trizano-carbon
	cd server && go build -ldflags '$(LDFLAGS)' -o ../bin/ ./cmd/trizano-h3

# One archive per hub platform, holding the hub with the web client, this
# machine's node program and the node programs for ssh nodes.
hub-archive = rm -rf bin/pkg/trizano_$(1)_$(2) && mkdir -p bin/pkg/trizano_$(1)_$(2) \
	&& cd server && CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) go build -trimpath -tags embedweb -ldflags '$(LDFLAGS)' -o ../bin/pkg/trizano_$(1)_$(2)/ ./cmd/trizano-carbon ./cmd/trizano-h3 \
	&& cd .. && cp -r bin/dist bin/pkg/trizano_$(1)_$(2)/dist \
	&& tar -C bin/pkg -czf bin/release/trizano_$(VERSION)_$(1)_$(2).tar.gz trizano_$(1)_$(2)

# Hub archives for macOS and Linux, standalone node binaries, and setup scripts
# in bin/release; the release workflow attaches them to the GitHub Release.
hub-release: native-web dist
	rm -rf bin/release && mkdir -p bin/release
	$(call hub-archive,linux,amd64)
	$(call hub-archive,linux,arm64)
	$(call hub-archive,darwin,arm64)
	$(call hub-archive,darwin,amd64)
	cp bin/dist/trizano-h3_* bin/release/
	cp scripts/setup.sh scripts/setup.ps1 bin/release/

# The hub archives and the Android app in bin/release, and the notification
# plugins in bin/plugins-release, each with its own SHA256SUMS.
release: hub-release plugins-release android
	cp android/app/build/outputs/apk/release/app-release.apk bin/release/trizano_$(VERSION)_android.apk
	cd bin/release && rm -f SHA256SUMS && LC_ALL=C sha256sum -- * > SHA256SUMS
	cd bin/plugins-release && rm -f SHA256SUMS && LC_ALL=C sha256sum -- * > SHA256SUMS

test:
	cd server && go vet ./... && GOOS=windows go vet ./... && TRIZANO_TEST_SSHD=1 go test -race ./...
	pnpm --filter @trizano/web typecheck

# Run the hub on 127.0.0.1:47900 with a local node; pair with `make dev-web`,
# whose origin may use passkeys too.
dev: dist plugins
	cd server && go build -o ../bin/ ./cmd/trizano-h3 && go run ./cmd/trizano-carbon --node-bin ../bin/trizano-h3 --node-dist ../bin/dist --notify-plugins ../bin/plugins --origin http://localhost:5733

# Vite on 127.0.0.1:5733, proxying the API to the hub.
dev-web:
	pnpm --filter @trizano/web dev

# Build the MyGo desktop app with the bundled node binaries. Its in-process
# hub embeds both web clients, as hub-release does, hence native-web. Set
# DESKTOP_PLATFORM (e.g. linux/amd64,windows/amd64) to cross-build.
desktop-go: native-web
	./desktop-go/scripts/build.sh $(if $(DESKTOP_PLATFORM),-platform $(DESKTOP_PLATFORM))

# The Android client, shrunk like a release; needs ANDROID_HOME or
# android/local.properties.
android:
	cd android && ./gradlew :app:assembleRelease

# Drives the hub that `make build` made from the Android client's code.
android-test: build
	cd android && ./gradlew :app:testDebugUnitTest

clean:
	rm -rf bin server/hub/webui/dist desktop-go/build desktop-go/resources
