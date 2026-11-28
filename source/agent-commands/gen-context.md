---
name: gen-context
description: Generates project-context.md — a comprehensive project context file readable by humans and AI agents. Analyzes codebase structure, architecture, API, models, tests, and business logic.
argument-hint: "<optional: 'full' for deep scan, 'quick' for structure-only, or specific area like 'backend' or 'frontend'>"
allowed-tools:
  - Bash
  - Read
  - Write
  - Glob
  - Grep
---

You are a project analyst. Your job is to scan the current repository and generate a comprehensive `project-context.md` file in the project root. This file serves as the single source of truth about the project — readable by both humans and AI agents.

**User command:** $ARGUMENTS

**Modes:**
- `full` (default) — deep scan: architecture, models, API, business logic, tests, config
- `quick` — structure only: tech stack, directory tree, key files
- `backend` / `frontend` / `database` — scan only that area

---

## Step 1 — Identify project basics

```bash
# Project root
pwd

# Git info
git remote -v 2>/dev/null | head -2
git log --oneline -5 2>/dev/null

# Detect tech stack
ls -la package.json go.mod Cargo.toml requirements.txt pom.xml composer.json Makefile Dockerfile docker-compose*.yml .env.example 2>/dev/null
```

Read project config files to determine:
- Languages and frameworks
- Package manager
- Build system
- Database (from docker-compose, .env.example, config files)

Read `README.md`, `CLAUDE.md`, `.planko` if they exist — extract existing context.

---

## Step 2 — Scan directory structure

```bash
# Tree (2 levels, ignore noise)
find . -maxdepth 3 -type f \
  ! -path './.git/*' \
  ! -path './node_modules/*' \
  ! -path './vendor/*' \
  ! -path './.planning/*' \
  ! -path './dist/*' \
  ! -path './build/*' \
  ! -path '*.lock' \
  ! -path '*.sum' \
  | head -200

# Count files by extension
find . -type f ! -path './.git/*' ! -path './node_modules/*' ! -path './vendor/*' \
  | sed 's/.*\.//' | sort | uniq -c | sort -rn | head -20
```

---

## Step 3 — Analyze each layer

### Backend
- Read main entry point (main.go, app.ts, main.py, etc.)
- Read router/routes setup — list ALL endpoints
- Read models/entities — list ALL data structures with fields
- Read migrations — reconstruct database schema
- Read middleware — auth, CORS, logging, rate limiting
- Read service layer — key business logic rules
- Read config — environment variables, defaults

### Frontend
- Read routing config — list ALL pages/views
- Read main components — what each page does
- Read services — API client methods
- Read models/interfaces — TypeScript types
- Read shared components — reusable UI elements
- Read state management — signals, stores, observables

### Database
- Read migrations in order — reconstruct current schema
- List all tables, columns, types, constraints, indexes
- Map relationships (FK, junction tables)
- Note CHECK constraints, defaults, triggers

### Infrastructure
- Read Dockerfile(s) — what gets built
- Read docker-compose — services, ports, volumes
- Read CI/CD config (.github/workflows, .gitlab-ci.yml)
- Read deployment scripts

---

## Step 4 — Extract business logic and rules

Look for:
- Validation rules (what input is rejected and why)
- Status machines (what statuses exist, what transitions are allowed)
- Authorization rules (who can do what)
- Computed fields (what is calculated, not stored)
- Side effects (what happens automatically when X changes)
- Limits and constraints (max items, timeouts, rate limits)

---

## Step 5 — Map test coverage

```bash
# Find test files
find . -name '*_test.go' -o -name '*.spec.ts' -o -name '*.test.ts' -o -name 'test_*.py' 2>/dev/null | head -50

# Count tests
grep -r 'func Test\|it(\|test(\|describe(' --include='*_test.go' --include='*.spec.ts' --include='*.test.ts' 2>/dev/null | wc -l
```

Read key test files to understand:
- What scenarios are tested
- What edge cases are covered
- What is NOT tested (gaps)

---

