.PHONY: helm-docs
helm-docs:
	go build github.com/norwoodj/helm-docs/cmd/helm-docs

.PHONY: install
install:
	go install github.com/norwoodj/helm-docs/cmd/helm-docs

.PHONY: generate-example-charts
# Disable VCS stamping to keep version footers out of example docs on tagged commits.
generate-example-charts:
	go run -buildvcs=false ./cmd/helm-docs --chart-search-root=example-charts --template-files=./_templates.gotmpl --template-files=README.md.gotmpl --document-dependency-values

.PHONY: fmt
fmt:
	go fmt ./...

.PHONY: test
test:
	go test -v ./...

.PHONY: test-ecosystem
test-ecosystem:
	@set -e; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
		go build -buildvcs=false -o "$$tmp/helm-docs" ./cmd/helm-docs; \
		go run ./test/ecosystem --candidate "$$tmp/helm-docs" $(ECOSYSTEM_ARGS)

.PHONY: gosec
gosec:
	go run github.com/securego/gosec/v2/cmd/gosec@v2.30.0 -exclude G304 ./...

.PHONY: lint
lint: fmt gosec

.PHONY: clean
clean:
	rm -f helm-docs

.PHONY: dist
dist:
	goreleaser release --clean --snapshot --skip=sign,sbom

.PHONY: help
help:
	@echo "Available targets:"
	@echo "  helm-docs    - Build the helm-docs binary"
	@echo "  install      - Install the helm-docs binary"
	@echo "  fmt          - Format Go code"
	@echo "  test         - Run tests"
	@echo "  test-ecosystem - Run online checks against pinned public charts (ECOSYSTEM_ARGS)"
	@echo "  gosec        - Run security scan with gosec"
	@echo "  lint         - Run all linters (fmt, gosec)"
	@echo "  clean        - Clean build artifacts"
	@echo "  dist         - Create distribution with goreleaser"
	@echo "  help         - Show this help message"
