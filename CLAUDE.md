# camops

## Database migrations

Run these from the repo root. They run inside the `app` container.

- Apply migrations: `task migrate`
- Roll back one migration: `task downgrade`. Do not call `goose down` directly; it doesn't get the database settings and hangs.
- Check status: `task migrate:status`
- If you remove a migration, run `task downgrade` first, while its file still exists, then delete the file and run `task sqlc` (in `src/`).