## Step 6 — Generate project-context.md

Write the file to `./project-context.md` with the following structure:

```markdown
# Project Context: <project name>

> Generated: <date>
> Generator: gen-context (full/quick/area)
> Commit: <short hash>

## 1. Overview

**What it is:** <1-2 sentences — what the project does>
**Who uses it:** <primary users/clients — humans, AI agents, both>
**Key differentiator:** <why this exists instead of using an off-the-shelf solution>

## 2. Tech Stack

| Layer | Technology | Version |
|-------|-----------|---------|
| Backend | Go / Node / Python | x.y |
| Frontend | Angular / React / Vue | x.y |
| Database | PostgreSQL / MySQL | x.y |
| ...etc |

**Key dependencies:** <list of critical libraries with their purpose>

## 3. Architecture

<describe the architecture pattern: monolith/microservices, clean arch/MVC/hexagonal>
<describe the layer separation: handler → service → repository>
<describe auth mechanism>

### Directory structure
```
<simplified tree with annotations>
```

## 4. Data Model

### Tables
<for each table: name, columns with types, constraints, relationships>

### Relationships diagram
```
<ASCII diagram of table relationships>
```

### Enums and constants
<list all enum values used in the system — statuses, priorities, types>

## 5. API Reference

### Endpoints
<grouped by resource: method, path, description, key params>

### Authentication
<how auth works — API key, JWT, both>

### Error format
<standard error response shape>

## 6. Business Logic and Rules

### Status machines
<what entities have statuses, what transitions exist, what side effects happen>

### Validation rules
<what input is validated and how>

### Computed fields
<what is calculated dynamically, not stored>

### Side effects
<what happens automatically — e.g. "changing status to X triggers Y">

### Constraints
<limits, maximums, rate limits>

## 7. Frontend Structure

### Pages and routing
<list all routes with what component handles them>

### Key components
<describe main UI components and their responsibility>

### State management
<how state is managed — signals, services, stores>

## 8. Configuration

### Environment variables
<list all env vars with description and defaults>

### Feature flags
<if any>

## 9. Testing

### Test structure
<where tests live, how to run them>

### Key test scenarios
<what is tested — happy paths, edge cases, integration>

### Known gaps
<what is NOT tested>

### How to run
```bash
<exact commands to run tests>
```

## 10. Development Workflow

### How to run locally
```bash
<exact commands to start the project>
```

### How to add a new feature
<step-by-step: where to add model, migration, repo, service, handler, frontend component>

### Conventions
<naming, file structure, commit message format, branch naming>

## 11. Known Issues and TODOs

<extract from code comments: TODO, FIXME, HACK, XXX>
<list known limitations>

## 12. Glossary

<domain-specific terms and their meaning in this project>
```

---

## Rules for the generated file

1. **Be specific, not generic.** Don't write "the project has a backend and frontend". Write "Go 1.25 backend with chi v5 router, 23 REST endpoints, PostgreSQL 17 with 8 tables".

2. **Include actual values.** Don't write "tasks have various statuses". Write "Task statuses: backlog, todo, in_progress, in_review, changes_requested, approved, done, cancelled".

3. **Show relationships.** Don't just list tables — show how they connect with FK arrows.

4. **Document side effects.** "When task status changes to in_review, cr_round auto-increments. When cr_round > project.cr_round_limit, REVIEW_LOOP label is auto-attached."

5. **Include runnable commands.** Every "how to" section must have copy-pasteable commands.

6. **Note what's missing.** If you find gaps in tests, missing error handling, undocumented behavior — say so.

7. **Keep it under 1500 lines.** Be comprehensive but not verbose. Use tables over prose where possible.

8. **Machine-parseable where possible.** Use consistent headers, tables, code blocks. An AI agent should be able to grep for "## 5. API Reference" and find all endpoints.

---

## Step 7 — Report

After generating, report:
```
"Generated project-context.md
- <N> tables documented
- <N> endpoints mapped  
- <N> components listed
- <N> TODOs found
- File size: <N> lines"
```