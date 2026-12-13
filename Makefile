# Makefile for Go Development & Custom Skills Management

.PHONY: help check install install-agents install-all self-eval generate test fmt lint tidy vulncheck build release-check release-snapshot license-check license-add migration-diff clean openapi-lint publish-pr ai-pr demo docker-e2e sqlite-e2e grafana-e2e frontend-e2e e2e-report workflow-check ssg-build run

help:
	@echo "Available commands:"
	@echo "  Go Development:"
	@echo "    run              Run full standalone stack locally on Mac/Linux/WSL (no Docker needed)"
	@echo "    openapi-lint     Validate OpenAPI spec with Spectral"
	@echo "    generate         Generate OpenAPI and ent entity code"
	@echo "    fmt              Format Go source files"
	@echo "    lint             Run golangci-lint static analysis"
	@echo "    tidy             Run go mod tidy"
	@echo "    vulncheck        Run govulncheck vulnerability scanner"
	@echo "    test             Run Go tests with race detector and coverage"
	@echo "    demo             Run full-stack live demo with Docker Compose"
	@echo "    docker-e2e       Run end-to-end test suite against Docker Compose stack"
	@echo "    sqlite-e2e       Run Standalone SQLite (No-Docker) end-to-end test suite"
	@echo "    frontend-e2e     Run Standalone Frontend HTMX UI E2E test & snapshot generation"
	@echo "    e2e-report       Run Go unit & E2E tests and generate HTML report for GitHub Pages"
	@echo "    workflow-check   Validate GitHub Actions workflow YAML syntax"
	@echo "    ssg-build        Export pre-rendered static site HTML & assets (SSG mode)"
	@echo "    grafana-e2e      Run Grafana UI test, value assertions & HTML report generation"
	@echo "    pcap-verify      Run SNMP Bulk-Get, SET & Inform flow with PCAP capture"
	@echo "    build            Build binaries to bin/ (musubi-server, musubi-cli, mock-snmp-agent, musubi-web)"
	@echo "    release-check    Validate GoReleaser configuration"
	@echo "    release-snapshot Run GoReleaser snapshot build"
	@echo "    license-check    Verify license & author headers in Go files"
	@echo "    license-add      Automatically add license headers to Go files"
	@echo "    migration-diff   Generate DB migration SQL file with Atlas (requires Atlas CLI)"
	@echo "                     Usage: make migration-diff name=migration_name"
	@echo "    publish-pr       Verify formatting/lints/tests, push to origin, and create GitHub PR"
	@echo "    ai-pr            Trigger AI agent to analyze commits/diffs and create a draft GitHub PR in Japanese"
	@echo "  Custom Skills Management:"
	@echo "    check            Validate custom skill frontmatter and syntax"
	@echo "    install          Install custom skills globally to ~/.claude/skills/"
	@echo "    install-agents   Install/Sync custom skills to ~/.agents/skills/ (Antigravity)"
	@echo "    install-all      Install custom skills to both Claude and Antigravity"
	@echo "    self-eval        Run requirements self-evaluation and update checklist"
	@echo "  General:"
	@echo "    clean            Clean up build artifacts and temporary files"

# --- Go Development ---

openapi-lint:
	@echo "==> Running Spectral lint on OpenAPI spec..."
	@if command -v spectral >/dev/null 2>&1; then \
		NODE_OPTIONS="--no-deprecation" spectral lint api/openapi.yaml; \
	elif command -v npx >/dev/null 2>&1; then \
		NODE_OPTIONS="--no-deprecation" npx -y @stoplight/spectral-cli lint api/openapi.yaml; \
	else \
		echo "Spectral CLI is not installed and npx is not available. Please install it."; \
		exit 1; \
	fi

generate: openapi-lint
	@echo "==> Generating code from schema..."
	@go generate ./...

fmt: generate
	@echo "==> Formatting Go source files..."
	@go fmt ./...
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run --fix ./...; \
	fi

lint: generate
	@echo "==> Running golangci-lint..."
	@golangci-lint run ./...

tidy:
	@echo "==> Tidying Go modules..."
	@go mod tidy

vulncheck:
	@echo "==> Running govulncheck..."
	@go run golang.org/x/vuln/cmd/govulncheck@latest ./...

test: generate
	@bash scripts/check_coverage.sh

demo:
	@echo "==> Running live demo with Docker Compose..."
	@bash scripts/demo.sh

docker-e2e:
	@echo "==> Running Docker E2E test suite..."
	@bash scripts/docker_e2e.sh

