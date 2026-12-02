# TaskFlow TODO Application

TaskFlow is a planned TODO management application with a Go REST API and
MySQL persistence. Its end-user workflow is organized around a Kanban
board with To Do, In Progress, and Done columns.

> **Current status:** A Go HTTP server now implements an in-memory subset of
> the board and task API. Boards, columns, tasks, task moves, and archive/trash
> actions work for the lifetime of the process. Authentication, persistence,
> collaboration, and the frontend are not implemented yet; restarting the
> server clears all data.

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
| `swagger.yaml` | Planned OpenAPI 3.0 API contract |
| `db_schema.dbml` | Planned MySQL-oriented database design |
| `tests/todo_api_test.go` | Black-box test scaffold for the TODO API workflow |

The repository includes a Go module, generated OpenAPI models, and a runnable
Go HTTP server using Gorilla Mux. Run it with `go run ./cmd`; the API listens
on `:8080`. Implemented endpoints are under `/api/v1` and currently include
board create/list/get/rename/delete, task create/list/get/update/move, and
task archive/unarchive/trash/restore/delete. A local demo user is used because
authentication is not implemented. Data is held in memory only. Verify the
code with `go test ./...`. After changing `Docs/swagger.yaml`, regenerate the
models and server interface with:

```sh
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.4.1 --config=oapi-codegen.yaml Docs/swagger.yaml
```

For a complete Windows-friendly `curl.exe` walkthrough of the implemented
routes, start the server and run `.\Docs\api_requests.ps1` in PowerShell. The
script creates and then deletes its own demo board and tasks.

The unified GitHub Actions workflow validates `Docs/swagger.yaml` on pushes
and pull requests when the contract, generator config, or workflow changes.
It also regenerates the Go API and verifies the generated file is up to date
and compiles. Commit generated-code changes alongside the corresponding
OpenAPI or generator-config changes. The black-box API test scaffold still
describes the earlier TODO-only contract and must be updated to match the
board-scoped API before it is run against this server.

## API design

The server uses the `/api/v1` prefix. These routes are currently implemented
in memory:

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `GET`, `POST` | `/api/v1/boards` | List or create boards |
| `GET`, `PATCH`, `DELETE` | `/api/v1/boards/{boardId}` | View, rename, or delete a board |
| `GET`, `POST` | `/api/v1/boards/{boardId}/tasks` | List/filter or create tasks |
| `GET`, `PATCH`, `DELETE` | `/api/v1/tasks/{taskId}` | View, update, or permanently delete a trashed task |
| `POST` | `/api/v1/tasks/{taskId}/move` | Move or reorder a task |
| `POST` | `/api/v1/tasks/{taskId}/archive`, `/unarchive`, `/trash`, `/restore` | Change a task's lifecycle state |
| `DELETE` | `/api/v1/boards/{boardId}/trash` | Permanently delete all trashed tasks |
| `GET` | `/health` | Check whether the API process is running |

The OpenAPI document describes additional planned features, including
authentication, members, comments, checklists, and activity history; those
routes are not implemented yet. The current demo API has no authentication or
authorization and uses one fixed local user, so do not expose it beyond local
development. Task removal first moves a task to trash; permanent deletion
requires a trashed task. See [PRD.md](PRD.md) for the full product requirements.

## Data model

The planned DBML contains users, boards, memberships, invitations, tasks,
assignees, and activity events. Its task model uses integer IDs, a title,
board columns, task states, and soft deletion. The current in-memory service
uses the generated OpenAPI models; database migrations and persistence are not
implemented yet.

For the Kanban workflow, the intended columns correspond to `pending`
(To Do), `in_progress` (In Progress), and `completed` (Done). Keep the
DBML, OpenAPI document, Go model, and migrations consistent as they are
updated for personal boards, optional collaboration, and trash behavior.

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

There are no service run commands because this repository does not yet
contain application handlers, SQL migrations, or Docker configuration.
The generated OpenAPI package can be compile-checked with `go test ./...`;
the API test scaffold skips unless pointed at a running service. Expand
coverage as implementation begins to include input validation,
pagination, database failures, and the Kanban board's empty and error
states.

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
