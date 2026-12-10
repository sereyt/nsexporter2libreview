GO ?= go
CGO_ENABLED ?= 0
APPNAME = nsexport
VERSION := $(shell cat version.txt)
MOD_NAME := $(shell $(GO) list -m)
IMAGE_NAME = sereyt/$(APPNAME)
IMAGE_TAG = ${VERSION}
LDFLAGS := -X $(MOD_NAME)/internal/version.version=$(VERSION) -X main.app=$(APPNAME)
BUILD_DIR := build
GOBUILD := CGO_ENABLED=$(CGO_ENABLED) $(GO) build -ldflags "$(LDFLAGS)"

.PHONY: build-dir
build-dir:
	@mkdir -p $(BUILD_DIR)

.PHONY: build
build: build-dir
	$(GOBUILD) -o $(BUILD_DIR)/$(APPNAME) .

# Windows: amd64 (default), arm64 and 386.
.PHONY: build-win build-windows build-windows-amd64 build-windows-arm64 build-windows-386
build-win: build-windows

build-windows: build-windows-amd64 build-windows-arm64 build-windows-386

build-windows-amd64: build-dir
	GOOS=windows GOARCH=amd64 $(GOBUILD) -o $(BUILD_DIR)/$(APPNAME)-windows-amd64.exe .
	@cp $(BUILD_DIR)/$(APPNAME)-windows-amd64.exe $(BUILD_DIR)/$(APPNAME).exe

build-windows-arm64: build-dir
	GOOS=windows GOARCH=arm64 $(GOBUILD) -o $(BUILD_DIR)/$(APPNAME)-windows-arm64.exe .

build-windows-386: build-dir
	GOOS=windows GOARCH=386 $(GOBUILD) -o $(BUILD_DIR)/$(APPNAME)-windows-386.exe .

# ARM: linux/arm (v7) and linux/arm64.
.PHONY: build-arm build-armv7 build-arm64 build-linux-arm build-linux-armv7 build-linux-arm64
build-arm: build-linux-armv7 build-linux-arm64

build-armv7: build-linux-armv7
build-arm64: build-linux-arm64
build-linux-arm: build-linux-armv7

build-linux-armv7: build-dir
	GOOS=linux GOARCH=arm GOARM=7 $(GOBUILD) -o $(BUILD_DIR)/$(APPNAME)-linux-armv7 .
	@cp $(BUILD_DIR)/$(APPNAME)-linux-armv7 $(BUILD_DIR)/$(APPNAME)-arm

build-linux-arm64: build-dir
	GOOS=linux GOARCH=arm64 $(GOBUILD) -o $(BUILD_DIR)/$(APPNAME)-linux-arm64 .

.PHONY: all
all: build build-win build-arm

.PHONY: build-image
build-image:
	docker build -t ${IMAGE_NAME}:${IMAGE_TAG} .
	docker tag ${IMAGE_NAME}:${IMAGE_TAG} ${IMAGE_NAME}:latest

.PHONY: docker
docker: build-image push-image

.PHONY: push-image
push-image:
	docker push ${IMAGE_NAME}:${IMAGE_TAG}
	docker push ${IMAGE_NAME}:latest

.PHONY: tag
tag:
	git tag -a v${IMAGE_TAG} -m "release ${IMAGE_TAG}"
	git push origin v${IMAGE_TAG}