sqlite-e2e:
	@echo "==> Running Standalone SQLite (No-Docker) E2E test suite..."
	@bash scripts/sqlite_e2e.sh

frontend-e2e:
	@echo "==> Running Standalone Frontend HTMX UI E2E test & snapshot generation..."
	@bash scripts/frontend_e2e.sh

e2e-report:
	@echo "==> Running E2E tests and generating HTML report for GitHub Pages..."
	@bash scripts/e2e_report.sh

workflow-check:
	@echo "==> Validating GitHub Actions workflow YAML syntax..."
	@if python3 -c "import yaml" >/dev/null 2>&1; then \
		python3 -c 'import glob, yaml; [yaml.safe_load(open(f)) for f in glob.glob(".github/workflows/*.yml")]'; \
	elif command -v ruby >/dev/null 2>&1; then \
		ruby -ryaml -e 'Dir.glob(".github/workflows/*.yml").each { |f| YAML.load_file(f) }'; \
	else \
		echo "Neither PyYAML nor ruby is available to validate YAML."; \
		exit 1; \
	fi
	@echo "All workflow files are valid YAML!"

ssg-build:
	@echo "==> Exporting pre-rendered static site (SSG)..."
	@go run ./cmd/musubi-web --ssg-export dist

grafana-e2e:
	@echo "==> Running Grafana UI E2E test & HTML report generation..."
	@python3 scripts/test_grafana_ui.py

pcap-verify:
	@echo "==> Running SNMP Scenario PCAP verification & packet analysis..."
	@python3 scripts/verify_snmp_pcap_flow.py

benchmark:
	@echo "==> Running Musubi scale & load benchmark suite..."
	@go run scripts/benchmark_scale_load.go

run: build
	@bash scripts/run_local.sh

build: generate
	@echo "==> Building binaries..."
	@mkdir -p bin
	@go build -v -o bin/musubi-server ./cmd/musubi-server
	@go build -v -o bin/musubi-cli ./cmd/musubi-cli
	@go build -v -o bin/mock-snmp-agent ./cmd/mock-snmp-agent
	@go build -v -o bin/musubi-web ./cmd/musubi-web

release-check:
	@echo "==> Validating GoReleaser configuration..."
	@goreleaser check

release-snapshot:
	@echo "==> Building GoReleaser snapshot..."
	@goreleaser release --snapshot --clean

license-check:
	@echo "==> Checking Go source files license headers..."
	@python3 scripts/check_license.py --check

license-add:
	@echo "==> Adding license headers to Go source files..."
	@python3 scripts/check_license.py --add

migration-diff:
	@if [ -z "$(name)" ]; then \
		echo "Error: name is required. Usage: make migration-diff name=migration_name"; \
		exit 1; \
	fi
	@if ! command -v atlas >/dev/null 2>&1; then \
		echo "Atlas CLI is not installed. Please install it from: https://atlasgo.io/"; \
		exit 1; \
	fi
	@echo "==> Generating DB migration DDL with Atlas..."
	@mkdir -p ent/migrate/migrations
	@atlas migrate diff $(name) \
		--dir "file://ent/migrate/migrations" \
		--to "ent://ent/schema" \
		--dev-url "sqlite://dev?mode=memory"

publish-pr:
	@bash scripts/publish_pr.sh

ai-pr:
	@claude "github-pr-creator スキルを使用して、現在のブランチの変更とコミットログを分析し、pull_request_template.md に従って日本語のプルリクエストをドラフト（下書き）で作成してください。"

# --- Custom Skills Management ---

check:
	@echo "==> Validating skill files format..."
	@python3 scripts/check_skills.py

install:
	@echo "==> Installing custom skills globally to ~/.claude/skills/..."
	@mkdir -p ~/.claude/skills/
	@cp -R .claude/skills/* ~/.claude/skills/
	@echo "Skills successfully installed!"

install-agents:
	@echo "==> Syncing custom skills to ~/.agents/skills/ (Antigravity)..."
	@mkdir -p ~/.agents/skills/
	@cp -R .claude/skills/* ~/.agents/skills/
	@echo "Skills successfully synced to ~/.agents/skills/!"

install-all: install install-agents

self-eval:
	@echo "==> Running self-evaluation..."
	@python3 scripts/self_eval.py

# --- General ---

clean:
	@echo "==> Cleaning up build artifacts..."
	@rm -rf bin/ dist/ ent/migrate/migrations/
	# Keep generated code unless explicit reset is wanted
	@go clean -testcache
