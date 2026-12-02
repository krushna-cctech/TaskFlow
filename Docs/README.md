# TaskFlow TODO Application

TaskFlow is a planned TODO management application with a Go REST API and
MySQL persistence. Its end-user workflow is organized around a Kanban
board with To Do, In Progress, and Done columns.

> **Current status:** Five todo (task) endpoints are implemented in Go with
> [go-kit](https://github.com/go-kit/kit) and an in-memory store: create, get
> one, get many, update and delete. They work on one built-in board (id `1`)
> with the columns To Do (`1`), In Progress (`2`) and Done (`3`). Restarting
> the server clears all data. The other operations in `swagger.yaml` (boards,
> move, archive, trash), MySQL persistence and the frontend are not
> implemented yet.

## Table of contents

-   [Overview](#overview)
-   [Product scope](#product-scope)
-   [Technology direction](#technology-direction)
-   [Repository contents](#repository-contents)
-   [API design](#api-design)
-   [Data model](#data-model)
-   [Kanban workflow](#kanban-workflow)
-   [Development status](#development-status)
-   [Roadmap](#roadmap)

## Overview

## Product scope

The product supports both personal and collaborative task management.
Users can manage a private board on their own without configuring
collaboration, and can optionally share boards with other authorized users.
Both use the same three-stage task workflow, trash and restore behavior,
and audit history. Custom workflow columns are not part of the current
scope.

The intended capabilities include task and board management, bounded list
pagination, input validation, consistent errors, audit history, operational
logging, and health/readiness checks. These are design goals until
implemented and tested. The planned identity integration uses bearer tokens
from an external OIDC-compatible provider. Personal-board use does not
require sharing; shared-board access is controlled by ownership and
membership.

## Technology direction

-   **Go** for the REST API.
-   **MySQL** for persistent task data.
-   **OpenAPI** for the API contract.
-   **DBML** for the database design.
-   **Docker** is a possible local-development tool, but no Docker
    configuration is currently present.

No Redis, OpenTelemetry, Zipkin, Prometheus, LocalStack, or load-testing
tool is currently configured in this repository.

## Repository contents

| File | Purpose |
| --- | --- |
| `README.md` | Project overview, current design, and status |
| `PRD.md` | Product requirements, scope, rules, and delivery priorities |
| `user_stories.md` | Prioritized end-user stories and acceptance criteria |
| `swagger.yaml` | OpenAPI 3.0 contract of the v1 API (source of truth) |
| `db_schema.dbml` | MySQL-oriented database design (source of future migrations) |
| `api_requests.ps1` | `curl.exe` walkthrough of the five implemented endpoints |

### Running the API

```sh
go run .                        # listens on :8080
go run . -http.addr :9090       # another port
```

The server logs one line per request and stops gracefully on `SIGINT` /
`SIGTERM`.

For a Windows-friendly `curl.exe` walkthrough of the five endpoints, start the
server and run `.\Docs\api_requests.ps1` in PowerShell (set
`TASKFLOW_API_BASE_URL` if the API is not on `http://localhost:8080`). The
script creates and then deletes its own demo tasks.

### Project layout

```text
main.go                    logger, wiring, http.Server, graceful shutdown
model/task.go              Task, Column and TaskUpdate
repository/                in-memory task storage (a map guarded by a mutex)
service/                   business rules, validation and errors
endpoint/endpoints.go      go-kit endpoints and their request types
transport/                 routes, request decoding, response/error encoding
internal/api/generated/    models generated from swagger.yaml (do not edit)
```

A request goes `transport` (decode) → `endpoint` → `service` → `repository`,
and the result comes back through `transport`, which turns it into the
generated API types.

### Tests and code generation

```sh
go build ./...
go vet ./...
go test -count=1 -cover ./...
```

`-race` needs cgo, so it is not available on every machine; run it where a C
toolchain exists. After changing `Docs/swagger.yaml` (or `oapi-codegen.yaml`)
regenerate the models. Only models are generated; go-kit provides the
transport.

```sh
mkdir -p internal/api/generated
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.4.1 --config=oapi-codegen.yaml Docs/swagger.yaml
```

The GitHub Actions workflow validates `Docs/swagger.yaml` on pushes and pull
requests when the contract, generator config, or workflow changes. It also
regenerates the Go models, verifies the generated file is up to date, and runs
`go test ./...`. Commit generated-code changes alongside the corresponding
OpenAPI or generator-config changes.

### Load testing

The load tests use [Artillery](https://www.artillery.io/) and live in
`loadtest/taskflow.yml`. Each virtual user either goes through the whole life
of a todo (create, get one, get many, update, delete) or creates one todo and
reads it several times. Every request checks its status
code, and a run fails if any user fails or the response times go over the
limits set for that profile.

Start the API in one terminal (`go run .`), then in another:

```sh
cd loadtest
npm install        # first time only
npm run smoke      # 10 s, 1 user/s
npm run load       # 2.5 min, up to 20 users/s, p95 < 100 ms, p99 < 250 ms
npm run stress     # 2 min, up to 100 users/s, p99 < 1 s
```

`load` and `stress` also save the raw results to `loadtest/report-*.json`.
To test another server: `npx artillery run --environment load --target http://host:port taskflow.yml`.

## API design

The server uses the `/api/v1` prefix. These routes are implemented (data is
held in memory, `boardId` is always `1`):

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/boards/{boardId}/tasks` | Create a todo (`column_id` and `title` required) |
| `GET` | `/api/v1/boards/{boardId}/tasks` | Get many todos, optional `?column_id=` and `?q=` search |
| `GET` | `/api/v1/tasks/{taskId}` | Get one todo |
| `PATCH` | `/api/v1/tasks/{taskId}` | Update a todo; send the current `version` (409 if it is old) |
| `DELETE` | `/api/v1/tasks/{taskId}` | Delete a todo |
| `GET` | `/health` | Check whether the API process is running |

Until trash is implemented, `DELETE` removes the todo straight away, and the
list returns every match in one page (`next_cursor` is always `null`).

Errors always use the `{"error": {"code", "message", "details"}}` schema; see
`swagger.yaml` for every status code. The v1 API is single-user and has no
authentication, so do not expose it beyond local development. See
[PRD.md](PRD.md) for the full product requirements.

## Data model

`db_schema.dbml` describes the v1 MySQL model: boards, board columns and tasks
(with state, ordering positions, optimistic-lock `version`). The in-memory
repository in `repository/` mirrors the tasks table, and the service only talks
to it through the `TaskRepository` interface, so a MySQL
implementation can replace them; migrations are not written yet. Keep the DBML, OpenAPI document, Go model, and
migrations consistent as they evolve.

The three fixed columns are `todo` (To Do), `in_progress` (In Progress) and
`done` (Done).

## Kanban workflow

The end-user requirements are described in [PRD.md](PRD.md) and
[`user_stories.md`](user_stories.md). They cover:

-   Viewing tasks in To Do, In Progress, and Done columns.
-   Creating a task, optionally choosing its initial status.
-   Moving tasks between columns and retaining the change after reload.
-   Validating task input and providing clear operation errors.
-   Editing, viewing, and searching tasks.
-   Moving one or many tasks to trash, restoring tasks, and permanently
    deleting tasks.
-   Managing a private board without collaboration, and optionally sharing
    a board with multiple authorized users.
-   Reviewing an audit history and maintaining safe operational logs.
-   Showing clear empty, loading, and error states.

The current repository has no frontend or board implementation. The API
and data model must support loading tasks and persisting status changes
for the board to work.

## Development status

The five todo endpoints are implemented with an in-memory store and covered by
HTTP tests in `transport/http_test.go`. SQL migrations, Docker
configuration and a frontend do not exist yet.

## Roadmap

-   [ ] Select and configure the external identity provider and invitation
    delivery.
-   [ ] Validate the OpenAPI and DBML designs and implement matching
    migrations and API behavior.
-   [ ] Implement the Go REST API and MySQL persistence.
-   [ ] Add the Kanban board and core task-management interactions.
-   [ ] Add migrations, local development configuration, and automated tests.
-   [ ] Implement cursor pagination and health/readiness endpoints.
-   [ ] Add structured operational logging and verify validation,
    permissions, trash, audit, and collaboration with tests.
