.PHONY: all web server server-amd64 server-arm64 container container-push mods mod-1.21.1 mod-26.3 release test clean

VERSION ?= $(shell tr -d '[:space:]' < VERSION)
IMAGE ?= ghcr.io/nixigaj/itmc-infra:latest

ROOT := $(CURDIR)
GO := $(shell command -v go 2>/dev/null || echo $(ROOT)/.toolchains/go/bin/go)
GRADLE := $(shell command -v gradle 2>/dev/null || echo $(ROOT)/.toolchains/gradle/bin/gradle)
JDK21 := $(ROOT)/.toolchains/jdk21
JDK25 := $(ROOT)/.toolchains/jdk25

all: web server mods

web:
	cd web && bun install --frozen-lockfile && bun run build

server:
	bash scripts/build-server.sh

server-amd64:
	bash scripts/build-server.sh amd64

server-arm64:
	bash scripts/build-server.sh arm64

container:
	podman build --platform linux/amd64 --build-arg VERSION=$(VERSION) -t $(IMAGE) -f Containerfile .

container-push: container
	gh auth token | podman login ghcr.io -u nixigaj --password-stdin
	podman push $(IMAGE)

test:
	cd server && CGO_ENABLED=1 CC="$(shell command -v musl-gcc 2>/dev/null || echo '$(ROOT)/.toolchains/zig/zig cc -target x86_64-linux-musl')" $(GO) test -v -tags "sqlite_omit_load_extension" ./...

mod-1.21.1:
	mkdir -p dist/mods
	cd mod/mc-1.21.1 && JAVA_HOME=$(JDK25) $(GRADLE) :fabric:build :neoforge:build --no-daemon \
		-Pmod_version=$(VERSION) \
		-Porg.gradle.java.installations.paths=$(JDK21),$(JDK25) \
		-Porg.gradle.java.installations.auto-detect=false
	cp mod/mc-1.21.1/fabric/build/libs/itmc-whitelist-$(VERSION)+mc1.21.1-fabric.jar dist/mods/
	cp mod/mc-1.21.1/neoforge/build/libs/itmc-whitelist-$(VERSION)+mc1.21.1-neoforge.jar dist/mods/

mod-26.3:
	mkdir -p dist/mods
	cd mod/mc-26.3 && JAVA_HOME=$(JDK25) $(GRADLE) :fabric:build :neoforge:build --no-daemon \
		-Pmod_version=$(VERSION) \
		-Porg.gradle.java.installations.paths=$(JDK21),$(JDK25) \
		-Porg.gradle.java.installations.auto-detect=false
	cp mod/mc-26.3/fabric/build/libs/itmc-whitelist-$(VERSION)+mc26.3-fabric.jar dist/mods/
	cp mod/mc-26.3/neoforge/build/libs/itmc-whitelist-$(VERSION)+mc26.3-neoforge.jar dist/mods/

mods: mod-1.21.1 mod-26.3

release:
	@if [ -z "$(V)" ]; then echo "Usage: make release V=0.3.0"; exit 1; fi
	bash scripts/release.sh "$(V)"

clean:
	rm -rf dist
