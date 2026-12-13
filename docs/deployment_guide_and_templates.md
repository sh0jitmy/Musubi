# Organization Custom Skills: Cross-Repository Deployment Guide & Initial Templates

> **Language:** **English** | [日本語](deployment_guide_and_templates.ja.md)

This document provides a step-by-step rollout guide and reusable templates for smoothly deploying the organization's custom skills and audit/inspection governance framework—established in this project—to other Go repositories and new projects.

Written from a Customer Support perspective, it uses clear, approachable explanations so that even developers new to the workflow can adopt and operate it without friction.

---

## 🛠️ Beginner Troubleshooting & FAQ (Customer Support Desk)

If you run into questions during setup, check these common items first.

* **Q1. How do I use the skills after running `make install`?**
  * **Answer**: Running `make install` copies the custom skills into the global directory (`~/.claude/skills/`). Once copied, all Claude Code sessions on your machine automatically load these skills—no extra configuration is required.

* **Q2. `make check` reports a syntax error (e.g., `Frontmatter validation failed`). What should I do?**
  * **Answer**: Check the YAML frontmatter (the block enclosed by `---`) at the top of `SKILL.md` in each skill folder and verify that all required keys (`name`, `description`, `user-invocable`, `metadata`, `allowed-tools`) are properly defined. Errors most commonly occur due to indentation mistakes or a missing space after a colon.

* **Q3. I want to adopt this in an existing project, but our Go version is different.**
  * **Answer**: The skills work with Go 1.18 or later. Simply update the Go version (e.g., `1.25` or `1.26`) in `.github/workflows/ci.yml` and related files to match your environment.

---

## 🚀 Rollout Procedure for Other Repositories (3 Steps)

Adopting this governance framework and skill set in another project takes just three steps.

### Step 1: Copy Skill Definitions and Checker Scripts
Copy the skill definitions, scripts folder, and `Makefile` directly into the root directory of the new repository.

```bash
# 1. Copy skills and scripts into the new repository
cp -R /path/to/claude_code_skills/.claude <new-repo-root>/
cp -R /path/to/claude_code_skills/scripts <new-repo-root>/
cp /path/to/claude_code_skills/Makefile <new-repo-root>/
```

### Step 2: Install Globally and Run Syntax Checks
Install the copied skills so Claude Code recognizes them, then run the syntax checker.

```bash
# 2. Install into the global directory (~/.claude/skills/)
make install

# 3. Validate syntax across all skill files
make check
```
When you see `🎉 All custom skills passed checks successfully!`, Step 2 is complete.

### Step 3: Initialize the Self-Evaluation Checklist
Create the requirements checklist in the new repository and perform the initial synchronization.

1. Create a `REQUIREMENTS.md` file in the root of the new repository using the **Initial `REQUIREMENTS.md` Template** below.
2. Run the following command to initialize the compliance score (0.00%) or sync it with the current project state:
   ```bash
   make self-eval
   ```

---

## 📄 Initial Rollout Templates

Ready-to-copy starter templates for rolling out to new repositories.

### 1. Initial `REQUIREMENTS.md` Template
```markdown
# Project Requirements & Self-Evaluation Checklist

This checklist is used to self-evaluate whether the deliverables implemented in this project satisfy all required specifications.
Run the checks below to calculate the compliance score.

## 📋 Requirements Checklist

### 1. Project Initial Setup
- [ ] **R-1.1 Module Name Customization**: Update the module path in `go.mod` to your GitHub repository name and specify supported Go versions (latest Go 1.26 and the immediately preceding 1.25 or newer).
- [ ] **R-1.2 GitHub Actions Permissions**: Enable "Read and write permissions" under `Settings > Actions > General > Workflow permissions` in the GitHub repository so `tagpr` and `goreleaser` can operate.

### 2. Quality & Security Standards
- [ ] **R-2.1 Secure Logging**: Implement `slog` secret masking in `main.go` to prevent sensitive data leakage in logs.
- [ ] **R-2.2 Clean Static Analysis**: Run `make lint` and confirm zero static analysis warnings.
- [ ] **R-2.3 Clean Vulnerability Scan**: Run `make vulncheck` and confirm zero package vulnerabilities.
- [ ] **R-2.4 Verified Tests & Build**: Ensure both `make test` and `make build` pass cleanly.
- [ ] **R-2.5 Automated Release Integration**: Configure `.tagpr`, `.goreleaser.yaml`, and GitHub Actions workflows to define the release pipeline.
- [ ] **R-2.6 Unit Test (UT) Coverage**: Create and pass unit tests covering all implemented functions, methods, and core logic.
- [ ] **R-2.7 Automated Test Quality Verification**: Configure goroutine leak detection (`goleak`) in `TestMain` and test quality linters (`paralleltest` / `testifylint` / `tparallel`) in `golangci-lint` to ensure high test code quality.
- [ ] **R-2.8 Automated License & Author Header Audit**: Verify missing license/author headers in Go source files via `make license-check` and auto-insert them via `make license-add`.
- [ ] **R-2.9 E2E Test Implementation**: Implement and pass E2E (end-to-end) or equivalent integration tests verifying primary Web API or CLI user flows (following the bundled `golang-e2e-testing` skill guidelines).
- [ ] **R-2.10 OpenAPI-Driven Development**: Auto-generate code from `api/openapi.yaml` using `oapi-codegen` and pass CI diff checks cleanly.
- [ ] **R-2.11 Database Access (ent + SQLite)**: Ensure database access and automatic migrations work via `ent` ORM using a pure-Go SQLite driver without CGO.
- [ ] **R-2.12 Bearer Authentication Middleware**: Implement a Gin middleware that validates `Authorization: Bearer` tokens and verify it with E2E tests.
- [ ] **R-2.13 HTTPS & Automatic Certificate Renewal (autocert)**: Implement Let's Encrypt / autocert support along with HSTS and HTTPS redirection.

---

## 📈 Self-Evaluation Results

- **Total Requirements**: 15
- **Completed Requirements**: 0 / 15
- **Compliance Rate (Completed/15)**: 0.00 %
```

### 2. Initial ADR Template (`docs/adr/0001-initial-setup.md`)
```markdown
# ADR 0001: Adoption of Organization Custom Skills in New Repository

## Status
Proposed / Accepted

## Context
To consistently enforce organizational quality standards, Go design best practices, and security governance in this repository, we need to introduce organization custom skills and a self-evaluation (Evals) framework.

## Decision
We will integrate the following mechanisms into the repository to verify compliance throughout the agent-driven development lifecycle:
1. Define individual skills under `.claude/skills/`.
2. Automatically synchronize the requirements checklist via `make self-eval`.
3. Automate unit and E2E testing via `make test`.

## Consequences
- Secure, reliable Go applications and infrastructure configurations conforming to the skills can be automatically verified.
- Generating `inspection_report.md` via the quality inspector objectively demonstrates completeness for every release.
```
