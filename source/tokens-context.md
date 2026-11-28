# Planko — API Tokens Context

This document describes the API token system in Planko for use by AI agents interacting with the REST API.

---

## Overview

Planko supports two types of API tokens for machine-to-machine access:

| Type | Scope | Access |
|------|-------|--------|
| **Global token** | `global` | All projects — no restrictions |
| **Project token** | `project` | Single project only |

Tokens are sent via the `X-API-Key` header on every request.

---

## Token Format

```
plk_g_{48 random bytes base64}   ← global token
plk_p_{48 random bytes base64}   ← project token
```

The prefix (`plk_g_` or `plk_p_`) is visible in the UI (first 8 chars stored as `token_prefix`). The full plaintext is shown **once** at creation time and never stored — only a SHA-256 hash is kept in the database.

---

## How to Use

### Authenticate as an AI agent

Add the token to every request:

```http
X-API-Key: plk_g_abc123...
```

This sets `changed_by = "api"` in task history, distinguishing agent actions from human edits.

### Global token — access any project

```http
GET /api/v1/projects
X-API-Key: plk_g_...
```

A global token can read and modify all projects with no additional checks.

### Project token — restricted to one project

```http
GET /api/v1/projects/{project_id}/tasks
X-API-Key: plk_p_...
```

A project-scoped token can only access the project it was created for. Accessing a different project returns `403 PROJECT_ACCESS_DENIED`.

---

## Token Lifecycle

1. **Creation** — done via the web UI (JWT-required, API tokens cannot create other tokens)
2. **Usage** — send `X-API-Key` header; `last_used_at` is updated asynchronously
3. **Expiry** — optional `expires_at`; expired tokens return `401`
4. **Regeneration** — old token deactivated, new plaintext issued once
5. **Deletion** — soft-delete (`is_active = false`), audit history preserved

---

## Authentication Flow (agent perspective)

```
Request with X-API-Key header
  → AuthMiddleware hashes token → DB lookup by hash
  → Check is_active=true and not expired
  → For project tokens: ProjectAuthMiddleware checks token.project_id == URL project_id
  → Request proceeds with changed_by="api" in context
```

---

## Error Codes

| HTTP | Code | Meaning |
|------|------|---------|
| 401 | `UNAUTHORIZED` | Token missing, invalid, or expired |
| 403 | `PROJECT_ACCESS_DENIED` | Project-scoped token used on wrong project |
| 403 | `TOKEN_MANAGEMENT_FORBIDDEN` | API token tried to manage tokens (JWT required) |

---

## Important Constraints

- **Token management endpoints** (`POST /api-tokens`, `DELETE /api-tokens/{id}`, etc.) require a human JWT — API tokens cannot call these.
- **Plaintext is shown once** — at creation or regeneration. Store it immediately in `.env` or a secrets manager.
- **Global tokens bypass project checks** — use project tokens for tighter isolation.
- **All task modifications via API token are recorded** with `changed_by = "api"` in `task_history`.

---

## API Endpoints Reference

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/api-tokens` | Create token (JWT only) |
| GET | `/api/v1/api-tokens` | List all tokens (JWT only) |
| GET | `/api/v1/api-tokens/{id}` | Get token by ID (JWT only) |
| DELETE | `/api/v1/api-tokens/{id}` | Deactivate token (JWT only) |
| POST | `/api/v1/api-tokens/{id}/regenerate` | Issue new token (JWT only) |
| GET | `/api/v1/projects/{id}/api-tokens` | List tokens for project (JWT only) |

---

## Quick Start for an AI Agent

1. Obtain a token from the Planko web UI under **Settings → API Tokens** (global) or **Project Settings → API Tokens** (project-scoped).
2. Store the plaintext token — it is shown only once.
3. Add `X-API-Key: <token>` to all requests.
4. Use a global token if you need to work across multiple projects; use a project token for isolated, single-project workflows.
