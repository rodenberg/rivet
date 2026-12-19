# Rivet

A desktop API client: Bruno-compatible collections (OpenCollection YAML),
environments with secrets in the Keychain, auth with inheritance, JavaScript
scripts and tests (goja), a runner, import, code generation and GraphQL.
Stack: Go + Wails v3, Angular 22 (zoneless, standalone, signals), SQLite
through the pure Go driver, CodeMirror 6. Built on the Overdrive skeleton (by
way of Sauron); the plan is `rivet.plan.md`.

Read `docs/conventions.md` before changing code. The essentials:

- Vertical feature slices in `src/features/<name>`; features never import each
  other, they declare interfaces wired in `src/app` (`services.go`,
  `adapters.go`).
- Collection files are the source of truth for requests; the database only
  holds app state (settings, tabs, drafts, history, runs, cookies). Writes keep
  the YAML as written (`src/shared/opencollection` edits the node tree), never
  regenerate a file from scratch.
- Environments are one flat list with one in use for the whole app
  (`environments.Service.All`, `InUse`, `Use`), whatever collection a request or
  an environment file is in. Ron asked for this over the plan's per-collection and
  global ones: do not bring nesting back. Scripts' "global" variables are the same
  environment.
- Wrap many writes to one collection in `collections.Service.Batch`: a single write
  rereads the folder and makes the window reload the tree.
- Secrets never go in a collection file or the database: Keychain only. Never
  bind a method that returns a stored secret, except the explicit reveal and
  copy actions the plan names.
- Full words only, no abbreviations (see the allowed initialisms).
- Small Angular components; state lives in signal stores in `frontend/src/app/core`.
- Generated bindings in `frontend/bindings` are committed; regenerate them with
  `wails3 task bindings` after changing a bound Go method. Mark internal
  exported methods `//wails:ignore`. Bound slices are typed `T[] | null`:
  guard with `?? []` or `normalizeRequest`.
- Rivet always has its Go backend (the desktop window or server mode): do not
  gate backend calls behind `inDesktopHost()`, which only tells the native
  window apart (window controls, clipboard fallback). Overdrive code often does.
- In a `<select>` whose options come from `@for`, bind `[selected]` on each
  option: `[value]` on the select runs before the options exist.

Commands (`wails3` is in `~/go/bin`):

- `wails3 task dev` runs the application with hot reload.
- `wails3 task test` runs the Go and frontend tests.
- `./build.sh` builds the app and moves it to `/Applications` (the user's own install;
  test with `INSTALL_DIRECTORY`).
- `wails3 task build` builds `bin/Rivet`; `wails3 task package` builds `bin/Rivet.app`.
- On macOS set `MACOSX_DEPLOYMENT_TARGET=13.0 CGO_CFLAGS=-mmacosx-version-min=13.0
  CGO_LDFLAGS=-mmacosx-version-min=13.0` for a plain `go build` or `go test`,
  or the linker warns (the Taskfile sets them).
- `RIVET_DATA_DIRECTORY=/tmp/rivet-test RIVET_MEMORY_SECRETS=1` gives a
  throwaway profile that does not touch the real data or the Keychain.
- To check the interface in a browser: `cd frontend && npx ng build`, then
  `go build -tags server -o bin/rivet-server .` and run it with the throwaway
  profile and `WAILS_SERVER_PORT=8431`. Native file dialogs do not open there.
