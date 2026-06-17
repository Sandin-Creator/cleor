# Cleor — Go blueprint annotator
#
# Prerequisites: tesseract (fin+eng), pdftoppm, OpenCV for gocv
# First-time OpenCV setup (if go build fails on gocv):
#   make setup-opencv

GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24.7.linux-amd64/bin/go)
GOCV_VER := v0.25.0
GOMODCACHE ?= $(shell $(GO) env GOMODCACHE 2>/dev/null)

BIN_DIR := bin
export CGO_ENABLED=1

.PHONY: all build setup-opencv test clean validate

all: build

build: $(BIN_DIR)/cleor-annotate $(BIN_DIR)/cleor-segment $(BIN_DIR)/cleor-count $(BIN_DIR)/cleor-validate $(BIN_DIR)/cleor-review $(BIN_DIR)/cleor-export-dataset

$(BIN_DIR)/cleor-annotate: $(shell find cmd/cleor-annotate internal pkg -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $@ ./cmd/cleor-annotate/

$(BIN_DIR)/cleor-segment: $(shell find cmd/cleor-segment internal pkg -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $@ ./cmd/cleor-segment/

$(BIN_DIR)/cleor-count: $(shell find cmd/cleor-count internal pkg -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $@ ./cmd/cleor-count/

$(BIN_DIR)/cleor-validate: $(shell find cmd/cleor-validate -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $@ ./cmd/cleor-validate/

$(BIN_DIR)/cleor-review: $(shell find cmd/cleor-review internal/project pkg -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $@ ./cmd/cleor-review/

$(BIN_DIR)/cleor-export-dataset: $(shell find cmd/cleor-export-dataset internal/dataset internal/project pkg -name '*.go' 2>/dev/null)
	@mkdir -p $(BIN_DIR)
	$(GO) build -o $@ ./cmd/cleor-export-dataset/

setup-opencv:
	@echo "Building OpenCV $(GOCV_VER) for gocv (10–20 min)..."
	cd "$(GOMODCACHE)/gocv.io/x/gocv@$(GOCV_VER)" && make install
	@echo "Add to ~/.bashrc: export PKG_CONFIG_PATH=$$HOME/opencv/install/lib/pkgconfig:$$PKG_CONFIG_PATH"
	@echo "                  export LD_LIBRARY_PATH=$$HOME/opencv/install/lib:$$LD_LIBRARY_PATH"

test:
	./test.sh

clean:
	rm -rf $(BIN_DIR)
