<p align="center"><img src="build/appicon.png" alt="Rivet" width="160"></p>

# Rivet

A desktop API client for macOS. Your requests live in plain files on your own disk, you send them, you read the responses, and your data stays on your computer.

<p align="center"><img src="docs/screenshots/request.png" alt="Rivet with a collection tree on the left, a GET request in the middle and its JSON response on the right"></p>

## Overview

Rivet does what Postman and Bruno do for everyday API work, in one quiet window. You keep collections of requests in a tree on the left, open requests as tabs, and see the request on one side and its response on the other. Around that sit the things you need once an API gets real: environments and variables, auth that requests can inherit, JavaScript scripts and tests, a collection runner, import from Postman and OpenAPI, and code generation.

The main idea is that a collection is just a folder. Each request is one small YAML file in the [OpenCollection](https://spec.opencollection.com/) format, which is the format Bruno writes by default, so a collection made in Bruno opens in Rivet and the other way around. That means your API requests can sit in git next to the code they test, show up in code review as readable diffs, and be read by any script or coding agent.

There is no account, no sync, no telemetry and no cloud. The only traffic Rivet makes on its own is a check for new versions on GitHub, which you can turn off in Settings > Updates. Secret values (tokens, passwords, client secrets) go in the macOS Keychain and are never written to a collection file or to Rivet's database.

Rivet is built with Go and Wails v3 for the backend and window, and Angular for the interface. The HTTP engine is Go's own `net/http`, so there are no browser limits (CORS, forbidden headers) and you get real connection timings. The design is written down in [rivet.plan.md](rivet.plan.md). It is version 0.1.0 and macOS only for now.

## Core functionality

### Collections and requests

A collection is any folder with an `opencollection.yml` in it. Open an existing one (from Rivet or Bruno) or create a new one, and its folders and requests show up in the sidebar tree. Rivet watches the folder, so edits made outside the app (a git checkout, an editor, a script) show up right away.

- Requests open as tabs. A single click opens a preview tab that the next click replaces, and a double click keeps it. Tabs are shared across collections.
- Unsaved edits are kept as drafts and come back when Rivet starts again.
- Saving edits the YAML file in place and keeps it as written (comments, order and all), so a save only produces the diff you expect.
- Scratch tabs let you send a one-off request without saving it. Paste a cURL command into the URL bar and it turns into a request.
- Request bodies can be JSON, XML, text, SPARQL, form URL-encoded, multipart (with files), a binary file, or GraphQL.
- Requests can have tags, docs written in Markdown, and their own timeout and redirect settings.

### Sending and reading responses

The request editor has tabs for Params, Body, Headers, Auth, Vars, Script, Tests and Docs. Press `Cmd+Enter` to send. The response pane shows the body (with a JSONPath filter, search, copy and save), the headers, the tests that ran, and a Timeline.

<p align="center"><img src="docs/screenshots/timeline.png" alt="The Timeline tab showing DNS, connection, TLS and server timings and the raw request and response exchange"></p>

The Timeline breaks down where the time went (DNS lookup, TCP connection, TLS handshake, request sent, waiting for the server, download) and shows the full exchange as it went over the wire, with a button to copy it as text. Streaming responses (server-sent events) are shown as a list of events. A console (`Cmd+J`) collects the output of your scripts.

### Variables and environments

Use `{{name}}` anywhere: in the URL, headers, body, auth fields and scripts. Variables are highlighted in the field, and you can complete them with `Ctrl+Space`. Built-in dynamic variables such as `{{$randomUUID}}` and `{{$randomInt}}` fill in new values on every send.

Environments are one flat list, with one environment in use for the whole app, whichever collection a request belongs to. An environment can have a color (so you notice when you are on Staging) and can inherit from another environment.

<p align="center"><img src="docs/screenshots/environments.png" alt="The Environments dialog with Local and Staging environments, variables and a secret token"></p>

Mark a variable as Secret and its value is stored in the macOS Keychain instead of in the environment file. The file only records that the variable exists.

### Authentication

Auth can be set on a collection, on a folder or on a single request, and a request set to Inherit uses the nearest setting above it. Supported modes: No auth, Basic, Bearer token, API key, Digest, OAuth 2.0, AWS Signature v4, NTLM and WSSE. OAuth 2.0 tokens are kept in the Keychain.

### Scripts and tests

Requests can have a script that runs before the request and one that runs after the response, plus assertions and tests. The scripting API is the same one Bruno uses (`bru`, `req`, `res`, `test` and `expect`), so scripts written for Bruno run unchanged.

Scripts run in a sandbox inside the Go backend (the [goja](https://github.com/dop251/goja) JavaScript engine). There is no Node and no npm in scripts. These libraries are bundled: chai, lodash, moment, crypto-js, tv4 and ajv. When you open a collection that contains scripts, Rivet asks first and lets you open it without running them.

<p align="center"><img src="docs/screenshots/tests.png" alt="The Tests tab with an assertion and a test script on the left, and passing results with variables set on the right"></p>

Assertions are a simple table (expression, operator, value) for the common checks. Anything more goes in a test script. After a send, the Tests tab of the response shows what passed and failed, and which variables the scripts set.

### Collection runner

The runner sends the requests of a collection (or a folder) in order, checks their assertions and tests, and shows the results. It can:

- repeat a run for any number of iterations, or run once per row of a CSV or JSON data file (the columns become variables)
- wait between requests
- include or exclude requests by tag
- stop at the first failure
- keep the response bodies, and let a script skip or repeat requests
- save a report as JSON, JUnit or HTML

The last 20 runs of each collection are kept. Requests that stream (server-sent events) are skipped by the runner.

<p align="center"><img src="docs/screenshots/runner.png" alt="The runner after a run: seven requests, all tests passed"></p>

### GraphQL

GraphQL requests have their own editor with a query pane, a variables pane, syntax highlighting and an optional schema explorer that reads the schema through introspection.

<p align="center"><img src="docs/screenshots/graphql.png" alt="A GraphQL request with its query and variables and the JSON response"></p>

### Import, export and code generation

- **Import** reads Postman collections (v2.1), Postman environments, OpenAPI 3 and Swagger 2 documents, Bruno environments and cURL commands, from a file, a pasted text or an address.
- **Export** saves a collection as a zip (without its ignored files), and an environment as a file, with or without its secrets.
- **Generate code** turns a request into a snippet in 26 targets, among them cURL, HTTPie, Wget, JavaScript (fetch, axios, XHR), Node, Python, Go, Java, Kotlin, C#, PHP, Ruby, Swift, Objective-C, C, PowerShell and R. Variables can be filled in or left as they are, and secrets stay hidden unless you ask to show them.

<p align="center">
  <img src="docs/screenshots/import.png" alt="The Import dialog" width="49%">
  <img src="docs/screenshots/code.png" alt="The Generate code dialog showing a cURL command" width="49%">
</p>

### History and cookies

Every send is recorded in a global history that you can search, across all collections. Response bodies are kept on disk next to the history (how much is kept is a setting). Cookies are stored per domain, sent back automatically, and can be viewed and cleared from the cookie jar.

### Network settings

Rivet has defaults for timeout, redirects, TLS verification and HTTP version, and each request can override them. The proxy can be off, the system proxy, or a manual one (with a bypass list). For HTTPS you can add a custom certificate authority, client certificates, and per-host exceptions. The status bar always shows whether TLS verification is on and which proxy is in use.

### Look and feel, and extending Rivet

- Light, dark or follow the system, with 13 themes. You can drop your own theme as a JSON file in the themes folder.
- A command palette (`Cmd+K`) searches requests, collections, environments and every command, and every command can be given its own shortcut in Settings.
- Plugins are folders with a `plugin.json` that can add themes, stylesheets, status bar items and commands. A plugin runs no code, everything it does is declared in the manifest. See [docs/plugins.md](docs/plugins.md).
- The response can sit beside the request or below it, and the font size, editor options and animations are all settings.

<p align="center">
  <img src="docs/screenshots/palette.png" alt="The command palette" width="49%">
  <img src="docs/screenshots/appearance.png" alt="The Appearance settings with the theme list" width="49%">
</p>

<p align="center"><img src="docs/screenshots/request-dark.png" alt="The same request view in the dark theme"></p>

### What Rivet leaves out

Rivet is deliberately small. There is no git interface (collections are plain folders, so use git from outside), no workspaces, accounts or sharing, no hosted mock servers or monitors, no AI assistant, and no load testing. Not yet in this version, and planned in the design: WebSocket and gRPC requests, OAuth 1.0, Bruno's older `.bru` files, and importing Insomnia and HAR files. [rivet.plan.md](rivet.plan.md) has the full list and the reasons.

### Where things are stored

| Path | Content |
|---|---|
| Your collection folders (default parent `~/Library/Rivet`) | `opencollection.yml`, one `.yml` file per request, an `environments/` folder, `.env` |
| `~/Library/Application Support/rivet/rivet.db` | Settings, open collections, tabs and drafts, history, runs, cookies |
| `~/Library/Application Support/rivet/environments/` | Global environments |
| `~/Library/Application Support/rivet/responses/` | Response bodies kept by the history |
| `~/Library/Application Support/rivet/themes/` | Your own themes, as JSON |
| `~/Library/Application Support/rivet/plugins/` | Plugins |
| `~/Library/Application Support/rivet/logs/` | `rivet.log` |
| Keychain, service `rivet` | Secret variables, OAuth tokens, proxy and certificate passwords |

## Building from source

Rivet is a Go program with an Angular frontend, packaged as a macOS app by Wails v3. You need a Mac to build it, because the window and the Keychain code are native.

### What you need

| Tool | Version | Why |
|---|---|---|
| macOS | 13 or later | The app targets macOS 13 and uses the system WebKit view, the Keychain and the system proxy settings |
| Xcode Command Line Tools | any recent one | The C compiler and linker for cgo (Wails uses native macOS code). Install with `xcode-select --install`. The full Xcode app is not needed |
| Go | 1.26 or later | The backend (`go.mod` says `go 1.26.0`) |
| Node.js | 22.22.3 or later in the 22 line, 24.15 or later, or 26+ | Builds the Angular frontend. These are the versions Angular 22 accepts |
| npm | comes with Node | Installs the frontend packages |
| Wails v3 CLI | v3.1.0 | Runs the build tasks (it includes the task runner), generates the bindings and the app bundle |

Install the Wails CLI with Go and make sure `~/go/bin` is on your `PATH`:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
export PATH="$PATH:$HOME/go/bin"
```

You do not need to install a separate Task tool, `wails3 task` is built in. Optional: [golangci-lint](https://golangci-lint.run/) if you want to run `wails3 task lint`.

The Go modules (Wails, goja, the pure Go SQLite driver `modernc.org/sqlite`, the AWS signing code, NTLM and others) are downloaded by Go the first time you build. The frontend packages (Angular, CodeMirror 6, `httpsnippet-lite` for code generation, Phosphor icons, `marked` and others) are installed by npm. Nothing else is needed at run time: the script libraries are bundled inside the app, and SQLite is part of the Go build, so there is no database to install.

### Build and install

```bash
git clone <this repository>
cd rivet
./build.sh
```

`build.sh` runs `wails3 task package`, checks the code signature, quits a running Rivet if there is one, and moves `Rivet.app` into `/Applications`. Add `--open` to start it afterward, or set `INSTALL_DIRECTORY=/some/folder` to install somewhere else.

The packaging task signs the app ad hoc (no Apple Developer account involved). It is not notarized, so macOS may ask you to confirm the first launch of a build you made yourself.

### Build for Windows

You can build the Windows version from the Mac, no Windows machine needed:

```bash
./build-windows.sh                # bin/Rivet.exe and bin/Rivet-windows-amd64.zip
./build-windows.sh --arm64        # the same for Windows on Arm
./build-windows.sh --installer    # also builds the installer (needs makensis: brew install makensis)
```

On Windows itself, install Go, Node and `wails3`, then run `wails3 task windows:build` (or `wails3 task windows:package` for the installer). The app needs the Microsoft WebView2 runtime, which Windows 11 includes; the installer downloads it for Windows 10 if it is missing.

### Other commands

```bash
wails3 task dev           # run with hot reload
wails3 task test          # Go tests and frontend tests
wails3 task build         # build the binary into bin/Rivet
wails3 task package       # build bin/Rivet.app without installing it
wails3 task bindings      # regenerate the TypeScript bindings after changing a bound Go method
wails3 task lint          # golangci-lint and the frontend formatting check
wails3 task format        # gofmt and prettier
```

If you run a plain `go build` or `go test` on macOS, set the deployment target so the linker does not warn (the Taskfile sets these for you):

```bash
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0
```

### A throwaway profile

To try things without touching your real data or your Keychain, point Rivet at a temporary folder and keep the secrets in memory:

```bash
RIVET_DATA_DIRECTORY=/tmp/rivet-test RIVET_MEMORY_SECRETS=1 wails3 task dev
```

### Working on the interface in a browser

Build the frontend, build the backend in Wails server mode, and open <http://localhost:8431>:

```bash
cd frontend && npx ng build && cd ..
go build -tags server -o bin/rivet-server .
RIVET_DATA_DIRECTORY=/tmp/rivet-test RIVET_MEMORY_SECRETS=1 WAILS_SERVER_PORT=8431 ./bin/rivet-server
```

Native dialogs (choose a folder or file) do not open in server mode, so type the path instead.

### Code layout

Go: `src/app` wires everything together, `src/features` has one slice per concern (collections, environments, sending, scripting, oauth, network, cookies, history, runner, importing, exporting, graphql, tabs, themes, plugins, updates and more), `src/domain` holds the shared types, and `src/shared` holds the OpenCollection codec, interpolation, the HTTP transport, request signing, the database, the event bus and the secret store. Frontend: signal stores in `frontend/src/app/core`, one folder per screen in `frontend/src/app/features`. Read [docs/conventions.md](docs/conventions.md) before changing code.

The script libraries keep their own licenses, listed in [THIRD_PARTY_NOTICES.txt](src/features/scripting/libraries/THIRD_PARTY_NOTICES.txt).

## License

MIT, see [LICENSE](LICENSE).
