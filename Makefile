GO ?= go
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin

.PHONY: help install
help:
	@printf '%s\n' 'make install  Build and install kubenav (default: ~/.local/bin)'
	@printf '%s\n' 'make tools | tools-check  Install or check pinned security scanners in .tools/bin'
	@printf '%s\n' 'make check | test | race | e2e | coverage | benchmark | security | verify | report'

.PHONY: tools tools-check
tools tools-check:
	@GO="$(GO)" python3 -B tests/security.py $@

security: export PATH := $(CURDIR)/.tools/bin:$(PATH)

.PHONY: check-io
check verify: check-io
check-io:
	@$(GO) test -mod=readonly -count=1 ./tests/_checkio

.PHONY: check test race e2e coverage benchmark security verify report
check test race e2e coverage benchmark security verify report:
	@GO="$(GO)" python3 -B tests/quality.py $@

install:
	@set -eu; \
	dir="$(BINDIR)"; \
	target="$$dir/kubenav"; \
	mkdir -p "$$dir"; \
	if [ -L "$$target" ] || { [ -e "$$target" ] && [ ! -f "$$target" ]; }; then \
		printf 'Cannot replace non-regular install target: %s\n' "$$target" >&2; \
		exit 1; \
	fi; \
	tmp=$$(mktemp "$$dir/.kubenav.XXXXXXXX"); \
	trap 'rm -f "$$tmp"' 0; \
	trap 'exit 1' HUP INT TERM; \
	GO111MODULE=on CGO_ENABLED=0 "$(GO)" build -mod=readonly -o "$$tmp" ./cmd/kubenav; \
	chmod 0755 "$$tmp"; \
	mv -f "$$tmp" "$$target"; \
	printf 'Installed %s\n' "$$target"
