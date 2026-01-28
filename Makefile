APP_NAME := dm-gateway-linux
RELEASE_DIR := dist/release-linux-amd64

# Version metadata (overridable via env)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
VERSION_SAFE := $(shell echo "$(VERSION)" | sed 's/[^A-Za-z0-9._-]/-/g')
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo local)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
DATE_SHORT := $(shell date -u +%Y%m%dT%H%M%SZ)
PACKAGE_SUFFIX := $(VERSION_SAFE)-$(DATE_SHORT)
DIST_TGZ := dist/$(APP_NAME)-amd64-$(PACKAGE_SUFFIX).tgz

LDFLAGS := -s -w \
  -X 'dm-gateway/internal/version.Version=$(VERSION)' \
  -X 'dm-gateway/internal/version.Commit=$(COMMIT)' \
  -X 'dm-gateway/internal/version.Date=$(DATE)'

.PHONY: package build-linux clean version

default: package

version:
	@echo "Version: $(VERSION)"
	@echo "Commit:  $(COMMIT)"
	@echo "Date:    $(DATE)"

build-linux:
	@mkdir -p $(RELEASE_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(RELEASE_DIR)/$(APP_NAME) cmd/gateway/main.go

package: build-linux
	@printf "version=%s\ncommit=%s\ndate=%s\n" "$(VERSION)" "$(COMMIT)" "$(DATE)" > $(RELEASE_DIR)/BUILD_INFO
	# Copy docs and examples
	cp -f API.md DEPLOY.md PRODUCTION.md $(RELEASE_DIR)/ 2>/dev/null || true
	cp -f .env.example $(RELEASE_DIR)/dm-gateway.env.example
	cp -f test_api.sh $(RELEASE_DIR)/
	# Ensure scripts are executable (files already exist in release dir)
	if [ -f $(RELEASE_DIR)/start.sh ]; then chmod +x $(RELEASE_DIR)/start.sh; fi
	if [ -f $(RELEASE_DIR)/analyze.sh ]; then chmod +x $(RELEASE_DIR)/analyze.sh; fi
	chmod +x $(RELEASE_DIR)/test_api.sh $(RELEASE_DIR)/$(APP_NAME) 2>/dev/null || true
	# Create tarball
	tar -C $(RELEASE_DIR) -czf $(DIST_TGZ) .
	@echo "Built package: $(DIST_TGZ)"
	@echo "Package includes:"
	@echo "  - Gateway binary: $(APP_NAME)"
	@echo "  - Documentation and essential scripts"
	@echo "  - Build metadata (BUILD_INFO)"

clean:
	rm -f dist/$(APP_NAME)-amd64-*.tgz
	rm -f $(RELEASE_DIR)/$(APP_NAME)
