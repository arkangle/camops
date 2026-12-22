# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

camops controls PTZ cameras over VISCA-over-IP and ATEM video switchers. It has three parts: a Go REST API, a Vue web UI, and a terminal UI (camtui) that talks to the API.

## Running things

Everything runs in docker compose. Run `task` from the repo root; most tasks forward to `src/Taskfile.yml` inside the `app` container, so Go, goose and sqlc don't need to be installed locally.

- `task up:dev` starts:
  - the API, with air live reload, at http://localhost:8090 (docs at `/docs`);
  - the Vite web UI at http://localhost:5173, which proxies `/api`;
  - Postgres;
  - the virtual cameras cam-1 to cam-3, with web pages on ports 8081–8083;
  - the virtual ATEM switcher, with its web page on port 8084.
- `task seed -- local` registers cam-1..cam-3 and the virtual switcher in the database.
- The app container rebuilds on Go changes and runs `task gen` (tidy and sqlc) before each build.
  - If it rebuilds before a new migration is applied, startup queries can fail; for example, saved switchers aren't connected. Run `task migrate` first, or restart the app after.
- The virtual cameras and switcher are built images. After changing `src/internal/emulator` or `src/internal/atem`'s emulator, rebuild them, which resets their in-memory state.
- `task tui` runs camtui against the API. `task cli -- …` runs camctl against cam-1, and `task atem -- …` runs atemctl against the virtual switcher.
- `task psql` opens a database shell. Inside the db container, use `$POSTGRES_USER`, because there is no `postgres` role.

## Tests and checks

- `task test` runs every Go test once in the app container. Pass go test flags after `--`, for example `task test -- -run TestBroadcastCameraKeys -v`.
- API tests (`src/internal/api`) need `DATABASE_URL`, so they only run through `task test`. `TestMain` creates and migrates a separate `<db>_test` database. Each test starts in-process VISCA and ATEM emulators, so no containers or hardware are needed.
- `task vet` runs go vet. Run `gofmt -l src/internal` as well.
- Web: `cd web && npx vue-tsc --noEmit`, or `task web:typecheck`. There are no web tests.

## Database migrations

Run these from the repo root. They run inside the `app` container.

- Apply migrations: `task migrate`
- Roll back one migration: `task downgrade`. Do not call `goose down` directly; it doesn't get the database settings and hangs.
- Check status: `task migrate:status`
- New migration: `task migrate:new NAME=…`. Files live in `src/db/migrations`.
- If you remove a migration, run `task downgrade` first, while its file still exists, then delete the file and run `task sqlc` (in `src/`).
  - The test database (`<db>_test`) keeps its own goose version. If it already applied the removed migration, undo it there by hand. Otherwise a new file with the same version is skipped.

Queries are in `src/db/queries/*.sql`. sqlc generates `src/internal/db`, so never edit that by hand.

## Architecture

### Go (`src/`, module `camera-control`)

- `cmd/server`: the API process. It wires a Postgres pool, `camera.Pool` and `atem.Switchers` into `api.New`.
- `internal/api`: huma v2 handlers, one file per area, registered in `server.go`.
  - Errors are RFC 9457 problems. The status-code meanings are in the API description in `server.go`.
  - Multi-step writes go through `s.inTx`.
- `internal/visca` builds and decodes VISCA messages. `internal/camera` keeps a long-lived VISCA client per registered camera.
- `internal/atem` holds the ATEM protocol client and its emulator. `atem.Switchers` keeps one session per saved switcher, by id.
- `internal/emulator` is the virtual VISCA camera, with its own web page. It is used by camemu and by the tests.
- `internal/apiclient` is a typed client for the API, used by camtui (`internal/tui`, bubbletea). CLI code lives in `internal/cli` (camctl) and `internal/atemcli` (atemctl).

Domain concepts:
- **Broadcasts** hold an ordered set of cameras, each with an optional select key. A broadcast uses at most one switcher.
- **Buttons** ("shots") belong to a broadcast. Each recalls or stores a preset or position on one or more cameras; one with several cameras is a scene. Storing a button also saves each camera's exposure and white balance (`ShotImage`, only the values its mode uses), and recall sets them after the move; shots without one leave them alone.
- **Switchers** map their inputs to cameras, and save their own Auto length (`mix_frames`). camops sets that length on the switcher when it's saved and again before each Auto.
- **Preferences** are camops-wide values, one row each in `app_settings`: move speeds and the preset-button count. The allowed values are checked twice, in the migration's CHECK and in `prefDefs` in `preferences.go`.

### Web (`web/`)

- Vue 3 and TypeScript, with vue-query, VueUse and Tailwind 4.
  - Shared UI comes from `@arkangle/govue-web`, a sibling repo at `../govue`, mounted into the containers and loaded by the Vite plugin.
  - Its components (AppShell, PageHeader, EntryForm, QueryState, MutationError, Card, Button, Table…) are used everywhere.
- `src/lib/api.ts` holds every API call. `src/types.ts` mirrors the Go response types by hand.
- Camera commands go through `useCommand` (`cmd.run(fn, { refresh: [...] })`). Switcher commands go through `useAtemCommand`, which writes the returned state into the `['atem', id]` query.
- `useAtem` polls a switcher at the chosen rate, which defaults to Off. `useTally` and `provideSwitcher` drive the LIVE/PVW badges.
- Keyboard handling uses window keydown listeners in the capture phase, with a shared `ignored(e)` from `src/lib/usePtzKeys.ts`.
- The Help page (`src/views/HelpView.vue`) is the only place the keys are documented: the other pages don't describe them. Whenever a key is added, removed or changed, update the Help page's tables in the same change. This covers what a key does, its case rules, reserved keys, and the camera-select key rules.
- The reserved camera-select keys are defined twice: in `src/lib/cameraKeys.ts` and in `src/internal/api/camerakeys.go`. Change both, and the Help page.
- Per-browser options (Confirm?, Presets?, Full?, Protect?, poll rates) use `useLocalStorage`. Settings shared by every browser go through `/preferences` (`src/lib/preferences.ts`).
