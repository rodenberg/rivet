# Rivet

A desktop API client for macOS. Collections of requests in a tree, open
requests as tabs, the request on one side and its response on the other.
Environments and variables, auth with inheritance, JavaScript scripts and
tests, a collection runner, import from Postman, OpenAPI and cURL, and code
generation.

Collections are plain folders of YAML files in the OpenCollection format that
Bruno uses, so they live in git next to the code they test. There is no
account and no sync: everything stays on this computer. Secrets go in the
macOS Keychain, never in the collection files.

See `rivet.plan.md` for the design. Version 1 covers what Bruno's open source
edition does for REST and GraphQL; WebSocket, gRPC, OAuth 1, `.bru` files and
the other v1.1 items are listed there.

## Requirements

- macOS 13 or later.
- Go 1.26+, Node 22+ and Wails v3
  (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).

## Commands

```bash
./build.sh                # build and move Rivet.app to /Applications (--open to start it)
wails3 task dev           # run with hot reload
wails3 task test          # Go and frontend tests
wails3 task build         # production build in bin/
wails3 task package       # bin/Rivet.app
wails3 task bindings      # regenerate the TypeScript bindings
```

A throwaway profile that touches neither the real data nor the Keychain:

```bash
RIVET_DATA_DIRECTORY=/tmp/rivet-test RIVET_MEMORY_SECRETS=1 wails3 task dev
```

To work on the interface in a browser, build the frontend and run the backend
in Wails server mode, then open http://localhost:8431:

```bash
cd frontend && npx ng build && cd ..
go build -tags server -o bin/rivet-server . && RIVET_DATA_DIRECTORY=/tmp/rivet-test RIVET_MEMORY_SECRETS=1 WAILS_SERVER_PORT=8431 ./bin/rivet-server
```

Native dialogs (choose a folder or file) do not open in server mode; type the
path instead.

## Where things are

| Path | Content |
|---|---|
| Your collection folders (default parent `~/Library/Rivet`) | `opencollection.yml`, one `.yml` per request, `environments/`, `.env` |
| `~/Library/Application Support/rivet/rivet.db` | Settings, open collections, tabs and drafts, history, runs, cookies |
| `~/Library/Application Support/rivet/environments/` | Global environments |
| `~/Library/Application Support/rivet/responses/` | Response bodies kept by the history |
| `~/Library/Application Support/rivet/themes/` | Your own themes, as JSON |
| `~/Library/Application Support/rivet/logs/` | `rivet.log` |
| Keychain, service `rivet` | Secret variables, OAuth tokens, proxy and certificate passwords |

## Layout

Go: `src/app` wires everything; `src/features` has one slice per concern
(collections, environments, sending, scripting, oauth, network, cookies,
history, runner, importing, exporting, graphql, tabs, prompts, general,
notifications, settings, themes, windowchrome); `src/shared` holds the
OpenCollection codec, interpolation, the HTTP transport, request signing, the
database, the event bus and the secret store. Frontend: stores in
`frontend/src/app/core`, one folder per screen in `frontend/src/app/features`.

The script sandbox bundles chai, lodash, moment, crypto-js, tv4 and ajv; their
licenses are in `src/features/scripting/libraries/THIRD_PARTY_NOTICES.txt`.
