# Rivet - Plan

Status: draft for review, 2026-12-18. Nothing is built yet. Open questions 1, 2, 3, 5 and 6 are answered (section 17).

Working title: **Rivet** (binary and data folder `rivet`).

A local desktop API client in the style of Postman and Bruno, built on the same structure as [Overdrive](https://github.com/on-overdrive/overdrive) (Go + Wails v3 backend, Angular frontend, local-first, themeable). The target is Bruno's feature set without its Git features, in a cleaner and lighter window.

## Contents

1. Summary
2. Goals and non-goals
3. Market research
4. What we take from Overdrive
5. Concepts
6. Feature specification
7. UI specification (with mockups)
8. Data model
9. Settings and configuration
10. Backend architecture
11. Frontend architecture
12. Keyboard shortcuts and commands
13. Errors and edge cases
14. Security and privacy
15. Testing
16. Build, packaging and milestones
17. Risks and open questions
18. Sources

---

## 1. Summary

**What it is.** One window. Collections of requests in a tree on the left, open requests as tabs, the request on one side and its response on the other. Environments and variables, auth with inheritance, JavaScript scripts and tests, a collection runner, import from Postman and friends, code generation.

**Why build it.** Bruno has the right idea (collections are plain files on your disk, no account), but it is an Electron app with a growing platform around it (workspaces, mock servers, AI, apps, a paid tier for data-driven runs and reports, telemetry on by default). Postman needs an account for anything past a single request. The research in section 3 found room for a client that keeps Bruno's file format and scripting, drops the platform, and is small and fast.

**How it is built.** Fork the Overdrive skeleton (it is MIT licensed): the Wails v3 application bootstrap, the SQLite and migrations layer, the key/value settings table, the Keychain secret store, the event bus, the theme and plugin systems, the settings page, the command palette, the code editor and the shell layout. Replace the agent and git features with new feature slices for collections, the HTTP engine, variables, auth, scripting, the runner, history and import.

**Key decisions made in this plan** (each can be changed, they are listed again in section 17):

| Decision | Choice | Why |
|---|---|---|
| Collection storage | Plain folders of [OpenCollection](https://spec.opencollection.com/) YAML files, the format Bruno writes by default since v4 | A collection made in Bruno opens in Rivet and the other way around. No lock-in, readable diffs, and coding agents can read and write the files |
| Bruno's older `.bru` format | Not in v1. Import by converting to YAML comes in v1.1. Never edited in place | Bruno has deprecated it, with support ending in January 2028, and I have no `.bru` collections to bring over |
| Script API | The same `bru`, `req`, `res`, `test` and `expect` as Bruno | Scripts written for Bruno run unchanged. Postman scripts are translated on import, as Bruno does |
| Script engine | A JavaScript engine inside the Go backend, sandboxed. No Node, no npm packages in v1 | Matches Bruno's default "Safe Mode". Running arbitrary Node code is a different risk level (open question 3) |
| HTTP engine | Go's `net/http` in the backend | No browser limits (CORS, forbidden headers), real connection timing, proxies and client certificates under our control |
| Protocols | v1: HTTP/REST, GraphQL, server-sent events. v1.1: WebSocket and gRPC | The research says these cover nearly everything people ask for. Socket.IO and MQTT are out |
| Secrets | macOS Keychain. Never in collection files, never in the database | Overdrive's pattern. Bruno also keeps secret values out of the files |
| App settings | Overdrive's pattern: `settings` table, `localStorage`, Keychain, files, tables (section 9) | The request |
| Tabs | Shared across collections | Bruno scopes tabs to one collection, and users ask for this ([#5807](https://github.com/usebruno/bruno/issues/5807)) |
| History | Global, searchable, kept in SQLite | Listed as daily use for Postman. Bruno's is per collection and not searchable ([#6742](https://github.com/usebruno/bruno/issues/6742)) |
| Runner | Data files (CSV, JSON) and reports are included | They are paid features in Bruno, and a top reason people leave Postman and Thunder Client |
| Left out | Git UI, workspaces, accounts, sync, telemetry, AI, mock servers, Bruno "Apps", OpenAPI sync and designer, docs site generation, secret manager integrations, a CLI | "Simple and clean, no need for a million options". Section 6.28 gives the reason for each |
| Platform | macOS first. The code stays cross-platform | It is what I use. Windows and Linux need a real credential store first (section 14) |

---

## 2. Goals and non-goals

### Goals

- Send a request within five seconds of launching: type a URL or paste a cURL command, press `Cmd+Enter`.
- Open a Bruno (YAML) collection folder and work in it without converting anything, and leave it in a state Bruno can still open.
- Cover what Bruno's open source edition does for REST and GraphQL: variables in six scopes, environments, auth with inheritance, pre-request and post-response scripts, assertions, tests, a runner, cookies, proxy, client certificates, import and export, code generation.
- Keep the window quiet. One request and one response on screen. Every other feature is one click or one shortcut away and stays out of the way until then.
- Stay fast with large things: a collection with thousands of requests, a response of hundreds of megabytes.
- Look and behave like Overdrive: dark and light, themes, command palette, rebindable shortcuts, plugins.
- No account, no sync, no telemetry. Nothing leaves the computer except the requests the user sends.

### Non-goals (v1)

- No Git interface (the request says to ignore it). Collections are plain folders, so Git, Dropbox or anything else works on them from outside.
- No team features: workspaces, roles, comments, sharing links.
- No hosted anything: sync, mock servers, monitors, scheduled runs, published documentation.
- No AI assistant, no MCP server, no agent plugins.
- No load or performance testing.
- No API design tools (OpenAPI editor, spec sync).
- No Node "developer mode" for scripts and no npm packages.
- No command line runner. Bruno's own `bru` CLI should be able to run a Rivet collection, because the files are the same format. That is untested.

---

## 3. Market research

Done on 2026-12-18 from the vendors' own documentation, source code, pricing pages and changelogs, plus Hacker News, Reddit and GitHub issues. Section 18 lists the sources. Points I could not confirm on a primary source are marked "unverified".

### 3.1 Bruno today (the product we match)

| Fact | Detail |
|---|---|
| Version | 4.4.0. MIT license, about 48.9k GitHub stars |
| Stack | Electron (about v43), React 19, Redux Toolkit, CodeMirror 5. Requests are sent from the Electron main process with axios. Scripts run in QuickJS (Safe Mode) or a Node VM (Developer Mode) |
| Storage | A collection is a folder. Since v4 the default is OpenCollection YAML: `opencollection.yml` at the root, `folder.yml` per folder, one `.yml` file per request, `environments/<name>.yml`. The older `.bru` language (`bruno.json`, `collection.bru`, `*.bru`) is deprecated and support ends in January 2028. A collection cannot mix the two |
| Request types | HTTP/REST (with custom methods and SSE streaming), GraphQL, gRPC, WebSocket. SOAP is an HTTP request with an XML body. No Socket.IO ([#5887](https://github.com/usebruno/bruno/issues/5887)), no MQTT ([#6511](https://github.com/usebruno/bruno/issues/6511)), no GraphQL subscriptions ([#5801](https://github.com/usebruno/bruno/issues/5801)) |
| Request tabs | Params, Body, Headers, Auth, Vars, Script, Assert, Tests, Docs, App, Settings |
| Auth | No Auth, Inherit, Basic, Bearer, Digest, API Key, AWS Sig v4, NTLM, OAuth 1.0, OAuth 2.0, WSSE, Akamai EdgeGrid (beta) |
| Variables | Global environment, collection, environment, folder, request, runtime, prompt (`{{?question}}`), process env (`{{process.env.NAME}}` from a `.env` file), about 120 dynamic variables (`{{$randomInt}}`), OAuth 2.0 tokens (`{{$oauth2.<id>.access_token}}`). Typed values since v4.0. Environments can inherit from a parent since v4.2 |
| Scripts | `bru`, `req` and `res` objects, Chai `expect`, `test()`. Built-in libraries in Safe Mode: axios, chai, moment, uuid, nanoid, crypto-js, tv4, jsonwebtoken, atob, btoa. Two execution orders ("sandwich" and "sequential") |
| Runner | Delay, iterations, tag filters, reorder, flow control from scripts. Data files and parallel runs need Pro. HTML reports need Ultimate |
| Import | Bruno, Postman collection v2.1 and environments, Insomnia v4 and v5, OpenAPI 2 and 3, WSDL, cURL. Not HAR ([#1636](https://github.com/usebruno/bruno/issues/1636)), not `.http` files (declined in July 2026) |
| Export | Bruno collection, Postman collection, OpenAPI 3 |
| Code generation | The `httpsnippet` library, about 35 language and client pairs |
| Around the client | Workspaces, global search, cookies manager, dev tools panel (console, network, performance, terminal), response examples, per-collection history, mock servers (beta), "Apps" (HTML and JavaScript attached to a request), AI assistant (beta, bring your own key), OpenAPI sync, docs site generation, Git UI, secret manager integrations |
| Editions | Open Source $0, Pro $6, Ultimate $11, Enterprise $18 per user per month, billed yearly. The one-time "Golden Edition" was retired in December 2024 |
| Paid only | Git UI, data-driven runs, parallel runs (Pro). Reports, secret managers, Postman data-dump import (Ultimate). More than 2 workspaces and more than 5 OpenAPI syncs a month |

### 3.2 Postman today

| Fact | Detail |
|---|---|
| Version | v12 (March 2026): native Git, a "Local View" and "Cloud View", and a new multi-file YAML collection format (schema 3.0.0) that Newman cannot run |
| Account | Required for collections, environments and variables. Signed out, the "lightweight API client" can only send single requests and keep history. The offline Scratch Pad was removed in 2023 |
| Plans | Free (1 user), Solo $9, Team $19 per user per month, Enterprise by quote. Collection runs are unlimited on all plans since March 2026 |
| Client features | Any method, params, 13 auth types, body types (form-data, urlencoded, raw, binary, GraphQL), pre-request and post-response scripts (`pm.*`), tests, five variable scopes, about 115 dynamic variables, a local vault, runner with data files, response views (pretty, raw, preview, visualize), cookies, certificates, proxy, code snippets, history, console |
| Protocols | HTTP, GraphQL, gRPC, WebSocket, Socket.IO, MQTT, plus AI and MCP request types |
| Platform | Workspaces, mock servers, monitors, published docs, Flows, Spec Hub, API catalog, governance, Agent Mode, Postbot |
| Trust | In October 2026 the desktop app installed plugins into Claude Code and Codex for signed-in users without asking. Postman said in November it would make the opt-in clearer |

What a single developer uses from Postman every day, according to the threads read: the request builder, collections and folders, environments with `{{variables}}`, auth helpers with inheritance, a JSON viewer with search, history, cURL in and out, Postman and OpenAPI import, cookies, a little scripting to pass a token to the next request, and now and then the runner with a CSV file. Everything in the "Platform" row can be skipped.

### 3.3 Other clients

| Tool | Tech | Storage | Protocols | Price | Notes |
|---|---|---|---|---|---|
| [Insomnia](https://insomnia.rest/pricing) (Kong) | Electron | Local, Git or cloud per project | REST, GraphQL, gRPC, WebSocket, SSE | Free tier, Pro $12 per user per month | Polished. Lost trust in 2023 when v8 forced a login. Users still report login prompts in 2026 |
| [Yaak](https://yaak.app/pricing) | Tauri, Rust, React | Local, optional mirror to files, secrets through the OS keychain | REST, GraphQL, gRPC, WebSocket, SSE | Free for personal use. Work use $79 a year | Fast and simple. No pre and post scripts. People were surprised that work use is paid |
| [Hoppscotch](https://github.com/hoppscotch/hoppscotch) | Web, Tauri desktop | Browser storage, cloud sync, self-hosting | REST, GraphQL, WebSocket, SSE, Socket.IO, MQTT | Free, paid team plans | Web first. Few import formats |
| [HTTPie Desktop](https://httpie.io/desktop) | Desktop and web | Local, optional sync | HTTP | Still a public beta | Clean, but users describe it as stalled |
| [Thunder Client](https://www.thunderclient.com/pricing) | VS Code extension | Local in VS Code | REST, GraphQL | Free tier with caps, paid plans | Features moved behind a paywall over time |
| RapidAPI for Mac (Paw) | Native macOS | Local files | HTTP, GraphQL | Discontinued in September 2026 | Its users have no native successor |
| [Kreya](https://kreya.app/pricing/) | Desktop | Local project files | gRPC, REST, GraphQL, WebSocket | Free tier, scripting is paid | The best gRPC support |
| [Scalar](https://scalar.com/products/api-client) | Web, Electron | Local, watches an OpenAPI file | REST | Free, MIT | OpenAPI first, narrow |
| [Posting](https://github.com/darrenburns/posting) | Terminal | YAML files | HTTP, GraphQL, gRPC, SSE | Free, Apache 2.0 | Keyboard driven, terminal only |
| [JetBrains HTTP Client](https://www.jetbrains.com/help/idea/http-client-in-product-code-editor.html), [VS Code REST Client](https://github.com/Huachao/vscode-restclient) | Editor plugins | `.http` files | HTTP, GraphQL | Bundled or free | No collections UI |

Details in this table that the research could not confirm today: Insomnia's protocol list, Thunder Client's paid price, whether HTTPie Desktop is Electron.

### 3.4 What users expect from any client (table stakes)

These came up again and again. All are in v1.

- No login, works offline, no telemetry.
- Plain text storage, one file per request, readable in a diff. Called "the killer feature" in one Reddit thread.
- A layout close to Postman's, so switching costs nothing.
- Collections, folders, environments, and variables with the same names across environments.
- Auth helpers with inheritance: Bearer, Basic, API key, OAuth 2.0.
- A good JSON response viewer: formatting, folding, search, filter.
- cURL in (paste) and out (copy).
- Reliable Postman and OpenAPI import.
- Scripts or chaining to pass a value from one response to the next request, and simple assertions.
- A free local runner with CSV or JSON data.
- Dark mode. A view of the redirect chain. Cookies. Client certificates for those who need mutual TLS.

### 3.5 What people complain about

| Complaint | Where | What we do |
|---|---|---|
| Login walls and data held hostage | Postman 2023, Insomnia 2023 and again in 2026 | No account exists in the app |
| Memory use and slow start | Postman ("800 MB" is the usual figure), Bruno's 524 MB install, Electron in general | System webview through Wails. Overdrive's download is about 9 MB |
| Freezes with large collections | Bruno [#8562](https://github.com/usebruno/bruno/issues/8562), [#2416](https://github.com/usebruno/bruno/issues/2416) | Index on open, parse on demand, a virtual tree (section 10.3) |
| Freezes with large responses | Bruno [#10073](https://github.com/usebruno/bruno/issues/10073) (a 4.9 MB HTML body), [#5944](https://github.com/usebruno/bruno/issues/5944) | Bodies stream to disk. The editor gets at most the display limit (section 6.9) |
| Secrets synced to a vendor cloud | Postman, Insomnia | Keychain only |
| The runner or its data files behind a paywall | Postman (older plans), Thunder Client, Bruno | Included |
| Upsell banners and telemetry on by default | Bruno [#7222](https://github.com/usebruno/bruno/issues/7222), [#9943](https://github.com/usebruno/bruno/issues/9943) | Neither exists |
| Format churn | Bruno moved from `.bru` to YAML. Postman moved to a new YAML format in v12 | We adopt one published format and keep unknown keys when saving (section 8.2) |
| The value shown is not the value sent | A Bruno bug report on Hacker News | The Timeline tab always shows the exact bytes sent (section 6.10) |
| "The paywall will come" | Asked of every new client | Not a product. A personal tool under the MIT license (open question 9) |

Most-requested features that Bruno does not have yet, by reactions on open issues: translations, plugins, Vim mode, Socket.IO, HAR import, tabs across collections, jq filtering, GraphQL subscriptions, searchable history, split screen, remembering past runs. Rivet gets four of these from its design (plugins from Overdrive, tabs across collections, searchable history, remembered runs) and HAR import in v1.1.

### 3.6 Feature parity with Bruno

The request is to match Bruno as closely as possible, without the Git features. This table is the scope. "v1" is the first usable release, "v1.1" follows it, "Later" is wanted but not planned in detail, "No" is left out on purpose.

| Area | Bruno feature | Postman | Rivet |
|---|---|---|---|
| Storage | Collection as a folder of YAML files, one per request | No (cloud, or v12 Git format) | v1, same format |
| | `.bru` format | No | Import only (v1.1) |
| | Folders, nesting, drag to reorder, `seq` ordering | Yes | v1 |
| | Live reload when files change on disk | No | v1 |
| | Workspaces (`workspace.yml`) | Yes | No. One flat list of open collections |
| Requests | HTTP methods, custom methods | Yes | v1 |
| | Query and path parameters, bulk edit | Yes | v1 |
| | Headers, runtime headers that can be turned off | Yes | v1 |
| | Bodies: JSON, XML, text, SPARQL, form URL encoded, multipart form, file | Yes | v1 |
| | Per-request settings: URL encoding, redirects, timeout, tags | Yes | v1 |
| | SSE streaming response | Yes | v1 |
| | HTTP version choice (beta in Bruno) | Yes | v1: automatic, 1.1 or 2 |
| | GraphQL: query, variables, introspection, schema file, docs explorer | Yes | v1 |
| | GraphQL visual query builder | No | Later |
| | WebSocket with named messages | Yes | v1.1 |
| | gRPC: unary and streaming, reflection, proto files | Yes | v1.1 |
| | SOAP through XML bodies, WSDL import | Yes | XML bodies v1, WSDL import v1.1 |
| Auth | Inherit, none, Basic, Bearer, API key, Digest, OAuth 2.0, AWS Sig v4, NTLM, WSSE | Yes | v1 |
| | OAuth 1.0 | Yes | v1.1 |
| | Akamai EdgeGrid (beta) | Yes | No |
| | Inheritance from folder and collection | Yes | v1 |
| Variables | Global, collection, environment, folder, request, runtime scopes | Similar | v1 |
| | Dynamic variables (`$randomInt`, `$timestamp`, ...) | Yes | v1 |
| | Process env and `.env` files | No | v1 |
| | Prompt variables (`{{?text}}`) | No | v1 |
| | Typed values (number, boolean, object) | No | v1 |
| | Environment inheritance (`extends`) | No | v1 |
| | Environment colors, import, export, clone | Yes | v1 |
| | Secret variables | Vault | v1, in the Keychain |
| | Secret managers (Vault, AWS, Azure, Google, 1Password) | Paid | No |
| Scripts | Pre-request and post-response scripts at collection, folder and request level | Yes | v1 |
| | `bru`, `req`, `res` API | `pm` | v1, same names |
| | Safe Mode sandbox | Sandbox | v1, the only mode |
| | Developer Mode (Node, npm packages, file system) | Packages | No (open question 3) |
| | Sandwich and sequential script order | No | v1 |
| | Shared script files inside the collection | Packages | v1, local files only |
| Tests | Assert tab with operators | No (scripts only) | v1 |
| | `test()` and Chai `expect` | Yes | v1 |
| Response | JSON, XML, HTML, raw, hex views, preview | Yes | v1 |
| | JSONPath filter | No | v1, plus XPath for XML |
| | Save to a file, copy, clear | Yes | v1 |
| | Large response guard | 50 MB limit | v1 |
| | Response examples | Yes | v1.1 |
| | Timeline with network timing | Console | v1 |
| | History | Yes | v1, global and searchable |
| | Cookies manager | Yes | v1 |
| Runner | Iterations, delay, tags, reorder, flow control | Yes | v1 |
| | CSV and JSON data files | Yes | v1 (paid in Bruno) |
| | Reports: JSON, JUnit, HTML | Partial | v1 (HTML is paid in Bruno) |
| | Parallel runs | Paid | v1.1 |
| | Past runs remembered | Yes | v1 |
| | CLI | Yes | No. Bruno's CLI may work on the same files |
| Import | Postman collection v2.1 and environments | n/a | v1, with script translation |
| | cURL | Yes | v1 |
| | OpenAPI 2 and 3 | Yes | v1 |
| | Insomnia v4 and v5 | Yes | v1.1 |
| | WSDL | Unverified | v1.1 |
| | HAR | Unverified | v1.1 (Bruno does not have it) |
| | Postman data dump | n/a | Later |
| Export | Collection (it already is a folder), zip | Yes | v1 |
| | Postman collection | Yes | v1.1 |
| | OpenAPI | Yes | Later |
| Other | Code generation | Yes | v1 |
| | Markdown docs on collection, folder and request | Yes | v1 |
| | Docs site generation | Hosted | No |
| | Proxy: off, manual, system | Yes | v1 |
| | Proxy auto-config (PAC) | Yes | v1.1 |
| | Custom CA and client certificates | Yes | v1 |
| | Themes, fonts, zoom | Limited | v1 (Overdrive's theme system) |
| | Rebindable shortcuts | Yes | v1 |
| | Global search | Yes | v1, the command palette |
| | Auto save | Yes | v1, off by default |
| | Preview tabs, restore tabs on launch | Yes | v1 |
| | Plugins | No | v1, Overdrive's plugin system |
| | Translations | No | The i18n layer comes with Overdrive. English only at first |
| | Mock servers, Apps, AI assistant, MCP server, OpenAPI sync, API spec designer, Git UI, telemetry | Mostly yes | No |

### 3.7 Where this app can be different

1. **Same files as Bruno, a fraction of the weight.** No Electron. A user can move between the two apps on the same folder.
2. **Everything on one level.** Tabs from any collection side by side, one history, one search.
3. **Nothing to sell.** Data files, reports and the runner are simply there. No banner, no trial, no telemetry.
4. **What is sent is what is shown.** The Timeline is the record of the bytes on the wire, with secrets shortened only in the display.
5. **Large things do not freeze it.** Streaming to disk and a virtual tree are part of the design, not fixes added later.
6. **Customizable the Overdrive way.** Themes as JSON files, plugins, every command in a palette with a rebindable shortcut.
7. **Friendly to coding agents.** The collection is plain YAML in a folder. An agent can add a request by writing a file, and the app shows it at once.

### 3.8 Defaults chosen from the research

| Setting | Postman | Insomnia | Bruno | Rivet |
|---|---|---|---|---|
| Request timeout | 0 (no limit, unverified) | 30 s | 30 s in the docs, `0` in sample files | 30 s, 0 means no limit |
| Follow redirects | On | On | On | On |
| Maximum redirects | 10 (unverified) | 10 (unverified) | 5 | 5 |
| TLS verification | On | On | On | On |
| Cookie jar | On | On | On | On, with a viewer |
| Largest response shown | 50 MB | - | A "Max Preview Size" setting | 10 MB, the rest is saved to disk |
| URL encoding | On | - | On | On |
| Headers always sent | User-Agent, Accept, Accept-Encoding, Connection, Cache-Control, Postman-Token, Host | - | User-Agent, Accept, Accept-Encoding, Connection, Host, request-start-time | User-Agent, Accept, Accept-Encoding, Host. No tracking header |
| System proxy | On | - | On since v3.1 | On |
| Telemetry | On | - | On | Does not exist |

---

## 4. What we take from Overdrive

Overdrive was reviewed at commit `e33df1e` (release 0.25.0) in `~/Work/misc/overdrive`. It is MIT licensed, so its code can be copied with the license notice kept.

### 4.1 How Overdrive is put together

| Layer | What Overdrive does | Reference |
|---|---|---|
| Stack | Go 1.26, [Wails v3](https://v3.wails.io/) (system webview, no bundled Chromium, about a 9 MB download), Angular 22 (zoneless, standalone components, signals), SQLite through the pure Go `modernc.org/sqlite` driver (no cgo) | [go.mod](https://github.com/on-overdrive/overdrive/blob/main/go.mod), [package.json](https://github.com/on-overdrive/overdrive/blob/main/frontend/package.json) |
| Entry point | `main.go` embeds `frontend/dist` and calls `app.Run`. Subcommands of the same binary run without a window | [main.go](https://github.com/on-overdrive/overdrive/blob/main/main.go) |
| Layout | Vertical feature slices. `src/features/<name>` owns its model, its repository and the service bound to the frontend. `src/domain` holds entities shared by several features. `src/shared` holds helpers without business rules. `src/app` only wires things together | [docs/conventions.md](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md) |
| Rule | A feature never imports another feature. It declares the interface it needs, and `src/app` supplies an adapter | [src/app/services.go](https://github.com/on-overdrive/overdrive/blob/main/src/app/services.go) |
| Frontend calls | Every exported method of a bound Go service becomes a typed TypeScript function. The generated bindings in `frontend/bindings` are committed and rebuilt with `wails3 task bindings` | [Taskfile.yml](https://github.com/on-overdrive/overdrive/blob/main/Taskfile.yml) |
| Events | Features publish on an in-process event bus. `src/app/event_bridge.go` forwards every event to the frontend under the same name. Event payload types are registered so the bindings are typed | [eventbus.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/eventbus/eventbus.go), [event_registry.go](https://github.com/on-overdrive/overdrive/blob/main/src/app/event_registry.go) |
| Errors | `shared/failures` defines a `Failure` with a `kind` and a user message, serialised as JSON in the error text. The frontend reads it with `readFailure` and reacts to the kind | [failures.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/failures/failures.go) |
| Database | One SQLite file in the user configuration folder, WAL mode, one connection, numbered `.sql` migrations embedded in the binary and applied in order | [database.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/database/database.go) |
| Files on disk | `applicationpaths` resolves everything under `os.UserConfigDir()/overdrive` (on macOS `~/Library/Application Support/overdrive`), or under the folder an environment variable names | [applicationpaths.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/applicationpaths/applicationpaths.go) |
| Secrets | A `secrets.Store` interface with `Get`, `Set`, `Delete`. On macOS it calls `/usr/bin/security` to use the login Keychain. Elsewhere it writes a file only the user can read | [secrets.go](https://github.com/on-overdrive/overdrive/blob/main/src/shared/secrets/secrets.go) |
| Frontend layout | `core/` (runtime bridge, theme, shortcuts, app-wide stores), `shared/` (presentational components), `features/<name>/` (components plus a signal store) | [docs/conventions.md](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md) |
| State | Signal stores (`@Injectable({ providedIn: 'root' })` classes holding `signal`s). Components read stores and emit outputs, stores call the backend and subscribe to runtime events | [ssh-connections-store.ts](https://github.com/on-overdrive/overdrive/blob/main/frontend/src/app/core/integrations/ssh-connections-store.ts) |
| Shell | A CSS grid: title bar (52 px), sidebar (264 px, resizable, can go compact), main area, optional side panel, optional bottom panel, status bar (32 px). Dialogs are loaded on first use with `@defer` | [workspace-shell.html](https://github.com/on-overdrive/overdrive/blob/main/frontend/src/app/features/workspace-shell/workspace-shell.html) |
| Look | Design tokens as CSS custom properties in `styles.css` ("graphite"): colors, a 4 px spacing grid, three radii, two shadows, system sans font, JetBrains Mono, Phosphor icons bundled as a font | [styles.css](https://github.com/on-overdrive/overdrive/blob/main/frontend/src/styles.css) |
| Themes | JSON files that override tokens. Bundled, user (a themes folder) and plugin themes. One theme is remembered per appearance (light, dark) | [docs/plugins.md](https://github.com/on-overdrive/overdrive/blob/main/docs/plugins.md) |
| Plugins | A folder with a `plugin.json`. Version 1 is declarative (themes, stylesheets, status bar items, commands). Version 2 runs code in sandboxed frames behind permissions the user approves | [docs/plugins.md](https://github.com/on-overdrive/overdrive/blob/main/docs/plugins.md) |
| Commands | A `CommandRegistry` holds every command with an identifier, a title, a group and a default shortcut. The palette (`Cmd+K`) lists them, the settings let the user rebind them | [command-registry.ts](https://github.com/on-overdrive/overdrive/blob/main/frontend/src/app/core/shortcuts/command-registry.ts) |
| Updates | The Wails updater checks GitHub releases, downloads in the background and applies on restart, with the changelog shown first | [src/features/updates](https://github.com/on-overdrive/overdrive/tree/main/src/features/updates) |
| Conventions | Full words, no abbreviations (`configuration`, not `cfg`). Small components (about 150 lines). No magic values. Tests next to the code, table-driven for parsers. Conventional Commits | [docs/conventions.md](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md) |

### 4.2 The settings pattern (the one we follow)

Overdrive has no settings file and no settings struct. It has five places where configuration lives, each for a different kind of thing:

1. **Preferences: the `settings` table.** A two-column key/value table (`key TEXT PRIMARY KEY, value TEXT NOT NULL`) behind a tiny repository with `Get(key)` and `Set(key, value)` ([repository.go](https://github.com/on-overdrive/overdrive/blob/main/src/features/settings/repository.go)). Each feature declares its own `SettingsStore` interface and its own key constants, named `<feature>.<setting>` (for example `updates.automatic`), and exposes typed getters and setters on its service (`AutomaticChecks()`, `SetAutomaticChecks(bool)`) that parse the text and fall back to a default when the key is missing ([preferences.go](https://github.com/on-overdrive/overdrive/blob/main/src/features/updates/preferences.go)). There is no central list of settings and no migration when a setting is added.
2. **View preferences: `localStorage`.** Things that only concern the window: appearance (light, dark, system), the chosen theme per appearance, panel widths, whether a panel is open, keyboard shortcut overrides. Keys are named `overdrive.<name>`.
3. **Secrets: the Keychain.** Tokens are stored through `secrets.Store` under a name, never in the database.
4. **User content: files and folders.** Themes (`themes/*.json`), plugins (`plugins/<identifier>/`), scripts (`scripts.json`). The user can edit them by hand or drop new ones in.
5. **Entities: their own tables.** Saved SSH connections are rows in `ssh_connections`, with a repository, a service (`Connections`, `SaveConnection`, `DeleteConnection`, `TestConnection`, `TestSettings`) and a frontend store.

The settings screen is a page that covers the window under the title bar: a 240 px navigation with a search field and grouped sections on the left, one section on the right as cards of rows (label and hint on the left, control on the right). Every control applies at once. There is no Save button. The search matches section names and the labels of individual settings.

Section 9 maps every setting of this app onto these five places.

### 4.3 What we copy, change and drop

| Overdrive part | Action |
|---|---|
| `main.go`, `src/app` (application, services, lifecycle, event bridge, event registry, single instance) | Copy, then cut down to our services |
| `src/shared/applicationpaths`, `database`, `eventbus`, `failures`, `secrets`, `runtimeguard`, `executablelookup` | Copy. Rename the data folder and add our failure kinds |
| `src/features/settings`, `themes`, `plugins`, `updates`, `windowchrome` | Copy. Plugins lose the agent and context profile contributions |
| `src/features/notifications` | Copy the system notification and history parts only |
| `src/features/files` | Use as the model for reading and searching a folder tree. It becomes the base of `collections` |
| `src/features/sshconnections` | Use its gatekeeper (a backend call that waits for the user's answer through an event) as the model for our prompts: untrusted certificate, prompt variables, OAuth |
| Agents, tasks, worktrees, terminals, diffs, source control, reviews, bots, usage, schedules, Jira, Linear, dictation, command line | Drop |
| Frontend `core/runtime`, `core/theme`, `core/dialogs`, `core/shortcuts`, `core/plugins`, toast store | Copy |
| Frontend `shared/` generic components (icon, icon button, dialog frame, segmented control, select menu, combobox, resize handle, tab strip, empty state, keyboard hint, i18n) | Copy |
| Frontend `shared/code-editor` and `merge-editor` (CodeMirror 6) | Copy and extend: JSON, XML, GraphQL and JavaScript modes, variable highlighting, autocomplete, read-only response mode |
| Frontend settings shell (dialog, navigation, search, appearance, fonts, motion, keyboard shortcuts, notifications, plugin list, update card) | Copy, replace the sections |
| Frontend workspace shell, title bar, status bar, sidebar frame, command palette, toast stack, context menu, confirmation and prompt dialogs, update dialog, bottom panel | Copy, replace the content |
| `build/` (Taskfiles, macOS, Windows and Linux packaging, release script), `.github/workflows`, `.golangci.yml`, `.editorconfig` | Copy and rename |

Three things Overdrive already has that matter more here than in the other two plans: CodeMirror 6 with a wrapper component (the editor is half of this app), a tab strip with reordering and context menus, and `marked` for rendering Markdown (request and collection docs). `go.yaml.in/yaml/v3` is already a dependency, which is what the collection files need.

---

## 5. Concepts

| Term | Meaning |
|---|---|
| Collection | A folder on disk with an `opencollection.yml` file at its root. Holds folders, requests, environments, and settings that every request in it inherits |
| Folder | A sub-folder of a collection. May hold a `folder.yml` with headers, auth, variables, scripts and docs that everything inside it inherits |
| Request | One `.yml` file: a method, a URL, parameters, headers, a body, auth, variables, scripts, assertions, tests, docs and settings. Types: HTTP, GraphQL, and in v1.1 WebSocket and gRPC |
| Scratch request | A request that is not in any collection. Lives in the app database until it is saved to a collection or closed |
| Environment | A named set of variables that belongs to a collection (`environments/<name>.yml`). One is active per collection |
| Global environment | An environment that belongs to no collection. One is active at a time and applies to every request |
| Variable | A named value used as `{{name}}`. Looked up through the scopes in a fixed order (section 6.4) |
| Runtime variable | A variable set by a script or a "from the response" rule. Kept in memory until the app quits |
| Secret | An environment variable whose value is kept in the Keychain. The environment file records only its name |
| Inheritance | A request takes headers, auth, variables, scripts and tests from its folders and its collection, nearest first |
| Script | JavaScript that runs before the request is sent or after the response arrives |
| Assertion | One row: an expression, an operator and a value, checked after the response. No code |
| Test | A named JavaScript function with `expect` calls, run after the response |
| Run | One execution of a folder or collection by the runner, with its results |
| History entry | A record of one request as it was sent, with its response |
| Example | A saved response attached to a request, for documentation (v1.1) |
| Tab | An open request, collection, folder or runner. The preview tab is the one reused by single clicks |
| Timeline | The exact exchange for one send: every request and response on the wire, with timing |

---

## 6. Feature specification

Each feature has a short code used in the rest of the document, and the release it belongs to.

### 6.1 Collections and files (F-COLL, v1)

| Item | Behavior |
|---|---|
| New collection | Name and a parent folder (default `~/Library/Rivet`, a setting). Creates `<parent>/<name>/opencollection.yml`. The folder name is the name with unsafe characters replaced by `-` |
| Open a collection | A folder picker, or a folder dropped on the window. A folder with `opencollection.yml` opens as it is. A folder with `bruno.json` (the `.bru` format) offers to convert it into a new folder beside it, and leaves the original alone (v1.1; until then it says the format is not supported yet) |
| Registry | The app remembers which collections are open, their order and whether they are expanded (table `collections`). The collection itself knows nothing about the app |
| Close | Removes the collection from the sidebar. The folder is not touched |
| Delete | Moves the folder to the Trash after a confirmation that names the folder path and the number of requests |
| One file per request | `<folder>/<request name>.yml`. The display name lives in the file (`info.name`), so it can hold any characters. The file name is derived from it and kept unique in its folder |
| Rename | Changes `info.name` and renames the file. Tabs, history links and runner orders follow, because they refer to requests by a path relative to the collection and are updated in the same step |
| Ordering | `info.seq`, an integer, as in Bruno. Dragging rewrites the `seq` of the items in that folder only. Folders and requests sort together by `seq`, then by name |
| Move and copy | Within a collection: a file move. Across collections: a move after confirmation, because inherited auth and variables stay behind |
| Clone | A copy beside the original named "<name> copy", with the next `seq` |
| Writes | Atomic: write a temporary file in the same folder, then rename over the target. A failed write leaves the old file |
| Unknown keys | Anything in a file that Rivet does not understand is kept and written back unchanged (section 8.2). A request that uses a Bruno feature Rivet lacks is not damaged by saving it here |
| Live reload | The folder is watched. A file changed, added, removed or renamed outside the app shows up within about a second. If the changed file is open with unsaved edits, the "Changed on disk" dialog asks (section 7.22) |
| Ignored paths | `node_modules`, `.git` and the entries of the collection's ignore list are neither read nor watched |
| Missing folder | A collection whose folder is gone stays in the sidebar with a warning icon and two actions: Locate and Remove |
| Large collections | On open only the tree is indexed (name, type, method, `seq` of each file). A request is parsed in full when it is opened, run or searched by URL. Target: 5,000 requests open in under a second (a goal, not a measurement) |
| Auto save | A setting, off by default. When on, a request is written one second after the last edit |
| Scripts notice | The first time a collection that contains scripts is opened, a notice says so and offers "Open without running scripts" (section 14) |

### 6.2 Requests (F-REQ, v1)

| Item | Behavior |
|---|---|
| Methods | GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS, TRACE, CONNECT, and any custom method typed by the user |
| URL | `http://` is added when no scheme is given. Variables anywhere. Path parameters as `:name` segments. The query string and the Params table stay in step |
| URL encoding | On by default. Off sends the URL exactly as typed. Stored per request (`settings.encodeUrl`) |
| Query parameters | Name, value, description, enabled. Duplicates are allowed and sent in order |
| Path parameters | One per `:name` in the URL, with a value and a description |
| Headers | Name, value, description, enabled. Sent in the order listed, after the inherited ones |
| Headers Rivet adds | `User-Agent: rivet/<version>`, `Accept: */*`, `Accept-Encoding: gzip, deflate, br, zstd`, `Host`, and for a body `Content-Type` and `Content-Length`. Each is shown in the Headers tab and can be overridden or turned off per request, except `Host` and `Content-Length` |
| Inherited headers | Collection headers, then each folder's, then the request's. A later one with the same name replaces an earlier one |
| Body: none | No body and no `Content-Type` |
| Body: JSON | Text with variables. Sent as typed after variables are filled in. It is not re-serialised, so key order and number formats are kept. Comments are not stripped |
| Body: XML, Text, SPARQL | Text with variables. Content types `application/xml`, `text/plain`, `application/sparql-query` |
| Body: Form URL encoded | Rows of name, value, enabled. Encoded as `application/x-www-form-urlencoded` |
| Body: Multipart form | Rows of name, type (text or file), value or file paths, optional content type, enabled. Several files per row. The boundary is generated |
| Body: File | One file sent as the raw body, with a content type (guessed from the extension, editable). Read as a stream, so a multi-gigabyte upload does not load into memory |
| File paths | Stored relative to the collection when the file is inside it, absolute otherwise. Variables are allowed in a path. A missing file fails the send with a clear message before anything goes on the wire |
| Send and cancel | One send at a time per tab. Cancel closes the connection. Other tabs can send at the same time |
| Server-sent events | When the response is `text/event-stream`, events are shown as they arrive, one row each (event name, id, data), and Send stays as Cancel until the stream ends or is stopped. Post-response scripts and tests run when it ends |
| HTTP version | Automatic (HTTP/2 when the server offers it), or forced to 1.1 or 2. An app setting |
| Per-request settings | Follow redirects, maximum redirects, timeout, URL encoding, tags (section 7.6) |
| Tags | Free text labels stored in the request. Used by the runner to include or exclude requests. Tags on a folder apply to everything in it |
| Docs | Markdown stored in the request file |
| Copy as cURL | From the context menu and the palette, with variables filled in |

### 6.3 Scratch requests (F-SCRATCH, v1)

A new tab (`Cmd+T`) or the welcome screen's URL bar makes a request that is not in any collection. It has every request feature except inheritance, and it uses the global environment only. It is stored in the database (table `scratch_requests`) so it survives a restart. `Cmd+S` asks where to save it. Closing it deletes it after the usual unsaved-changes question. History entries open as scratch requests too.

### 6.4 Variables and environments (F-VAR, v1)

Scopes, from the one that wins to the one that loses. This is Bruno's order, from its variables overview:

| Order | Scope | Where it is stored | Set by |
|---|---|---|---|
| 1 | Runtime | Memory, until the app quits | `bru.setVar()`, "from the response" rows |
| 2 | Request | The request file | The Vars tab, "before the request" |
| 3 | Folder | `folder.yml`, nearest folder first | The folder tab |
| 4 | Environment | `environments/<name>.yml` of the collection | The environments dialog, `bru.setEnvVar()` |
| 5 | Collection | `opencollection.yml` | The collection tab, `bru.setCollectionVar()` |
| 6 | Global environment | `environments/<name>.yml` in the app data folder | The environments dialog, `bru.setGlobalEnvVar()` |

Bruno's JavaScript reference page puts collection above environment, which contradicts its own overview. Rivet follows the overview, and M0 checks what the Bruno app really does.

In the runner, the columns of the current data row sit above everything else.

| Item | Behavior |
|---|---|
| Syntax | `{{name}}`. Names may contain letters, digits, `_`, `-` and `.` |
| Where | URL, parameter and header names and values, every body type, auth fields, file paths, GraphQL variables, WebSocket messages, proxy and certificate fields of a collection |
| Nesting | A value may contain other variables. They are filled in repeatedly, with a guard against cycles (a cycle leaves the text as written and logs a warning) |
| Object paths | When a variable holds an object or array: `{{user.name}}`, `{{servers[0].port}}` |
| Typed values | A variable has a type: string (default), number, boolean, object. The type matters to scripts (`bru.getVar` returns a number) and to JSON bodies when the variable is used outside quotes |
| Undefined variable | Left as written (`{{name}}` goes on the wire), shown in red in the field, and logged as a warning in the console. This is Bruno's behavior, and it makes the mistake visible in the response |
| Dynamic variables | `{{$guid}}`, `{{$timestamp}}`, `{{$isoTimestamp}}`, `{{$randomUUID}}`, `{{$randomInt}}` and the rest of Bruno's `$random...` list (names, emails, addresses, colors, lorem text and so on, about 120 in all). A new value each time one is used |
| Process environment | `{{process.env.NAME}}`, read from a `.env` file in the collection folder. The file can be edited in the app. `bru.getProcessEnv("NAME")` in scripts |
| Prompt variables | `{{?Which customer?}}` asks the user when the request is sent. The same question asked twice in one request is asked once. The answer is not stored. The runner skips requests that use one |
| OAuth 2.0 tokens | `{{$oauth2.<token id>.access_token}}` reads a cached token (section 6.5) |
| Environments | Create, rename, clone, delete, color. One active per collection, remembered per collection in the app database. A collection can name a default environment, used the first time it is opened |
| Inheritance between environments | An environment can name one parent (`extends`). It gets the parent's variables, and its own win. Chains are allowed, loops are refused |
| Import and export | Bruno and Postman environment JSON files. Several files at once. A name that already exists asks: replace, keep both, skip. Export leaves secret values out unless the user turns that on for the export |
| Viewer | "Variables" in the palette shows every variable that applies to the focused request, with its value and scope, and which ones are overridden. Runtime variables can be cleared there |
| Set as variable | Select text in a field, then "Set as variable..." in the context menu: asks for a name and a scope, stores the value and replaces the selection with `{{name}}` |

### 6.5 Auth (F-AUTH)

| Mode | Fields | Release |
|---|---|---|
| Inherit | None. Uses the nearest folder that sets auth, else the collection, else nothing | v1 |
| No auth | None. Also stops inheritance | v1 |
| Basic | Username, password | v1 |
| Bearer token | Token | v1 |
| API key | Key, value, add to (header or query parameter) | v1 |
| Digest | Username, password. The first request gets the 401 challenge and the second answers it. Both appear in the Timeline | v1 |
| OAuth 2.0 | See below | v1 |
| AWS Signature v4 | Access key ID, secret access key, session token, service, region, profile name (reads `~/.aws/credentials` when set) | v1 |
| NTLM | Username, password, domain. The handshake uses one connection and appears in the Timeline | v1 |
| WSSE | Username, password | v1 |
| OAuth 1.0 | Consumer key and secret, token and secret, signature method (HMAC-SHA1, HMAC-SHA256, HMAC-SHA512, RSA-SHA1, RSA-SHA256, RSA-SHA512, PLAINTEXT), private key, add to (header, query, body), body hash, and the advanced fields (callback URL, verifier, timestamp, nonce, version, realm) | v1.1 |
| Akamai EdgeGrid | - | No |

OAuth 2.0 in detail:

| Item | Behavior |
|---|---|
| Grant types | Authorization code (with PKCE as a switch), client credentials, password credentials. Implicit in v1.1 |
| Fields | Callback URL, authorization URL, access token URL, refresh token URL, client ID, client secret, scope, state, username and password (password grant), "send the credentials" (in the request body or as a Basic auth header) |
| Token ID | A name for the cached token (default `credentials`). Requests that use the same token ID in the same collection share one token |
| Which token | The access token or the ID token |
| Add the token to | A header (prefix `Bearer` by default) or the URL (query key `access_token` by default) |
| Fetch a token when there is none | On by default |
| Refresh when it expires | Off by default, as in Bruno. Uses the refresh token when there is one |
| Extra parameters | Additional headers, query parameters and body fields for the authorization, token and refresh requests |
| Get a new token, Clear | Buttons in the token box |
| Authorization code flow | A separate small window loads the authorization URL. When it is redirected to the callback URL, the window closes and the code is exchanged. The callback URL is never really requested. A setting switches to the system browser with a local listener on `http://127.0.0.1:<port>/callback` instead (needed for providers that block embedded browsers). Whether Wails v3 lets the app watch navigation in a second window is unverified, see M0 |
| Token cache | Tokens are kept in the Keychain, per collection and token ID, with their expiry. They survive a restart |
| In scripts | `bru.getOauth2CredentialVar("$oauth2.<id>.access_token")` and `bru.resetOauth2Credential("<id>")` |
| In the Timeline | The token request and its response appear before the main request, with the secret and the token shortened |

Not covered: `client_assertion` (signed JWT client authentication). Bruno does not have it either ([#5205](https://github.com/usebruno/bruno/issues/5205)).

### 6.6 Secrets (F-SECRET, v1)

| Item | Behavior |
|---|---|
| Secret variables | An environment variable marked "Secret". The environment file gets `secret: true` and the name, never the value. The value goes to the Keychain |
| Where secrets can be used | Anywhere a variable can |
| Plain-text warning | When a password, token or client secret field holds literal text, a small note offers "Save as a secret variable", which creates the variable in the active environment and replaces the text with `{{name}}` |
| Display | Masked in tables, hover cards, the Timeline, the console, history, generated code and reports. A fixed list of sensitive headers (`Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, `X-Api-Key` and similar) is shortened in the same places |
| Sharing a collection | The folder holds no secret values. Someone else who opens it sees the secret variables as empty and fills in their own |
| Moving to another computer | Secret values do not move with the folder. Export an environment "with secrets" to carry them, or type them again |

### 6.7 Scripts (F-SCRIPT, v1)

| Item | Behavior |
|---|---|
| Where | Before the request and after the response, each at collection, folder and request level |
| Language | JavaScript with `async` and `await`. CommonJS `require` for the built-in libraries and for `.js` files inside the collection |
| Objects | `bru`, `req`, `res`, `test`, `expect`, `console`. Section 10.6 lists every method |
| Built-in libraries | The Safe Mode set from Bruno: `chai`, `moment`, `uuid`, `nanoid`, `crypto-js`, `tv4`, `jsonwebtoken`, `atob`, `btoa`, and `axios` (a small version that goes through Rivet's own HTTP engine, so proxy, certificates and the Timeline apply). Also `lodash` and `ajv`, which Bruno only offers in Developer Mode, because they are plain JavaScript and people expect them |
| Sandbox | No file system, no network except through `bru.sendRequest` and `axios`, no child processes, no access to the app. A script that runs longer than the limit (10 s, a setting) is stopped |
| Order: sandwich (default) | Before the request: collection, folders from the outside in, request. After the response: request, folders from the inside out, collection. Tests: request, folders, collection |
| Order: sequential | Every phase runs collection, folders, request |
| Choosing the order | Per collection, in the collection tab (stored as `extensions.bruno.scripts.flow`, the key Bruno uses) |
| Variables around scripts | "Before the request" variables are set before the first script. "From the response" variables and assertions are evaluated after the post-response scripts |
| Changing the request | A pre-request script can change the URL, method, headers, body, timeout and redirect limit of the request about to be sent |
| Changing the flow | `bru.setNextRequest`, `bru.runner.skipRequest`, `bru.runner.stopExecution` (in the runner), `bru.runRequest("Folder/Name")` and `bru.sendRequest(...)` anywhere |
| Output | `console.log`, `info`, `warn`, `error` go to the console panel with the script name and line |
| Errors | An exception stops that script, is shown as a card above the response (script, line, a few lines of source, stack), and marks the request as failed in the runner. Later phases still run, so the response is still shown |
| Persistence | `bru.setEnvVar`, `bru.setGlobalEnvVar` and `bru.setCollectionVar` write to the files, as Bruno does since v4. `bru.setVar` stays in memory |
| Not supported | Developer Mode: npm packages from `node_modules`, `fs`, `__dirname`, `req.onFail`. `bru.getSecretVar` (secret managers). `bru.visualize`. Scripts that use them fail with a message that names the missing piece |

### 6.8 Assertions and tests (F-TEST, v1)

An assertion is `expression operator value`. The expression is evaluated against the response: `res.status`, `res.statusText`, `res.headers.<name>`, `res.body.<path>`, `res.responseTime`, or a response query such as `res('items[0].sku')`.

| Operator in the file | Label in the app | Takes a value |
|---|---|---|
| `eq`, `neq` | equals, does not equal | Yes |
| `gt`, `gte`, `lt`, `lte` | greater than, at least, less than, at most | Yes |
| `in`, `notIn` | is one of, is none of | A comma-separated list |
| `contains`, `notContains` | contains, does not contain | Yes |
| `length` | has length | A number |
| `matches`, `notMatches` | matches, does not match | A regular expression |
| `startsWith`, `endsWith` | starts with, ends with | Yes |
| `between` | is between | Two numbers |
| `isEmpty`, `isNotEmpty` | is empty, is not empty | No |
| `isNull`, `isUndefined`, `isDefined` | is null, is undefined, is defined | No |
| `isTruthy`, `isFalsy` | is truthy, is falsy | No |
| `isJson`, `isNumber`, `isString`, `isBoolean`, `isArray` | is JSON, is a number, is a string, is a boolean, is an array | No |

The value is compared after variables are filled in. Numbers compare as numbers when both sides parse as numbers.

Tests are JavaScript: `test("name", function () { ... })` with Chai's `expect`, plus Bruno's two additions, `expect(res).to.have.jsonBody(...)` and `expect(res).to.have.jsonSchema(schema)`. A test passes when its function does not throw. `async` test functions are awaited.

The response query (`res('...')`) is Bruno's small language for reaching into a body: dotted paths and indexes (`a.b[0]`), deep search (`..amount`), and a filter with a function or an object (`res('items[?]', { id: 2 })`).

Results appear in the Tests tab of the response (section 7.7), in the runner, in reports, and to scripts through `bru.getTestResults()` and `bru.getAssertionResults()`.

### 6.9 Response (F-RESP, v1)

| Item | Behavior |
|---|---|
| Receiving | The body is written to a file as it arrives. The viewer is given the first part, up to the display limit (10 MB by default). Nothing larger than that crosses into the webview unless the user asks |
| Decoding | gzip, deflate, Brotli and zstd are decoded. Both sizes are recorded. The character set comes from the `Content-Type` header, else is sniffed, else UTF-8 |
| Views | JSON, XML, HTML, JavaScript, Text, Raw, Hex, Base64, and Preview. The first view is picked from the content type |
| Formatting | JSON and XML are pretty printed for display only. Raw shows the bytes as received. Formatting a large JSON body happens in the backend, not in the webview |
| Preview | Rendered HTML in a sandboxed frame with scripts off (a switch turns them on for that response), images, PDF, audio, video, and a collapsible tree for JSON |
| Filter | JSONPath (RFC 9535) for JSON, XPath 1.0 for XML. Evaluated in the backend against the whole body, so it also works on bodies larger than the display limit |
| Search | Text and regular expression search in the shown body |
| Copy, save, clear | Copy the shown text. Save the full body to a file. Clear the response from the tab |
| Meta | Status code and text, total time, size. Details on hover |
| Redirects | Each hop is in the Timeline. The response shown is the last one. A note under the status reads "After 2 redirects" |
| Kept per tab | The last response of each open tab is kept while the tab is open and restored at the next launch from the history |
| Examples (v1.1) | "Save as an example" stores a named copy of the response in the request file, as Bruno does. Examples show under the request in the sidebar and open read-only |

### 6.10 Timeline and console (F-LOG, v1)

| Item | Behavior |
|---|---|
| Timeline | Per send. Every HTTP exchange that the send caused, in order: OAuth token requests, the Digest or NTLM handshake, redirects, the main request, and requests made by scripts (`bru.sendRequest`, `bru.runRequest`), each labeled |
| Timing | DNS lookup, TCP connection, TLS handshake, request sent, waiting for the first byte, download. A reused connection shows the first three as "reused" |
| Connection details | Remote address, protocol (HTTP/1.1 or HTTP/2), TLS version and cipher, the certificate chain with validity dates |
| Exact request | The request line and headers exactly as sent, and the body (the first 64 KB, with the full body available on demand) |
| Console | App-wide and chronological: sends, script output, warnings, errors, test summaries (section 7.14) |
| Retention | The Timeline of a send is stored with its history entry. The console is in memory and cleared at launch |

### 6.11 History (F-HIST, v1)

| Item | Behavior |
|---|---|
| What is recorded | Every send from a tab: when, which request (collection and path, when it has one), method, the final URL, status, time, sizes, the request as sent, the response headers, the body (as a file), the Timeline and the test results. Runner sends are recorded with the run instead (section 6.13) |
| Secrets | Secret variable values and sensitive headers are stored shortened. A history entry cannot be used to recover a secret |
| Retention | 30 days or 1,000 entries, whichever is smaller (settings). Bodies over 5 MB are not kept (a setting). Pruned at launch and once a day |
| Off switch | A setting turns history off. A per-collection switch excludes a collection |
| Per-request history | The response pane's clock menu lists the earlier responses of that request |
| Search | By URL, method, status and request name |
| Reuse | Open as a scratch request, save to a collection, copy as cURL |

### 6.12 Cookies (F-COOKIE, v1)

| Item | Behavior |
|---|---|
| Jar | One jar for the app, stored in the database. `Set-Cookie` responses are stored and matching cookies are sent, following domain, path, Secure, expiry and SameSite rules |
| Settings | "Store cookies" and "Send cookies", both on by default, as in Bruno. "Clear cookies when the app quits", off |
| Manager | Section 7.20: view, add, edit, delete, per domain or all |
| In the request | A `Cookie` header set by hand is merged with the jar's cookies for that request. The Headers tab shows which cookies will be added |
| In scripts | `bru.cookies` for the request's cookies, and `bru.cookies.jar()` for the whole jar |
| In the runner | Cookies carry from one request to the next. "Start with an empty jar" is a runner option (v1.1) |

### 6.13 Runner (F-RUN, v1)

| Item | Behavior |
|---|---|
| Scope | A collection or a folder, with or without subfolders |
| Order | The sidebar order. A custom order and selection can be set for a run and saved for that folder |
| Iterations and delay | Any number of iterations. A fixed delay between requests in milliseconds |
| Data file | CSV (first row is the header) or JSON (an array of objects). One iteration per row. The values are variables for that iteration and available as `bru.runner.iterationData` |
| Tags | Include (a request must have all of them) and exclude (a request with any of them is left out), as in Bruno's app. Folder tags apply to their contents |
| Environment | The active one by default, or another one for this run only |
| Flow control | `bru.setNextRequest("name")` jumps, `bru.setNextRequest(null)` and `bru.runner.stopExecution()` stop, `bru.runner.skipRequest()` in a pre-request script skips the current request |
| What is skipped | WebSocket and gRPC requests, streaming (SSE) requests and requests with prompt variables, each marked "skipped" with the reason |
| Stop at the first failure | Optional |
| Results | Section 7.11. Per iteration and per request: status, time, assertion and test results, and the response when "Keep the response bodies" is on |
| Reports | JSON (the full results), JUnit XML (for CI tools), HTML (one self-contained file). Secrets and sensitive headers are shortened |
| Past runs | The last 20 runs per collection are kept (table `runner_runs`) and can be reopened from the collection tab |
| Notifications | A system notification when a run finishes while the window is not in front |
| Parallel runs (v1.1) | Run several requests at once with a chosen concurrency. Order-dependent flow control is turned off in that mode |

### 6.14 GraphQL (F-GQL, v1)

| Item | Behavior |
|---|---|
| Request | A request of type `graphql`: URL, query, variables (JSON), headers, auth, vars, scripts, tests, docs. Sent as POST with `{"query": ..., "variables": ...}` |
| Schema | "Load from introspection" sends the standard introspection query with the request's headers and auth. "Load from a file" reads SDL (`.graphql`) or introspection JSON. The schema is cached per request URL in the database |
| Editor | Syntax colors always. With a schema: autocomplete for fields, arguments and types, validation with errors underlined, hover documentation |
| Schema explorer | Section 7.12: browse and search types and fields, and add a field to the query |
| Variables | `{{variables}}` in the query, in the variables JSON and everywhere else |
| Errors | A 200 response with an `errors` array is flagged in the response pane |
| Not in v1 | Subscriptions, the visual query builder, several operations in one document with a picker (the first operation is sent) |

### 6.15 WebSocket (F-WS, v1.1)

A request of type `ws`: URL, headers, auth and variables for the handshake, a list of named messages (text, JSON or XML each), and settings (timeout, keep-alive interval). Subprotocols through the `Sec-WebSocket-Protocol` header. Connect, send messages, see the log with direction, time and size, disconnect with a close code. No scripts, as in Bruno. Skipped by the runner. Section 7.13 has the screen.

### 6.16 gRPC (F-GRPC, v1.1)

A request of type `grpc`: server address, method, message or messages (JSON), metadata, auth, TLS options. Methods come from server reflection or from `.proto` files set on the request or the collection (with import paths). Unary, server streaming, client streaming and bidirectional calls. "Generate a sample message" fills in a message from the type. Response tabs: Response, Metadata, Trailers, Timeline. Skipped by the runner.

### 6.17 Import (F-IMPORT)

| Format | What is read | Release |
|---|---|---|
| Bruno collection, YAML | Nothing to import. The folder is opened as it is | v1 |
| Bruno collection, `.bru` (folder or zip) | Converted to a new YAML collection: requests, folders, environments, collection and folder settings | v1.1 |
| Postman collection v2.1 | Folders, requests, all body modes, auth at every level, variables, pre-request and test scripts (translated), descriptions as docs, saved responses as examples (v1.1) | v1 |
| Postman environment and globals | Variables, with `secret` type kept as secret | v1 |
| cURL | One request: method, URL, headers, body (`-d`, `--data-raw`, `--data-binary`, `-F`, `--json`), basic auth (`-u`), cookies (`-b`), `-k`, `-L`, `--compressed`. Shell variables become `{{variables}}` | v1 |
| OpenAPI 3.0 and 3.1, Swagger 2.0 (JSON or YAML, file or URL) | Paths become requests, grouped into folders by tag or by path. Servers become a `baseUrl` variable per environment. Security schemes become collection auth. Example bodies are filled in from the schema | v1 |
| Insomnia v4 JSON and v5 YAML | Requests, folders, environments | v1.1 |
| HAR | Each entry becomes a request, grouped by host | v1.1 |
| WSDL | One request per operation with a generated SOAP envelope | v1.1 |
| Postman data dump | All collections and environments in the archive | Later |
| `.http` files | - | Later, if wanted |

Postman scripts are translated the way Bruno does it: `pm.environment.get` to `bru.getEnvVar`, `pm.variables.replaceIn` to `bru.interpolate`, `pm.test` to `test`, `pm.expect` to `expect`, `pm.response.json()` to `res.getBody()`, `pm.setNextRequest(null)` to `bru.runner.stopExecution()`, and so on. Calls with no equivalent (`pm.visualizer`, `pm.vault`, `pm.require`) are commented out with a note, and listed in the import report.

Bruno publishes its converters as an MIT-licensed JavaScript package. Section 11 proposes running that package in the frontend instead of rewriting the converters in Go. Whether it runs in a plain webview is unverified (M0).

### 6.18 Export (F-EXPORT)

| What | How | Release |
|---|---|---|
| A collection | It is already a folder. "Export" makes a zip of it, without ignored paths | v1 |
| An environment | JSON, with or without secret values | v1 |
| A request | Copy as cURL | v1 |
| A run | JSON, JUnit XML, HTML | v1 |
| A collection for Postman | Postman collection v2.1 JSON, with scripts translated back where a mapping exists | v1.1 |
| A collection as OpenAPI | - | Later |

### 6.19 Code generation (F-CODE, v1)

Section 7.16 has the dialog. The request is resolved the way a send would resolve it (inheritance, variables, auth headers), turned into a HAR-style request object, and given to the [`httpsnippet`](https://github.com/Kong/httpsnippet) library in the frontend, which is what Bruno uses. Targets: Shell (cURL, HTTPie, wget), JavaScript (fetch, axios, XHR), Node (native, axios, fetch), Python (requests, http.client), Go, Java (OkHttp, HttpClient), Kotlin, C# (HttpClient, RestSharp), PHP (cURL, Guzzle), Ruby, Swift, Objective-C, C (libcurl), PowerShell, R, raw HTTP. The exact list is whatever the library version provides.

### 6.20 Docs (F-DOCS, v1)

Markdown notes on a collection, a folder and a request, stored in their files (`docs`). Edit and preview. No rich text mode and no generated documentation site.

### 6.21 Proxy (F-PROXY)

| Item | Behavior | Release |
|---|---|---|
| Mode | Off, System (default), Manual | v1 |
| Manual fields | Protocol (HTTP, HTTPS, SOCKS4, SOCKS5), host, port, username, password (Keychain), bypass list (comma-separated hosts, wildcards allowed) | v1 |
| System | Reads the macOS network settings, and the `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` variables on other systems. How to read the macOS settings from Go without cgo is a spike (M0) | v1 |
| Per collection | Inherit the app setting, off, or its own manual proxy | v1 |
| Proxy auto-config (PAC) | A URL or a file | v1.1 |
| Shown | The proxy used for a send is named in the Timeline and the status bar |  v1 |

### 6.22 Certificates (F-CERT, v1)

| Item | Behavior |
|---|---|
| TLS verification | On by default. Off for the app, or as a per-host exception made from the untrusted certificate prompt (section 7.22) |
| Custom CA | A PEM file with extra root certificates. "Keep the system roots" on by default |
| Client certificates | A list of entries: host pattern (wildcards allowed, optional port), then either a certificate file and a key file (PEM) or a PFX/P12 file, and a passphrase (Keychain). Each entry has an enabled switch |
| Levels | App-wide and per collection. The collection's entry wins for a matching host |
| Shown | The Timeline says which client certificate was presented |

### 6.23 Tabs and session (F-TABS, v1)

Section 7.4 has the behavior. Open tabs, their order, the focused tab, each tab's active sub-tab and split position, and drafts of unsaved edits are saved (tables `tabs` and `drafts`) and restored at launch. A crash does not lose typed work: drafts are written within a second of the last keystroke.

### 6.24 Command palette and shortcuts (F-CMD, v1)

Overdrive's `CommandRegistry` and palette. Every action in the app is a command with an identifier, a title, a group and a default shortcut, listed in section 12, and can be rebound in the settings.

### 6.25 Appearance and customization (F-LOOK, v1)

| Item | Behavior |
|---|---|
| Appearance | Light, dark or follow the system |
| Themes | Overdrive's theme system: JSON files that override design tokens. Bundled themes, a user themes folder, plugin themes. One theme remembered for light and one for dark. Method colors and syntax colors are tokens too, so a theme can change them |
| Fonts and zoom | Interface font, editor font and size, interface zoom |
| Layout | Response beside or below the request. Sidebar width. Which request tabs are shown (a user who never writes docs can hide Docs) |
| Shortcuts | Every command can be rebound |
| Plugins | Overdrive's plugin system. Version 1 plugins (declarative) can add themes, stylesheets, status bar items and commands. Later, with the sandboxed version 2 API: custom auth modes, import formats, response viewers and code targets |

### 6.26 Notifications (F-NOTIFY, v1)

Toasts inside the window for things that just happened (saved, imported, copied). System notifications only for a runner run that finished and a long request (over 10 s) that completed while the window was not in front. A history of notifications behind the bell, as in Overdrive. All of it can be turned off.

### 6.27 Updates (F-UPDATE, v1)

Overdrive's updater: check GitHub releases, download in the background, show the changelog, apply on restart. Automatic checks can be turned off. This is the only network request the app makes by itself, and it sends nothing but the version check.

### 6.28 Left out on purpose

| Bruno feature | Reason |
|---|---|
| Git UI | The request says to ignore it |
| Workspaces | A second level of grouping that a single user rarely needs. The sidebar's list of collections does the job. Global environments still exist |
| Mock servers | A separate product. Useful, but not part of sending requests |
| Apps (HTML and JavaScript UIs on a request) | New in Bruno 4, niche, and a large surface |
| AI assistant, MCP server | Out of scope. The files are plain text, so any agent can already work with them |
| OpenAPI sync and the spec designer | Import covers the common need. Sync adds a lot of state for a team workflow |
| Docs site generation | A publishing feature |
| Secret manager integrations | Enterprise need. The Keychain covers a single user |
| Developer Mode (Node, npm) | Would mean shipping or requiring Node and running unsandboxed code from collection folders. Open question 3 |
| CLI | Later. In the meantime Bruno's CLI should work on the same folder (untested) |
| Akamai EdgeGrid auth | Beta in Bruno and rare |
| Telemetry, license activation, upsell | Nothing to measure or sell |

---

## 7. UI specification

The mockups are HTML pages styled with Overdrive's own design tokens and rendered at 1440 x 900. The HTML sources are kept outside the notebook, in `~/Work/#OLD/scratch/app-mockups/rivet` (beside the sources for the two earlier plans, which is where that folder now lives). Open a page in a browser to edit it, and run `render.sh` in the parent folder to make the PNGs again. They are mockups, not the Angular code. I had no Figma access in this session, so these are not Figma files.

The accent color is blue (`#62a8f5` on dark, `#1f67c9` on light) so the app does not look like Overdrive, Postman (orange) or Bruno (yellow). Everything else is the Overdrive token set. HTTP methods get their own fixed colors, which do not change with the theme accent: GET green, POST amber, PUT teal, PATCH violet, DELETE red, GraphQL pink, everything else gray.

The rule for the whole interface: one request on screen, request on the left, response on the right, and nothing else unless the user asks for it. No banners, no sign-in, no "upgrade", no assistant.

### 7.1 Window shell

![Main window with a request and its response](mockups/01-request.png)

The same grid as Overdrive's `workspace-shell`:

| Area | Size | Content |
|---|---|---|
| Title bar | 52 px high, draggable | Window buttons, brand, palette entry, environment selector, three icon buttons |
| Sidebar | 264 px, resizable 200 to 480, can be hidden (`Cmd+B`) | The collections tree or the history |
| Main area | Rest | Tab strip, then one pane holding the URL bar, the request editor and the response |
| Bottom panel | 286 px, resizable, only when open | Console and network log |
| Status bar | 32 px | Environment, TLS and proxy state, save state, cookies, console, notifications |

Light theme of the same screen:

![Main window, light theme](mockups/01-request-light.png)

### 7.2 Title bar (`title-bar`)

| Element | Behavior |
|---|---|
| Brand | Mark and name. No action |
| Palette entry | A button that looks like a search field: "Search requests, collections and commands", with the `Cmd+K` hint. Opens the palette |
| Environment selector (`environment-selector`) | A pill with the color swatch and the name of the active environment of the collection that owns the focused tab. Click opens a menu: the environments of that collection, "No environment", a divider, the global environments (one active at a time, shown with a check), "Edit the environments..." (`Cmd+E`). The pill reads "No environment" in muted text when none is active. Production-style environments can be given the red swatch so the pill is a warning by itself |
| Console button | Shows or hides the bottom panel. A red dot when the last send logged a script error |
| Cookies button | Opens the cookies dialog (7.20) |
| Settings button | Opens the settings page (7.17) |

### 7.3 Sidebar (`sidebar`)

| Element | Behavior |
|---|---|
| View switch | Segmented control: Collections, History. Remembered in `localStorage` |
| Add button | Menu: New request (`Cmd+N`), New folder, New collection, Open a collection folder, Import (`Cmd+O`) |
| Hide button | Hides the sidebar. `Cmd+B` brings it back |
| Filter field | Filters the tree by request name, URL or method as the user types. Matching folders open, the rest is hidden. `Esc` clears it. In the History view it searches URL, method and status |
| Collection row (`collection-row`) | Caret, stack icon, name. Collapsed collections show their request count. Click toggles it. Double click opens the collection tab (7.10). A small warning icon when the folder is missing or cannot be read |
| Folder row (`folder-row`) | Caret, folder icon, name. Click toggles it. Double click opens the folder tab |
| Request row (`request-row`) | Method badge in its color (GET, POST, PUT, PATCH, DEL, HEAD, OPT, GQL, WS, gRPC), then the name. Click opens it in the preview tab. Double click, or editing anything, makes the tab permanent |
| Selection | The row of the focused tab is highlighted. "Reveal in the sidebar" from a tab scrolls to it |
| Drag and drop | Rows can be dragged to reorder within a folder, to another folder, or to another collection (a move across collections asks first, because auth and variables do not move with it). Dropping a file from Finder onto the sidebar starts an import |
| Context menu, request | Open in a new tab, Run, Rename (`Enter`), Clone (`Cmd+D`), Copy as cURL, Generate code, Move to..., Show in Finder, Delete (`Cmd+Backspace`) |
| Context menu, folder | New request, New folder, Run the folder, Settings, Rename, Clone, Show in Finder, Delete |
| Context menu, collection | New request, New folder, Run, Settings, Environments, Rename, Export, Show in Finder, Close the collection (removes it from the sidebar, leaves the folder alone), Delete from disk (asks twice) |
| Empty state | "No collections yet. A collection is a folder on this computer. Each request is one small text file in it." |
| Keyboard | Arrow keys move, left and right close and open, `Enter` renames, `Space` opens in the preview tab, typing starts the filter |

History view (see 7.14): entries grouped by day, each with method, path, status code and time. Click opens the entry in a tab as an unsaved request with its recorded response.

### 7.4 Tab strip (`request-tabs`)

Built on Overdrive's `tab-strip` component (reorderable, context menu, compact mode).

| Element | Behavior |
|---|---|
| Tab | Method badge and name. Collection, folder and runner tabs have an icon instead of a badge |
| Preview tab | A single click in the sidebar opens the request in the one preview tab, with its name in italics. The next single click replaces it. Double clicking the tab, or changing the request, makes it permanent. Can be turned off in the settings |
| Unsaved changes | An amber dot replaces the close button. Hovering shows the close button again |
| Close | Click the X, middle click, or `Cmd+W`. A tab with unsaved changes asks: Save, Discard, Cancel |
| New tab button | `Cmd+T`. Opens a scratch request: not in any collection, kept in the app database until it is saved somewhere or closed |
| Overflow | Tabs shrink to a minimum width, then the strip scrolls sideways and a menu button at the right end lists every tab |
| Context menu | Close, Close the others, Close to the right, Close the saved ones, Reveal in the sidebar, Clone, Copy the URL |
| Reorder | Drag. The order and the open tabs are restored on the next launch |
| Switching | `Ctrl+Tab` and `Ctrl+Shift+Tab` cycle in most-recently-used order. `Cmd+1` to `Cmd+9` jump by position |

### 7.5 URL bar (`url-bar`)

| Element | Behavior |
|---|---|
| Method select | GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS, plus a free text entry for anything else (PROPFIND, PURGE). The label takes the method color |
| URL field | Single line, monospace. Variables are highlighted as chips (blue when they resolve, red when they do not). Path parameters (`:customerId`) are shown in the accent color. Typing `{{` opens the variable autocomplete (7.8). `Cmd+L` focuses it |
| Query sync | Editing the query string in the URL updates the Params table, and the other way around |
| Paste | Pasting text that starts with `curl ` replaces the whole request after a one-line confirmation toast with Undo. Pasting a URL with a query string fills the Params table |
| Send button | `Cmd+Enter`. While a request is in flight it becomes Cancel (same shortcut, or `Esc`). For WebSocket requests it reads Connect and Disconnect |
| Save button | `Cmd+S`. Writes the request file. For a scratch request it opens "Save to a collection" |
| Code button | Opens "Generate code" (7.16) |

### 7.6 Request editor (`request-editor`)

A tab row under the URL bar. A tab with content shows a count or a dot, so an empty tab never needs to be opened to check it. The sliders button at the right end opens the per-request settings popover.

| Tab | Content |
|---|---|
| Params | Query table and Path table |
| Body | Type selector and the editor for that type |
| Headers | Header table |
| Auth | Mode selector and the form for that mode |
| Vars | Two tables: set before the request, set from the response |
| Script | Two editors, switched with a segmented control: before the request, after the response |
| Tests | Assertion table on top, test script below |
| Docs | Markdown notes for this request, with Edit and Preview |

Bruno has eleven tabs here: Params, Body, Headers, Auth, Vars, Script, Assert, Tests, Docs, App and Settings. Rivet has eight. Assertions and the test script share one tab because they answer the same question, the settings are a popover because they are rarely touched, and there is no App tab (section 6.28). The file format is the same either way.

#### Params tab

![Params tab, a variable hover card and the response headers](mockups/02-params-variables.png)

| Element | Behavior |
|---|---|
| Query table (`key-value-table`) | Columns: enabled checkbox, name, value, description, delete. The last row is always an empty "Add a parameter" row. Rows can be dragged to reorder. Values accept variables. Unchecked rows stay in the file but are not sent |
| Bulk edit | Switches the table to a text area with one `name: value` per line (a leading `//` disables the line). Useful for pasting |
| Path table | One row per `:name` segment found in the URL. Rows appear and disappear as the URL changes and cannot be turned off |
| Warning note | Shown when a variable used by the request has no value in any scope, with a one-click "Add it to <environment>" |

#### Body tab

Shown in the first mockup (7.1).

| Element | Behavior |
|---|---|
| Type selector | No body, JSON, XML, Text, SPARQL, Form URL encoded, Multipart form, File or binary. Changing the type sets the `Content-Type` header unless the user set one by hand |
| Code editor (`code-editor`) | For JSON, XML, Text and SPARQL. CodeMirror 6, as in Overdrive: line numbers, folding, search (`Cmd+F`), bracket matching, variable highlighting and autocomplete inside strings. JSON is checked as you type, with the error shown in the gutter. Variables outside strings (`"count": {{n}}`) are allowed and not flagged |
| Format | Pretty prints JSON or XML. `Shift+Option+F` |
| Form URL encoded | The key-value table |
| Multipart form | The key-value table with one more column: the row type, Text or File. A File row has a "Choose..." button and shows the file name. A content type can be set per row |
| File | One file picked from disk, sent as the raw body. Shows name and size. The path is stored relative to the collection when the file is inside it |

#### Headers tab

The key-value table. Header names autocomplete from a built-in list of standard headers, and common values autocomplete for `Content-Type` and `Accept`. Below the table a collapsed line reads "5 headers added by Rivet, 2 inherited" and expands to list them (computed `Host`, `Content-Length`, `User-Agent`, `Accept`, `Accept-Encoding`, and the collection and folder headers), each with a note of where it comes from. An inherited or computed header is overridden by adding a row with the same name, or removed by adding it unchecked.

#### Auth tab

![Auth tab with OAuth 2.0 and the response timeline](mockups/03-auth-timeline.png)

| Element | Behavior |
|---|---|
| Mode selector | Inherit, No auth, Basic, Bearer token, API key, Digest, OAuth 2.0, AWS Signature v4, NTLM, WSSE, and in v1.1 OAuth 1.0 |
| Inherit | The default for new requests. Shows a read-only line saying what is inherited and from where ("OAuth 2.0 from the collection Orders API"), with a link that opens that tab |
| Form | The fields of the chosen mode (section 6.5 lists every field). Every field accepts variables. Password and secret fields are masked, with an eye button |
| Token box (OAuth 2.0) | The cached access token (shortened, with copy), how long it is still valid, "Get a new token" and "Clear". Two switches: fetch a token when there is none, refresh when it expires |

#### Vars tab

Two key-value tables. "Before the request": name and value, set before the request is built. "From the response": name and an expression such as `res.body.id`, evaluated after the response and stored as a runtime variable. Each row has a "local" checkbox, which keeps the variable to this request only.

#### Script tab

Shown in the history and console mockup (7.14). A segmented control switches between the two scripts. The editor is JavaScript with autocomplete for the `bru`, `req` and `res` objects and their methods, and for variable names inside `bru.getVar("...")`. A snippets menu inserts common lines (set a variable, read a header, send another request, skip the request, choose the next request). A muted line states the mode: "Runs in the sandbox".

#### Tests tab

![Tests tab with assertions, a test script and the results](mockups/04-tests.png)

| Element | Behavior |
|---|---|
| Assertion table | Columns: enabled, expression, operator, value, delete. The expression field autocompletes `res.status`, `res.body.` paths taken from the last response, `res.headers.` names and `res.responseTime`. The operator is a menu (section 6.8 lists them). Operators that take no value (is null, is json) hide the value field |
| Add from the response | In the response viewer, right click a JSON value and choose "Assert this value". It appends a row here |
| Test script | JavaScript editor. `test("name", function)` and `expect` (Chai) |

#### Docs tab

A Markdown editor with a preview toggle, rendered with `marked` as Overdrive does. Images are not uploaded anywhere. Relative image paths resolve inside the collection folder.

#### Request settings popover (`request-settings`)

| Setting | Control |
|---|---|
| Follow redirects | Switch, default from the settings |
| Maximum redirects | Number |
| Timeout | Number in milliseconds, 0 means inherit |
| Encode the URL | Switch |
| Tags | Chips with free text entry, used by the runner |

A row that differs from the default is marked, and "Reset" puts it back.

### 7.7 Response pane (`response-pane`)

| Element | Behavior |
|---|---|
| Tabs | Response, Headers (count), Timeline, Tests (passed/total, red when any failed) |
| Meta | Status chip (green 2xx, blue 3xx, amber 4xx, red 5xx and network errors), time, size. Hovering the time shows the timing breakdown. Hovering the size shows headers and body sizes, and the compressed and uncompressed body sizes |
| History menu | When history is on, a small clock menu lists the earlier responses of this request. Picking one shows it, read-only, with a "Back to the latest" link |
| Layout | Side by side by default. A setting and a command switch to stacked (request on top). The divider can be dragged, and double clicking it resets to half |

Response tab:

| Element | Behavior |
|---|---|
| View selector | Chosen from the content type, and can be changed: JSON, XML, HTML, JavaScript, Text, Raw, Hex, Base64, and Preview (rendered HTML, a JSON tree, images, PDF, audio, video) |
| Body view | Read-only code editor with folding, line numbers, search, clickable URLs (`Cmd+click` opens a new GET tab with that URL) and word wrap toggle |
| Filter field | JSONPath for JSON (`$.items[*].sku`), XPath for XML. The view shows only the result while the field has text. An invalid expression shows the error under the field and leaves the view alone |
| Search | `Cmd+F` inside the body |
| Copy | Copies the body as shown |
| Save | Saves the full body to a file. Also in the menu, from v1.1: "Save as an example" (stores the response in the request file, for documentation) |

States of the response pane:

| State | What is shown |
|---|---|
| Nothing sent yet | A quiet hint: `Cmd+Enter` to send, and the three most useful shortcuts |
| Sending | A thin progress line under the tabs, the elapsed time counting up, and Cancel |
| Network error | A red note with the plain reason ("Could not resolve staging.api.example.com", "The server's certificate is not trusted", "Timed out after 30 s") and, when there is one, the action that fixes it ("Trust this certificate for this host", "Open the proxy settings") |
| Script error | The response is still shown. A red note above it names the script and line. The console has the details |
| Large body | Over the display limit (10 MB by default): the first part is shown as text with a banner "Showing the first 10 MB of 184 MB" and buttons "Save to a file" and "Open anyway" |
| Binary body | An icon, the content type and size, with Preview where possible and "Save to a file" |
| Empty body | "The response has no body" and the status |

Headers tab: a two-column table (shown in the mockup in 7.6). Clicking a value copies it. `set-cookie` values are masked after the name until hovered.

Timeline tab (shown in the mockup above, under Auth): the timing bars (DNS lookup, TCP connection, TLS handshake, request sent, waiting for the server, download), then the exchange as text: informational lines (`*`), request lines (`>`) and response lines (`<`). Redirects and OAuth token requests made on the way appear as their own blocks, in order. Authorization values are shortened. "Copy as text" copies the whole exchange.

Tests tab (shown in 7.6): a summary bar, then assertions, then tests, each with a pass or fail icon and, when it failed, the actual value. Then "Variables set by this run", with the scope each one went to.

### 7.8 Variables in fields (`variable-field`)

Every field that accepts variables behaves the same way (the mockup in 7.6 shows it):

| Element | Behavior |
|---|---|
| Highlight | `{{name}}` is drawn as a chip: blue when it has a value, red when it has none in any scope |
| Hover card (`variable-card`) | Name, the value that would be used, the scope it comes from, and any values in other scopes that are being overridden (struck through). Buttons: Edit (opens the right table at that row) and Copy the value. A secret shows dots until "Reveal" is pressed |
| Autocomplete | Typing `{{` lists the variables in scope, nearest scope first, with their values, then the dynamic variables (`$randomInt`, `$timestamp`, ...). `Enter` or `Tab` inserts |
| Unknown variable | A lightbulb action: "Add `nextCursor` to Staging" |

### 7.9 Environments (`environments-dialog`)

![Environments dialog](mockups/05-environments.png)

Opened from the title bar pill, the palette or `Cmd+E`.

| Element | Behavior |
|---|---|
| List | "Global" at the top, then the environments of the collection in focus under its name. Each row has its color swatch and variable count. The active one is highlighted |
| New, Import | New makes an empty environment. Import reads a Postman or Bruno environment file |
| Name field and color | Rename in place. Six swatches. The color shows in the title bar and the status bar |
| Active chip | Click to make this the active environment for the collection |
| Inherits from | A menu naming a parent environment, or none. Inherited variables are listed muted under the environment's own, and typing over one overrides it |
| Clone, Export, Delete | Export writes a JSON file, with or without secret values (asked each time, default without) |
| Variable table | Enabled, name, value, Secret switch, delete. Values accept other variables. Names must match `[A-Za-z0-9_.-]+`, and a duplicate is flagged |
| Secret | The value is masked, kept in the Keychain and never written to the environment file. The eye button reveals it for ten seconds |
| Save and Cancel | Unlike the settings page, this dialog has a Save button, because a half-edited environment should not be used by a request sent from another window. `Cmd+S` saves and keeps the dialog open |

Global environments have no collection. They hold values used everywhere (a personal token, a username).

### 7.10 Collection and folder tabs (`collection-settings`, `folder-settings`)

![Collection tab](mockups/06-collection.png)

A collection opens as a tab like a request does.

| Element | Behavior |
|---|---|
| Header | Name, folder path (click copies it), counts. Buttons: Show in Finder, Export, Run |
| Overview | The documentation (Markdown, with Edit), and three summary cards: what every request inherits, the environments, the last run |
| Headers | Key-value table. Sent with every request in the collection |
| Auth | Same form as a request. Requests set to Inherit use it |
| Vars | Collection variables: before the request and from the response |
| Script | Before-request and after-response scripts that run for every request |
| Tests | A test script that runs for every request |
| Presets | Defaults for new requests in this collection: request type (HTTP, GraphQL) and a base URL. Also the default environment and the script order (sandwich or sequential) |
| Proxy | Inherit the app setting, off, or a proxy for this collection only |
| Certificates | Client certificates for hosts used by this collection |
| Protobuf | Proto files and import paths for gRPC requests (v1.1) |

A folder tab has the same Headers, Auth, Vars, Script, Tests and Docs tabs. They apply to everything inside the folder and sit between the collection and the request in the inheritance order.

### 7.11 Runner (`runner`)

![Runner with a finished run](mockups/07-runner.png)

Opened from a collection or folder ("Run"), the palette, or `Cmd+Shift+R`. It is a tab, so a run can be left going while other requests are edited.

| Element | Behavior |
|---|---|
| Run selector | The collection or folder to run |
| Environment | Defaults to the active one. Can differ from it for this run |
| Iterations | 1 by default |
| Delay between requests | Milliseconds, 0 by default |
| Data file | A CSV or JSON file. One iteration per row, the columns become variables. Shows the row count. Setting a file sets the iterations to the row count |
| Tags | Include and exclude tags. Only requests that match are run |
| Stop at the first failure | Off by default |
| Keep the response bodies | On by default. Off saves memory on long runs |
| Include subfolders | On by default |
| Reorder | Opens the list of requests with checkboxes and drag handles, to skip some or change the order for this run. The order can be saved for the folder |
| Run, Stop | The primary button. While running it becomes Stop |
| Summary | Result icon, headline ("All tests passed", "1 test failed", "Stopped"), counts, total time, a pass and fail bar |
| Sort | In order, or failed first |
| Result rows | Grouped by iteration. Each row: pass or fail icon, method, name, status, time, tests passed of total. A skipped request is muted with the reason. Click expands the failed assertions, and "Open the response" shows the full response in a side sheet |
| Save the report | JSON, JUnit XML or a single HTML file |

A script can change the flow with `bru.setNextRequest("name")` or stop the run with `bru.runner.stopExecution()`. The results show a small arrow where the order was changed.

### 7.12 GraphQL request (`graphql-editor`)

![GraphQL request with the schema explorer](mockups/08-graphql.png)

| Element | Behavior |
|---|---|
| URL bar | The method badge reads GQL. The request is sent as POST with a JSON body |
| Query tab | GraphQL editor with syntax colors, and, once a schema is loaded, autocomplete and validation. "Format" pretty prints |
| Variables | A JSON editor under the query, resizable. Accepts `{{variables}}` |
| Other tabs | Headers, Auth, Vars, Script, Tests, Docs, as for HTTP |
| Schema panel | Opened with the schema button. Fetches the schema by introspection, or loads an SDL or introspection JSON file. Shows when it was fetched, with a refresh button. A breadcrumb, a search field, and the fields, arguments and types of the current node. Clicking a type goes to it. Clicking a field's plus sign adds it to the query |
| Response | The usual response pane. A response with an `errors` array shows an amber "GraphQL errors" chip beside the status even when the status is 200 |

### 7.13 WebSocket and gRPC requests (v1.1)

![WebSocket request](mockups/09-websocket.png)

WebSocket (`websocket-editor`):

| Element | Behavior |
|---|---|
| URL bar | Badge WS, a `ws://` or `wss://` URL, Connect or Disconnect |
| Message tab | Type selector (JSON, Text, XML, Binary as base64) and an editor. "Send the message" is enabled while connected (`Cmd+Enter`) |
| Saved messages | Named messages kept with the request. Click loads one into the editor, double click sends it |
| Headers, Auth, Vars, Docs | Used for the opening handshake |
| Messages | The log: time, direction, a one-line preview, size. System lines for connect, close (with code and reason) and errors. Filter by direction, search, scroll lock, clear |
| Selected message | The full message, formatted when it is JSON |
| Meta | Connection state, how long it has been open, counts |

gRPC (`grpc-editor`, no mockup yet): server address, a method picker filled from server reflection or from proto files, a JSON message editor with a "Generate a sample" button, metadata table, auth, TLS options. Unary calls look like HTTP requests. Streaming calls use the same message log as WebSocket.

### 7.14 History and console

![History in the sidebar, the script tab and the console](mockups/10-history-console.png)

History view (`history-list`):

| Element | Behavior |
|---|---|
| Groups | Today, Yesterday, then dates |
| Row | Method, path (the full URL on hover), status code in its color (ERR for a network error), time of day |
| Click | Opens the entry in a tab: the request exactly as it was sent (variables already filled in, secrets masked) and its response |
| Context menu | Open, Save to a collection, Copy as cURL, Delete, Delete everything older |
| Search | URL, method, status, and the name of the saved request it came from |

Console (`console-panel`), the bottom panel, `Cmd+J`:

| Element | Behavior |
|---|---|
| Console tab | One line per event, newest at the top or bottom (a setting): requests sent (method, URL, status, time, size), `console.log` output from scripts with the script and line, warnings (undefined variable, deprecated call), errors (script exceptions, network failures), test summaries |
| Network tab | Only the requests, including the ones made by scripts and OAuth. Click one for its headers, body and timing in a side sheet |
| Filter | Level menu and a text filter |
| Clear, Close | Clear empties the log. The log is also cleared at launch |
| Source link | The right-hand column names the request or script line. Click jumps to it |

### 7.15 Import (`import-dialog`)

![Import dialog](mockups/11-import.png)

| Element | Behavior |
|---|---|
| Drop zone | A file or a folder. "Choose one" opens the file picker |
| Paste field | A cURL command, a URL to fetch (an OpenAPI document, for example), or raw JSON or YAML |
| Detection note | Says what was recognised and what it contains, before anything is written. Problems are listed here too ("3 requests use `pm.visualizer`, which is not supported and will be commented out") |
| Import into | An existing collection or folder, or "A new collection" with a folder picker |
| Request name | For a single request |
| Formats | Chips naming what can be imported. Only a reminder, nothing to pick |
| Import button | Says what it will do: "Import 1 request", "Import 48 requests and 3 environments" |

After an import, a summary toast links to a report: what was imported, what was translated (Postman `pm.*` calls to `bru.*`) and what needs attention.

### 7.16 Generate code (`code-dialog`)

![Generate code dialog](mockups/12-code.png)

| Element | Behavior |
|---|---|
| Target list | cURL first, then the others. The last used target is remembered |
| Fill in the variables | On: the code has real values from the active environment. Off: the `{{name}}` placeholders stay |
| Show secret values | Off by default. Secrets and tokens stay as placeholders until it is turned on |
| Options menu | Per target, for example long or short cURL options |
| Code view | Read-only, with syntax colors |
| Copy | Copies and closes. `Cmd+C` with nothing selected does the same |

### 7.17 Settings (`settings-dialog`)

![Settings page, Requests section](mockups/13-settings.png)

The Overdrive settings page: it covers the window under the title bar, with a 240 px navigation (search field and grouped sections) and one section at a time on the right as cards of rows. Changes apply at once. There is no Save button. `Cmd+,` opens it and `Esc` closes it. Section 9 lists every setting with its key and default.

| Group | Section | Content |
|---|---|---|
| Application | General | Start with the last tabs, preview tabs, confirm before closing unsaved tabs, default folder for new collections, language |
| | Appearance | Light, dark or system, theme per appearance, accent, interface zoom, motion, response layout |
| | Editor | Font, size, line height, word wrap, tab size, line numbers, automatic brackets, format on save |
| | Shortcuts | Every command with its shortcut, rebindable (Overdrive's screen) |
| Sending | Requests | Timeout, redirects, TLS verification, URL encoding, HTTP version, response size limit, default headers, OAuth sign-in through the system browser |
| | Proxy | Off, system or manual, with the manual fields and the bypass list |
| | Certificates | Custom CA file, keep the system roots, client certificates per host |
| | Cookies | Store cookies, send cookies, clear on exit, open the cookies dialog |
| | Scripts | Script timeout, allow scripts to send requests |
| Data | History | On or off, how long to keep it, whether to keep response bodies, clear now |
| | Plugins | Overdrive's plugin list |
| | Updates | Automatic checks, check now, version and changelog |
| | About | Version, licenses, data folder, "Show in Finder" |

### 7.18 Command palette (`command-palette`)

![Command palette](mockups/14-palette.png)

Overdrive's palette with our sources.

| Element | Behavior |
|---|---|
| Query field | Fuzzy match. `>` limits to commands, `@` to environments, `#` to collections |
| Scope chips | All, Requests, Collections, Environments, Commands |
| Requests | Every request in every open collection, matched on name, path and URL. Shows method, name, where it lives and its path. `Enter` opens it, `Cmd+Enter` opens and sends it |
| Collections | Open a collection tab |
| Environments | "Switch the environment to ..." |
| Commands | Every registered command with its shortcut. Context commands appear when they apply ("Run the folder", "New request from the cURL command on the clipboard" when the clipboard holds one) |
| Recent | With an empty query: the last requests opened |

### 7.19 Welcome (`welcome`)

![Welcome screen](mockups/15-welcome.png)

Shown when no tab is open.

| Element | Behavior |
|---|---|
| Quick request | A URL bar that works without any collection. `Enter` sends, and the request opens as a scratch tab. Pasting a cURL command works here too |
| New collection | Name and folder. Creates the folder and the collection file |
| Open a collection | Folder picker. Opens a folder made by Rivet or by Bruno. A `.bru` collection is converted to a new folder first (from v1.1) |
| Import | Opens the import dialog |
| Shortcut hints | The four most useful shortcuts |
| Recent collections | Listed under the cards once there are any that were closed |
| Status bar text | "No account, no sync. Everything stays on this computer." |

### 7.20 Cookies (`cookies-dialog`)

No mockup. A dialog with a domain list on the left (with a search field and counts) and the cookies of the selected domain on the right as a table: name, value, path, expires, Secure, HttpOnly, SameSite. Add, edit and delete single cookies, delete all cookies of a domain, delete everything. Values are masked until hovered. A note states that cookies are stored in the app database on this computer.

### 7.21 Status bar (`status-bar`)

| Element | Behavior |
|---|---|
| Environment | Swatch and name. Click opens the same menu as the title bar pill |
| TLS | "TLS verification on", or an amber "TLS verification off" that opens the setting when clicked |
| Proxy | "System proxy", "Proxy: host:port" or "No proxy". Click opens the proxy settings |
| Message | Right side. Where the focused tab is saved, or the last notable event ("Run finished at 10:04", "1 script error") |
| Cookies | Count for the hosts of the focused request. Click opens the cookies dialog |
| Console | Toggles the bottom panel |
| Bell | Notification history, as in Overdrive |
| Plugin items | Status bar items contributed by plugins, as in Overdrive |

### 7.22 Other dialogs and prompts

| Dialog | Content |
|---|---|
| New request | Name, type (HTTP, GraphQL, and in v1.1 WebSocket and gRPC), method and URL (or a pasted cURL command), where to save it. `Enter` creates and opens it |
| New collection | Name, parent folder (with the last used one filled in), a preview of the folder that will be created |
| Save to a collection | For scratch and history requests: name, collection, folder |
| Rename | In place in the sidebar. The file is renamed too, and invalid file name characters are replaced |
| Delete | "Delete the request Create order? The file is moved to the Trash." Deleting never bypasses the Trash |
| Unsaved changes | Save, Discard, Cancel. "Save all" when closing the window with several |
| Changed on disk | When a file changes outside the app while it has unsaved edits: "Create order was changed on disk." Keep mine, Load the new version, Compare (side by side, using the merge editor Overdrive already has) |
| Untrusted certificate | The certificate's subject, issuer, validity and fingerprint. Cancel, Send once anyway, Trust for this host |
| OAuth authorization | A separate small window with the provider's sign-in page and the address shown read-only on top. It closes itself when the callback URL is reached. A fallback opens the system browser instead |
| Script prompt | When a script calls for input, or a request uses a prompt variable: a small dialog with the question and a field |
| Open a collection that has scripts | First time only, per collection: "This collection contains scripts. They run when you send a request." with Open and "Open without running scripts" |

### 7.23 Component inventory

Reused from Overdrive (`frontend/src/app/shared`): `icon`, `icon-button`, `dialog-frame`, `segmented-control`, `select-menu`, `combobox`, `tab-strip`, `resize-handle`, `empty-state`, `keyboard-hint`, `code-editor`, `merge-editor`, `status-dot`, the i18n pipe, the toast stack, the context menu, the confirmation and prompt dialogs, the settings page and its cards, the command palette.

New components:

| Component | Used in | Notes |
|---|---|---|
| `environment-selector` | Title bar, status bar | Pill and menu |
| `collection-tree`, `collection-row`, `folder-row`, `request-row` | Sidebar | Virtual scrolling, drag and drop, inline rename |
| `method-badge` | Everywhere | Method to color and short label |
| `history-list` | Sidebar | Grouped by day, virtual scrolling |
| `request-tabs` | Main | Wraps `tab-strip`, adds preview and unsaved states |
| `url-bar` | Request pane | Method select, variable field, buttons |
| `variable-field`, `variable-card`, `variable-autocomplete` | Every field that takes variables | One implementation for single-line fields, one CodeMirror extension for editors |
| `key-value-table` | Params, headers, forms, variables, environments, metadata | Enabled, name, value, optional columns, bulk edit, drag to reorder |
| `request-editor` and one component per tab (`params-tab`, `body-tab`, `headers-tab`, `auth-tab`, `vars-tab`, `script-tab`, `tests-tab`, `docs-tab`) | Request pane | |
| `auth-form` and one per mode (`auth-basic`, `auth-bearer`, `auth-api-key`, `auth-digest`, `auth-oauth2`, `auth-aws`, `auth-ntlm`, `auth-wsse`) | Auth tab, collection and folder tabs | |
| `token-box` | OAuth 2.0 form | |
| `assertion-table` | Tests tab | |
| `request-settings` | Request pane | Popover |
| `response-pane`, `response-body`, `response-headers`, `response-timeline`, `response-tests` | Request pane, history, runner side sheet | |
| `timing-bars` | Timeline, meta hover | |
| `body-filter` | Response tab | JSONPath and XPath |
| `media-preview` | Response tab | Image, PDF, audio, video, rendered HTML in a sandboxed frame |
| `split-pane` | Request pane | Side by side or stacked, draggable divider |
| `environments-dialog` | Overlay | |
| `collection-settings`, `folder-settings` | Tabs | |
| `runner`, `runner-configuration`, `runner-results`, `runner-order` | Tab | |
| `graphql-editor`, `schema-explorer` | GraphQL tab | |
| `websocket-editor`, `message-log`, `grpc-editor` | v1.1 | |
| `console-panel` | Bottom panel | |
| `import-dialog`, `import-report` | Overlay | |
| `code-dialog` | Overlay | |
| `cookies-dialog` | Overlay | |
| `welcome` | Main | |
| `certificate-prompt`, `oauth-window`, `changed-on-disk-dialog` | Overlays | |

---

## 8. Data model

Two kinds of data, kept apart on purpose:

- **Collections** belong to the user. They are folders anywhere on disk, in a published format, and hold nothing about Rivet.
- **App data** belongs to the app. It lives in one folder and follows Overdrive's five places (section 9).

### 8.1 Files on disk

```
~/Library/Application Support/rivet/
  rivet.db                  SQLite: settings, open collections, tabs, drafts, history, cookies, runs
  environments/              global environments, one YAML file each (same format as a collection's)
  responses/                 response bodies of history entries and open tabs
    2026-12/<identifier>.body
  themes/                    user themes (*.json), as in Overdrive
  plugins/<identifier>/      user plugins, as in Overdrive
  logs/rivet.log            the app's own log, rotated

~/Library/Rivet/          default parent folder for new collections (a setting)
```

The folder is resolved by Overdrive's `applicationpaths` (`os.UserConfigDir()/rivet`), and an environment variable can point it somewhere else for development.

A collection folder:

```
orders-api/
  opencollection.yml         the collection: name, shared headers, auth, variables, scripts, docs
  .env                       optional, read as {{process.env.NAME}}
  environments/
    Local.yml
    Staging.yml
    Production.yml
  Auth/
    folder.yml               folder settings (optional)
    Get token.yml
  Orders/
    folder.yml
    List orders.yml          one file per request
    Create order.yml
    Get order.yml
  Order search.yml           a request at the root of the collection
  scripts/
    helpers.js               shared script file, used with require('./scripts/helpers.js')
```

### 8.2 Collection file formats

The format is OpenCollection 1.0.0 as Bruno 4.4 writes it. The request file layout below is confirmed from Bruno's structure reference and samples. Two points are not confirmed and are the first job of M0: where the collection-level headers, variables and scripts sit inside `opencollection.yml`, and the key that holds an environment's color. Bruno's own docs are also inconsistent in two places (nested versus flat `params` and `auth`). The flat form shown here matches their samples.

`opencollection.yml`:

```yaml
opencollection: 1.0.0
info:
  name: Orders API
bundled: false
extensions:
  bruno:
    ignore:
      - node_modules
      - .git
    defaultEnvironment: Staging
    scripts:
      flow: sandwich
```

`folder.yml`:

```yaml
info:
  name: Orders
  type: folder
  seq: 2
request:
  auth: inherit
```

A request, `Orders/Create order.yml`:

```yaml
info:
  name: Create order
  type: http
  seq: 2
  tags:
    - smoke

http:
  method: POST
  url: "{{baseUrl}}/v1/orders"
  headers:
    - name: X-Request-Id
      value: "{{$randomUUID}}"
    - name: X-Debug
      value: "1"
      disabled: true
  body:
    type: json
    data: |-
      {
        "customerId": "{{customerId}}",
        "reference": "PO-{{$randomInt}}",
        "currency": "USD"
      }
  auth: inherit

runtime:
  variables:
    - name: currency
      value: USD
  scripts:
    - type: before-request
      code: |-
        req.setHeader("X-Sent-At", new Date().toISOString());
    - type: after-response
      code: |-
        bru.setVar("orderId", res.getBody().id);
    - type: tests
      code: |-
        test("returns the new order", function () {
          expect(res.getStatus()).to.equal(201);
        });
  assertions:
    - expression: res.status
      operator: eq
      value: "201"
    - expression: res.body.id
      operator: matches
      value: ^ord_

settings:
  encodeUrl: true
  timeout: 0
  followRedirects: true
  maxRedirects: 5

docs: |-
  Creates an order and stores its id in `orderId`.
```

Other request types use `graphql`, `ws` or `grpc` in place of `http` as the top-level key. Parameters are one list with a `type` of `query` or `path`. Body types are `json`, `text`, `xml`, `sparql`, `form-urlencoded`, `multipart-form`, `file` and `graphql`. Auth is the word `inherit`, or an object with a `type` (`none`, `basic`, `bearer`, `apikey`, `digest`, `oauth1`, `oauth2`, `awsv4`, `ntlm`, `wsse`) and that type's fields.

An environment, `environments/Staging.yml`:

```yaml
name: Staging
extends: Base
variables:
  - name: baseUrl
    value: https://staging.api.example.com
  - name: clientId
    value: orders-staging-client
  - name: clientSecret
    secret: true
```

Rules for reading and writing these files (the `opencollection` codec):

| Rule | Detail |
|---|---|
| Keep what we do not know | A file is parsed into a YAML node tree. Known keys are mapped to the model. On save, only the known nodes are updated and the tree is written back, so unknown keys (a Bruno `app` block, a future field) survive. This is what makes it safe to use both apps on one folder |
| Keep the shape | Key order, comments and quoting style are kept where the YAML library allows. A file that was not changed is not rewritten |
| Block text | Bodies, scripts and docs are written as YAML block text (the `\|-` style) so they diff line by line |
| Strings that look like something else | Values such as `"200"`, `"true"` or `"1.0"` are always quoted, as Bruno does |
| Write only on change | Saving a request whose content is the same as the file writes nothing. No timestamp or app version is ever put in a file |
| Line endings | Kept as found. New files use `\n` |
| Errors | A file that does not parse is shown in the sidebar with a warning icon and opens as plain text in the editor, so it can be fixed in place. The rest of the collection still loads |
| Version | A collection with a higher `opencollection` major version opens read-only with a notice |

### 8.3 Go types

The model the rest of the backend works with. These are `src/domain` types, because several features share them.

```go
package domain

type RequestType string // "http", "graphql", "ws", "grpc"

type Collection struct {
	Identifier         string // from the registry, stable for a folder path
	Name               string
	Path               string // absolute folder path
	Defaults           Defaults
	DefaultEnvironment string
	ScriptFlow         ScriptFlow // "sandwich" or "sequential"
	Ignore             []string
	Presets            Presets
	Proxy              *ProxyOverride
	ClientCertificates []ClientCertificate
	ProtoFiles         []string
}

// Defaults are what a collection or folder hands down to the requests inside it.
type Defaults struct {
	Headers   []KeyValue
	Auth      Auth
	Variables Variables
	Scripts   Scripts
	Tags      []string
	Docs      string
}

// Item is one node of the sidebar tree. It is all the index holds per file.
type Item struct {
	RelativePath string // "Orders/Create order.yml", or "Orders" for a folder
	Kind         ItemKind // "folder" or "request"
	Name         string
	Type         RequestType
	Method       string
	Sequence     int
	Tags         []string
	Broken       bool // the file did not parse
}

type Request struct {
	RelativePath string
	Name         string
	Type         RequestType
	Sequence     int
	Tags         []string
	Method       string
	URL          string
	Parameters   []Parameter
	Headers      []KeyValue
	Body         Body
	Auth         Auth
	Variables    Variables
	Scripts      Scripts
	Assertions   []Assertion
	Settings     RequestSettings
	Docs         string
}

type KeyValue struct {
	Name        string
	Value       string
	Description string
	Disabled    bool
}

type Parameter struct {
	KeyValue
	Kind ParameterKind // "query" or "path"
}

type Body struct {
	Type      BodyType // none, json, text, xml, sparql, form-urlencoded, multipart-form, file, graphql
	Text      string
	Form      []FormField
	File      *BodyFile
	Query     string // GraphQL
	Variables string // GraphQL, JSON text
}

type FormField struct {
	KeyValue
	Kind        FieldKind // "text" or "file"
	Files       []string
	ContentType string
}

type Auth struct {
	Mode   AuthMode // inherit, none, basic, bearer, apikey, digest, oauth2, awsv4, ntlm, wsse, oauth1
	Basic  *BasicAuth
	Bearer *BearerAuth
	APIKey *APIKeyAuth
	Digest *DigestAuth
	OAuth2 *OAuth2Auth
	AWS    *AWSAuth
	NTLM   *NTLMAuth
	WSSE   *WSSEAuth
	OAuth1 *OAuth1Auth
}

type OAuth2Auth struct {
	GrantType             string // authorization_code, client_credentials, password, implicit
	CallbackURL           string
	AuthorizationURL      string
	AccessTokenURL        string
	RefreshTokenURL       string
	ClientID              string
	ClientSecret          string
	Scope                 string
	State                 string
	UsePKCE               bool
	Username              string
	Password              string
	CredentialsPlacement  string // "body" or "basic_auth_header"
	TokenIdentifier       string
	TokenSource           string // "access_token" or "id_token"
	TokenPlacement        string // "header" or "url"
	TokenHeaderPrefix     string
	TokenQueryKey         string
	AutoFetch             bool
	AutoRefresh           bool
	AdditionalParameters  OAuth2Parameters
}

type Variables struct {
	BeforeRequest []Variable
	FromResponse  []Variable // Value is an expression such as res.body.id
}

type Variable struct {
	Name     string
	Value    string
	Type     ValueType // string, number, boolean, object
	Disabled bool
	Local    bool
}

type Scripts struct {
	BeforeRequest string
	AfterResponse string
	Tests         string
}

type Assertion struct {
	Expression string
	Operator   string
	Value      string
	Disabled   bool
}

// A nil field means "inherit the default".
type RequestSettings struct {
	EncodeURL            *bool
	FollowRedirects      *bool
	MaximumRedirects     *int
	TimeoutMilliseconds  *int
	ForwardAuthorization *bool
}

type Environment struct {
	Name                 string
	Extends              string
	Color                string
	CollectionIdentifier string // empty for a global environment
	Variables            []EnvironmentVariable
}

type EnvironmentVariable struct {
	Name        string
	Value       string // empty for a secret; the value is read from the Keychain when needed
	Type        ValueType
	Secret      bool
	Disabled    bool
	Description string
}
```

What a send produces:

```go
type SendResult struct {
	Identifier   string // also the history entry
	Response     *Response // nil when the request never got an answer
	Failure      *failures.Failure
	Exchanges    []Exchange
	Tests        []TestResult
	VariablesSet []VariableChange
	ScriptErrors []ScriptError
	Unresolved   []string // variable names that had no value
}

type Response struct {
	Status          int
	StatusText      string
	Protocol        string // "HTTP/1.1", "HTTP/2"
	Headers         []Header
	ContentType     string
	Charset         string
	BodyFile        string // under responses/
	BodySize        int64  // after decoding
	EncodedBodySize int64  // as received
	HeadersSize     int64
	Duration        time.Duration
	Redirects       int
	Truncated       bool // the body was cut at the hard limit
}

// Exchange is one request and response on the wire. A send has one or more.
type Exchange struct {
	Label          string // main, redirect, oauth-token, oauth-refresh, handshake, script
	Method         string
	URL            string
	RequestHeaders []Header
	RequestBody    string // first 64 KB
	Status         int
	Headers        []Header
	RemoteAddress  string
	Proxy          string
	TLS            *TLSDetails
	Timing         Timing
	Failure        *failures.Failure
}

type Timing struct {
	DNSLookup        time.Duration
	Connection       time.Duration
	TLSHandshake     time.Duration
	RequestSent      time.Duration
	Waiting          time.Duration
	Download         time.Duration
	ConnectionReused bool
}

type TestResult struct {
	Kind    string // "assertion" or "test"
	Name    string
	Passed  bool
	Actual  string
	Message string
	Source  string // request, folder path or "collection"
}
```

### 8.4 Database schema

One SQLite file, `rivet.db`, opened the way Overdrive does it (WAL mode, one connection, numbered migrations embedded in the binary). Times are UTC text in RFC 3339 form.

```sql
-- 0001: preferences, exactly as in Overdrive
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- 0002: the collections the app knows about
CREATE TABLE collections (
  identifier         TEXT PRIMARY KEY,
  path               TEXT NOT NULL UNIQUE,
  name               TEXT NOT NULL,          -- copied from the file, for when the folder is missing
  position           INTEGER NOT NULL,
  expanded           INTEGER NOT NULL DEFAULT 1,
  active_environment TEXT,                   -- NULL means no environment
  scripts_allowed    INTEGER,                -- NULL not asked yet, 1 run scripts, 0 never
  history_excluded   INTEGER NOT NULL DEFAULT 0,
  added_at           TEXT NOT NULL,
  last_opened_at     TEXT,
  closed_at          TEXT                    -- closed collections keep their row, so secrets and
                                             -- history still match if the folder is opened again
);

CREATE TABLE folder_states (
  collection_identifier TEXT NOT NULL REFERENCES collections(identifier) ON DELETE CASCADE,
  relative_path         TEXT NOT NULL,
  expanded              INTEGER NOT NULL,
  PRIMARY KEY (collection_identifier, relative_path)
);

-- 0003: requests that are not in a collection
CREATE TABLE scratch_requests (
  identifier TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  content    TEXT NOT NULL,                  -- the request as OpenCollection YAML
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

-- 0004: open tabs and unsaved edits
CREATE TABLE tabs (
  identifier            TEXT PRIMARY KEY,
  kind                  TEXT NOT NULL,       -- request, scratch, collection, folder, runner, history
  collection_identifier TEXT REFERENCES collections(identifier) ON DELETE CASCADE,
  relative_path         TEXT,
  scratch_identifier    TEXT REFERENCES scratch_requests(identifier) ON DELETE CASCADE,
  position              INTEGER NOT NULL,
  preview               INTEGER NOT NULL DEFAULT 0,
  focused               INTEGER NOT NULL DEFAULT 0,
  view_state            TEXT NOT NULL DEFAULT '{}',  -- JSON: sub tab, split, scroll positions
  last_send_identifier  TEXT,                -- the history entry shown in the response pane
  last_focused_at       TEXT
);

CREATE TABLE drafts (
  tab_identifier   TEXT PRIMARY KEY REFERENCES tabs(identifier) ON DELETE CASCADE,
  content          TEXT NOT NULL,            -- the edited request as YAML
  base_fingerprint TEXT NOT NULL,            -- hash of the file the edit started from
  updated_at       TEXT NOT NULL
);

-- 0005: runs of the runner
CREATE TABLE runner_runs (
  identifier            TEXT PRIMARY KEY,
  collection_identifier TEXT NOT NULL,
  collection_name       TEXT NOT NULL,
  scope_path            TEXT NOT NULL,       -- '' for the whole collection
  environment_name      TEXT,
  configuration         TEXT NOT NULL,       -- JSON: iterations, delay, data file, tags, switches
  state                 TEXT NOT NULL,       -- running, passed, failed, stopped
  started_at            TEXT NOT NULL,
  finished_at           TEXT,
  requests_total        INTEGER NOT NULL DEFAULT 0,
  requests_failed       INTEGER NOT NULL DEFAULT 0,
  tests_passed          INTEGER NOT NULL DEFAULT 0,
  tests_failed          INTEGER NOT NULL DEFAULT 0,
  duration_milliseconds INTEGER
);

CREATE TABLE runner_results (
  run_identifier  TEXT NOT NULL REFERENCES runner_runs(identifier) ON DELETE CASCADE,
  iteration       INTEGER NOT NULL,
  position        INTEGER NOT NULL,
  relative_path   TEXT NOT NULL,
  request_name    TEXT NOT NULL,
  method          TEXT NOT NULL,
  outcome         TEXT NOT NULL,             -- passed, failed, error, skipped
  skipped_reason  TEXT,
  send_identifier TEXT,                      -- the history row with the details
  PRIMARY KEY (run_identifier, iteration, position)
);

CREATE TABLE runner_orders (
  collection_identifier TEXT NOT NULL REFERENCES collections(identifier) ON DELETE CASCADE,
  scope_path            TEXT NOT NULL,
  items                 TEXT NOT NULL,       -- JSON: ordered relative paths, each with an enabled flag
  PRIMARY KEY (collection_identifier, scope_path)
);

-- 0006: every send
CREATE TABLE history (
  identifier            TEXT PRIMARY KEY,
  sent_at               TEXT NOT NULL,
  collection_identifier TEXT,                -- no foreign key: history outlives a closed collection
  collection_name       TEXT,
  relative_path         TEXT,
  request_name          TEXT,
  environment_name      TEXT,
  request_type          TEXT NOT NULL,
  method                TEXT NOT NULL,
  url                   TEXT NOT NULL,       -- the final URL, secrets shortened
  host                  TEXT NOT NULL,
  status                INTEGER,             -- NULL for a network error
  status_text           TEXT,
  failure_kind          TEXT,
  duration_milliseconds INTEGER,
  request_size          INTEGER,
  response_size         INTEGER,
  request_snapshot      TEXT NOT NULL,       -- JSON: the resolved request as sent
  response_headers      TEXT,                -- JSON
  body_file             TEXT,                -- under responses/, NULL when the body was not kept
  timeline              TEXT,                -- JSON: the exchanges with timing
  tests                 TEXT,                -- JSON: assertion and test results
  tests_passed          INTEGER NOT NULL DEFAULT 0,
  tests_failed          INTEGER NOT NULL DEFAULT 0,
  run_identifier        TEXT REFERENCES runner_runs(identifier) ON DELETE CASCADE
);
CREATE INDEX history_sent_at ON history (sent_at DESC);
CREATE INDEX history_request ON history (collection_identifier, relative_path, sent_at DESC);
CREATE INDEX history_run ON history (run_identifier);

CREATE VIRTUAL TABLE history_search USING fts5 (
  url, request_name, method, status_text,
  content='history', content_rowid='rowid'
);

-- 0007: the cookie jar
CREATE TABLE cookies (
  domain       TEXT NOT NULL,
  host_only    INTEGER NOT NULL DEFAULT 0,
  path         TEXT NOT NULL,
  name         TEXT NOT NULL,
  value        TEXT NOT NULL,
  expires_at   TEXT,                         -- NULL for a session cookie
  secure       INTEGER NOT NULL DEFAULT 0,
  http_only    INTEGER NOT NULL DEFAULT 0,
  same_site    TEXT,
  created_at   TEXT NOT NULL,
  last_used_at TEXT,
  PRIMARY KEY (domain, path, name)
);

-- 0008: what is known about cached OAuth 2.0 tokens (the tokens themselves are in the Keychain)
CREATE TABLE oauth_tokens (
  collection_identifier TEXT NOT NULL,       -- '' for scratch requests
  token_identifier      TEXT NOT NULL,
  token_type            TEXT,
  scope                 TEXT,
  obtained_at           TEXT NOT NULL,
  expires_at            TEXT,
  has_refresh_token     INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (collection_identifier, token_identifier)
);

-- 0009: TLS
CREATE TABLE certificate_exceptions (
  host               TEXT NOT NULL,
  port               INTEGER NOT NULL,
  fingerprint_sha256 TEXT NOT NULL,
  subject            TEXT NOT NULL,
  trusted_at         TEXT NOT NULL,
  PRIMARY KEY (host, port)
);

CREATE TABLE client_certificates (           -- app-wide; a collection's own are in its file
  identifier       TEXT PRIMARY KEY,
  host_pattern     TEXT NOT NULL,
  kind             TEXT NOT NULL,            -- pem or pfx
  certificate_path TEXT,
  key_path         TEXT,
  pfx_path         TEXT,
  enabled          INTEGER NOT NULL DEFAULT 1,
  position         INTEGER NOT NULL
);

-- 0010: GraphQL schemas
CREATE TABLE graphql_schemas (
  collection_identifier TEXT NOT NULL,
  url                   TEXT NOT NULL,
  source                TEXT NOT NULL,       -- introspection or file
  schema                TEXT NOT NULL,       -- introspection JSON
  fetched_at            TEXT NOT NULL,
  PRIMARY KEY (collection_identifier, url)
);

-- 0011: notifications, as in Overdrive
CREATE TABLE notification_history (
  identifier TEXT PRIMARY KEY,
  kind       TEXT NOT NULL,
  title      TEXT NOT NULL,
  body       TEXT NOT NULL,
  created_at TEXT NOT NULL,
  read_at    TEXT
);
```

Whether the pure Go SQLite driver ships with FTS5 turned on is something the Sauron plan also relies on and is not verified. If it does not, history search falls back to `LIKE`, which is fine at 1,000 rows.

### 8.5 Events

Published on the event bus and forwarded to the frontend, as in Overdrive. Payload types are registered so the bindings are typed.

| Event | Payload | When |
|---|---|---|
| `collections:changed` | Collection identifier, changed, added and removed relative paths | The watcher saw changes on disk, or the app wrote files |
| `collections:registry-changed` | - | A collection was opened, closed, moved or went missing |
| `environments:changed` | Collection identifier or empty, environment name | An environment file changed, or a script wrote a variable |
| `requests:send-started` | Tab identifier, send identifier | A send began |
| `requests:send-progress` | Send identifier, phase, bytes received | During a send, at most ten times a second |
| `requests:stream-event` | Send identifier, event name, id, data | One server-sent event arrived |
| `requests:send-finished` | Send identifier, the `SendResult` without the body | A send ended, in any way |
| `scripts:console` | Level, text, source, send identifier | A script logged, or the app logged a warning for a send |
| `prompts:requested` | Prompt identifier, kind, details | The backend needs an answer: untrusted certificate, prompt variable, OAuth sign-in |
| `oauth:token-changed` | Collection identifier, token identifier | A token was fetched, refreshed or cleared |
| `runner:progress` | Run identifier, iteration, position, the result row | A request of a run finished |
| `runner:finished` | Run identifier, the totals | A run ended |
| `cookies:changed` | Domains | The jar changed |
| `history:added` | History identifier | A send was recorded |
| `sockets:message`, `sockets:state` | Tab identifier, the message or the state | v1.1, WebSocket and gRPC streams |

### 8.6 Secrets

Stored through Overdrive's `secrets.Store` (the macOS login Keychain), under these names:

| Name | Value |
|---|---|
| `rivet.environment.<collection identifier>.<environment>.<variable>` | A secret variable's value |
| `rivet.environment.global.<environment>.<variable>` | The same for a global environment |
| `rivet.oauth.<collection identifier>.<token identifier>` | JSON with the access, refresh and ID tokens |
| `rivet.proxy.password`, `rivet.proxy.<collection identifier>.password` | Proxy passwords |
| `rivet.certificate.<certificate identifier>.passphrase` | Client certificate passphrases |

The collection identifier comes from the `collections` table and stays the same for a folder, also after "Locate" moves it. Renaming an environment or a secret variable in the app renames its Keychain entry. Renaming them by editing the file by hand orphans the value, and the variable shows as empty until it is typed again.

---

## 9. Settings and configuration

Overdrive's pattern, with nothing added: five places, each for one kind of thing (section 4.2). Collections are a sixth thing, but they are the user's documents, not configuration.

### 9.1 Preferences in the `settings` table

Each feature owns its keys, named `<feature>.<setting>`, behind typed getters and setters that fall back to the default when the key is missing. Every control in the settings page applies at once.

| Key | Type | Default | Meaning |
|---|---|---|---|
| `general.restore_tabs` | bool | `true` | Reopen the tabs of the last session |
| `general.preview_tabs` | bool | `true` | A single click opens in the preview tab |
| `general.confirm_close_unsaved` | bool | `true` | Ask before closing a tab with unsaved changes |
| `general.auto_save` | bool | `false` | Write a request to its file after each edit |
| `general.auto_save_delay_milliseconds` | int | `1000` | How long after the last edit |
| `general.default_collection_folder` | path | `~/Library/Rivet` | Parent folder offered for a new collection |
| `general.language` | text | `en` | Interface language |
| `requests.timeout_milliseconds` | int | `30000` | Stop waiting after this long. `0` is no limit |
| `requests.follow_redirects` | bool | `true` | Follow 3xx responses |
| `requests.maximum_redirects` | int | `5` | Give up after this many |
| `requests.forward_authorization` | bool | `false` | Keep the `Authorization` header on a redirect to another host |
| `requests.verify_tls` | bool | `true` | Check server certificates |
| `requests.encode_url` | bool | `true` | Percent-encode the URL |
| `requests.http_version` | text | `auto` | `auto`, `1.1` or `2` |
| `requests.user_agent` | text | empty | Empty means `rivet/<version>` |
| `requests.send_no_cache` | bool | `false` | Add `Cache-Control: no-cache` |
| `requests.display_limit_bytes` | int | `10485760` | Largest body given to the viewer |
| `requests.body_limit_bytes` | int | `0` | Stop downloading after this much. `0` is no limit |
| `proxy.mode` | text | `system` | `off`, `system`, `manual`, and in v1.1 `pac` |
| `proxy.protocol` | text | `http` | `http`, `https`, `socks4`, `socks5` |
| `proxy.host`, `proxy.port` | text, int | empty | Manual proxy address |
| `proxy.username` | text | empty | The password is in the Keychain |
| `proxy.bypass` | text | empty | Comma-separated hosts that skip the proxy |
| `certificates.custom_authority_path` | path | empty | A PEM file with extra root certificates |
| `certificates.keep_system_roots` | bool | `true` | Use the system roots as well |
| `cookies.store` | bool | `true` | Save cookies from responses |
| `cookies.send` | bool | `true` | Send matching cookies |
| `cookies.clear_on_exit` | bool | `false` | Empty the jar when the app quits |
| `scripts.timeout_milliseconds` | int | `10000` | Stop a script after this long |
| `scripts.allow_requests` | bool | `true` | Let scripts send requests |
| `oauth.use_system_browser` | bool | `false` | Sign in through the default browser instead of a window of the app |
| `history.enabled` | bool | `true` | Record sends |
| `history.retention_days` | int | `30` | Delete older entries |
| `history.maximum_entries` | int | `1000` | Delete the oldest beyond this |
| `history.keep_bodies` | bool | `true` | Keep response bodies |
| `history.body_limit_bytes` | int | `5242880` | Do not keep bodies larger than this |
| `runner.keep_bodies` | bool | `true` | Default for "Keep the response bodies" |
| `runner.kept_runs` | int | `20` | Past runs kept per collection |
| `notifications.system` | bool | `true` | Show system notifications |
| `notifications.long_request_seconds` | int | `10` | Notify when a request this long finishes in the background |
| `updates.automatic` | bool | `true` | Check for updates (Overdrive's key) |

Where a request, folder or collection can override a setting, the nearest one wins: request file (`settings`), then the collection (proxy, certificates), then this table.

### 9.2 View preferences in `localStorage`

Things that only concern the window, named `rivet.<name>`:

| Key | Meaning |
|---|---|
| `rivet.appearance` | `light`, `dark` or `system` |
| `rivet.theme.light`, `rivet.theme.dark` | Theme per appearance |
| `rivet.zoom`, `rivet.motion` | Interface zoom, reduced motion |
| `rivet.sidebar.width`, `rivet.sidebar.hidden`, `rivet.sidebar.view` | Sidebar size, visibility, Collections or History |
| `rivet.layout.response` | `side` or `stacked` |
| `rivet.split.ratio` | Share of the pane given to the request |
| `rivet.console.open`, `rivet.console.height`, `rivet.console.newest_first` | Bottom panel |
| `rivet.editor.font`, `rivet.editor.font_size`, `rivet.editor.line_height` | Editor font |
| `rivet.editor.word_wrap`, `rivet.editor.tab_size`, `rivet.editor.line_numbers`, `rivet.editor.close_brackets` | Editor behavior |
| `rivet.request.hidden_tabs` | Request tabs the user chose to hide |
| `rivet.code.target`, `rivet.code.fill_variables` | Last choices in "Generate code" |
| `rivet.runner.sort` | Result order in the runner |
| `rivet.palette.recent` | Recent palette picks |
| `rivet.shortcuts` | Shortcut overrides (Overdrive's mechanism) |

### 9.3 Secrets in the Keychain

Section 8.6.

### 9.4 User content in files

| What | Where |
|---|---|
| Global environments | `environments/*.yml` in the app data folder, in the same format as a collection's environments |
| Themes | `themes/*.json` |
| Plugins | `plugins/<identifier>/plugin.json` |

Global environments are files and not rows because one codec then reads and writes every environment, and because a Bruno workspace keeps its global environments the same way, which leaves the door open to pointing at one later.

### 9.5 Entities in tables

Open collections, tabs, drafts, scratch requests, history, runs, cookies, token metadata, certificate exceptions, app-wide client certificates, cached GraphQL schemas, notifications (section 8.4). Each has a repository, a service and a frontend store, like `ssh_connections` in Overdrive.

---

## 10. Backend architecture

Go, laid out like Overdrive: `src/features/<name>` slices that never import each other, `src/domain` for shared types, `src/shared` for helpers, `src/app` for wiring.

### 10.1 Feature slices

| Slice | Owns |
|---|---|
| `collections` | The registry of open collections, the tree index, reading and writing collection, folder and request files, moves, renames, clones, the file watcher |
| `opencollection` (in `src/shared`) | The YAML codec: file to model and back, keeping unknown keys |
| `environments` | Collection and global environments, the active environment, `.env` files, secret values through the secret store |
| `variables` | Scope resolution, `{{...}}` filling, dynamic variables, the "which variables apply here" view |
| `sending` | The send pipeline (10.4): resolve, build, send, record. Cancellation. Server-sent events |
| `transport` (in `src/shared`) | The HTTP client: connection settings, proxy, TLS, tracing, decoding, redirects |
| `authentication` | One signer per auth mode. Inheritance |
| `oauth` | OAuth 2.0 flows, the token cache, the sign-in window or browser listener |
| `scripting` | The JavaScript engine, the `bru`, `req`, `res` API, bundled libraries, assertions, tests |
| `runner` | Runs: ordering, iterations, data files, flow control, results, reports |
| `history` | Recording sends, body files, search, pruning |
| `cookies` | The jar and its manager |
| `certificates` | Custom CA, client certificates, exceptions |
| `importing` | cURL and HAR parsing in Go. Receives converted collections from the frontend (section 11) and writes them |
| `exporting` | Zip, environment JSON, reports |
| `graphql` | Introspection and the schema cache |
| `sockets` (v1.1) | WebSocket connections |
| `remoteprocedures` (v1.1) | gRPC: reflection, proto files, calls and streams |
| `tabs` | Open tabs, drafts, scratch requests |
| `settings`, `themes`, `plugins`, `updates`, `notifications`, `windowchrome` | Copied from Overdrive |

`sending` needs variables, auth, scripts, cookies, history and the transport. It declares an interface for each, and `src/app` supplies the adapters, as Overdrive does for its own features.

### 10.2 Services bound to the frontend

Every exported method becomes a typed TypeScript function in `frontend/bindings`.

| Service | Methods |
|---|---|
| `Collections` | `List`, `Create`, `Open`, `Close`, `Locate`, `Delete`, `Reorder`, `Tree`, `ReadRequest`, `SaveRequest`, `CreateRequest`, `CreateFolder`, `Rename`, `Move`, `Clone`, `Trash`, `ReadFolder`, `SaveFolder`, `ReadCollection`, `SaveCollection`, `SetFolderExpanded`, `SetScriptsAllowed`, `ConvertLegacy`, `RevealInFinder` |
| `Environments` | `List`, `Read`, `Save`, `Create`, `Rename`, `Clone`, `Delete`, `SetActive`, `Active`, `RevealSecret`, `Import`, `Export`, `ReadDotEnv`, `SaveDotEnv` |
| `Variables` | `Resolve` (every variable that applies to a request, with scope and overrides), `Preview` (fill a text), `ClearRuntime`, `SetFromSelection` |
| `Sending` | `Send`, `Cancel`, `ResponseBody` (a page of the body in a view), `FilterBody`, `SaveBody`, `Resolved` (the request as it would be sent, for cURL and code) |
| `OAuth` | `Token`, `Fetch`, `Refresh`, `Clear` |
| `Prompts` | `Answer` (the reply to a `prompts:requested` event) |
| `Runner` | `Start`, `Stop`, `Run`, `Runs`, `Results`, `SaveOrder`, `Order`, `Report`, `PreviewDataFile` |
| `History` | `List`, `Search`, `Read`, `ForRequest`, `Delete`, `DeleteOlderThan`, `Clear` |
| `Cookies` | `Domains`, `ForDomain`, `Save`, `Delete`, `DeleteDomain`, `Clear` |
| `Certificates` | `ClientCertificates`, `SaveClientCertificate`, `DeleteClientCertificate`, `Exceptions`, `DeleteException`, `Inspect` (read a certificate file and describe it) |
| `Importing` | `Detect` (say what a file or text is), `ParseCurl`, `ParseHar`, `WriteCollection`, `ReadLegacyFiles` |
| `Exporting` | `ZipCollection`, `Environment`, `Report` |
| `GraphQL` | `Introspect`, `LoadSchemaFile`, `Schema` |
| `Tabs` | `List`, `Open`, `Close`, `Reorder`, `Focus`, `SaveViewState`, `SaveDraft`, `DiscardDraft`, `CreateScratch`, `SaveScratchTo` |
| `Sockets`, `RemoteProcedures` (v1.1) | `Connect`, `SendMessage`, `Disconnect`, `Methods`, `Call`, `EndStream` |
| From Overdrive | `Settings` getters and setters per feature, `Themes`, `Plugins`, `Updates`, `Notifications` |

### 10.3 The collection store

| Part | Design |
|---|---|
| Index | On open, walk the folder once. For each `.yml` file read only as far as the `info` block and the method, which sit at the top of the file. Keep the result in memory as a tree of `Item`s. No database cache in v1: reading a few thousand small file headers should take well under a second on an SSD (to be measured in M0) |
| Full parse | On demand, when a request is opened, sent, run, or needed for a URL search. Parsed requests are cached until their file changes |
| Watcher | The first choice is the `fsnotify` library. On macOS it uses kqueue and holds one file descriptor per watched file, which is a problem for a collection of several thousand files. M0 compares three options: `fsnotify` with a raised descriptor limit, macOS FSEvents called through `purego` (Overdrive already depends on it, so no cgo), and a plain scan of modification times every two seconds and when the window gets focus. The scan is the fallback and may be good enough alone |
| Debounce | Changes are gathered for 150 ms and sent as one `collections:changed` event |
| Our own writes | Each write records the path and the new modification time, so the watcher does not report it back as an outside change |
| Search by URL | The palette searches names from the index at once, and URLs from a background pass that parses every request after the collection opens |

### 10.4 The send pipeline

One send, from the click to the result. Each step can fail, and a failure skips to "Record".

```
 Send(tab)
   |
   1  Load        the saved request, or the draft when the tab has unsaved edits
   2  Inherit     collect headers, auth, variables, scripts and tests from the collection
   |              and each folder down to the request
   3  Variables   set "before the request" variables (collection, folders, request)
   4  Scripts     run the pre-request scripts in the collection's order (sandwich or sequential).
   |              They may change the request, set variables, skip or stop
   5  Prompts     ask for any {{?prompt}} variables
   6  Fill        replace {{variables}} everywhere, note the ones with no value
   7  Auth        apply the auth mode. OAuth 2.0 may first fetch or refresh a token,
   |              which is its own exchange in the Timeline
   8  Build       URL (encoding, path parameters, query), headers (defaults, inherited, own),
   |              body (text, form, multipart or file stream), cookies from the jar
   9  Transport   pick proxy, TLS settings and client certificate for the host. Send with tracing.
   |              Handle Digest and NTLM handshakes and redirects, one exchange each
  10  Receive     stream the body to a file, decode it, record sizes and timing. Store cookies
  11  Variables   evaluate "from the response" variables
  12  Scripts     run the post-response scripts
  13  Check       evaluate assertions, then run the test scripts
  14  Record      write the history entry, publish requests:send-finished
```

| Concern | Design |
|---|---|
| Cancellation | Every send has a `context.Context`. Cancel stops whichever step is running, including a script and a prompt |
| Concurrency | Sends from different tabs run at the same time. Runtime variables and the cookie jar are guarded by locks. Two sends that write the same environment file are queued through the `environments` service |
| The exact request | Steps 8 and 9 record what really went on the wire. The Timeline is built from that record and never from the model |
| Large uploads | File bodies and multipart file parts are streamed from disk |
| Large downloads | The body goes to `responses/` as it arrives. The frontend asks for it in pages through `Sending.ResponseBody`, or loads it through a local asset route for previews (images, PDF, video), so it never passes through the bindings as one large string. That Wails v3 can serve such a route from Go is unverified (M0) |

### 10.5 Transport

Built on Go's `net/http`, with one `http.Transport` per distinct combination of proxy, TLS settings and client certificate, reused across sends so connections stay warm.

| Need | How |
|---|---|
| Timing | `net/http/httptrace` gives the DNS, connect, TLS, first byte and done events |
| HTTP/2 | Built into `net/http`. Forced or disabled per the setting |
| Redirects | `CheckRedirect` returns "do not follow", and the pipeline follows by hand, so each hop is an exchange and the limits and the `Authorization` rule are ours |
| Decoding | Automatic decoding is turned off. The pipeline decodes gzip and deflate (standard library), Brotli and zstd (libraries) itself, to know both sizes |
| TLS | Custom root pool (system roots plus the custom CA), `InsecureSkipVerify` only when verification is off or the host has an exception, in which case the fingerprint is compared by hand. Client certificates from PEM pairs or PFX files |
| Proxy | HTTP and HTTPS proxies through `Transport.Proxy`. SOCKS through `golang.org/x/net/proxy`. The bypass list is matched before the proxy is chosen |
| Cookies | Our own jar (the `cookies` table) implementing the `http.CookieJar` interface, using the public suffix list |
| Server-sent events | The body is read line by line and each event is published as it completes |

Proposed libraries. All are from memory and need checking for maintenance, license and pure-Go builds in M0:

| Purpose | Library | Note |
|---|---|---|
| YAML with node access | `go.yaml.in/yaml/v3` | Already in Overdrive |
| JavaScript engine | `github.com/dop251/goja` | Pure Go. See 10.6 |
| Brotli, zstd | `github.com/andybalholm/brotli`, `github.com/klauspost/compress` | Pure Go |
| SOCKS, public suffix list | `golang.org/x/net` | |
| Digest auth | `github.com/icholy/digest`, or about 150 lines of our own | |
| NTLM | `github.com/Azure/go-ntlmssp` | |
| AWS Signature v4 | `github.com/aws/aws-sdk-go-v2/aws/signer/v4` | Only the signer |
| PFX files | `software.sslmate.com/src/go-pkcs12` | |
| JSONPath (RFC 9535) | `github.com/theory/jsonpath` | |
| XPath | `github.com/antchfx/xmlquery` | |
| Fake data for `$random...` | `github.com/brianvoe/gofakeit` | The variable names must match Bruno's list. Coverage unverified |
| File watching | `github.com/fsnotify/fsnotify` | See 10.3 |
| CSV | Standard library | |
| JUnit XML, HTML report | Standard library templates | |
| WebSocket (v1.1) | `github.com/coder/websocket` | Already an indirect dependency of Overdrive |
| gRPC (v1.1) | `google.golang.org/grpc`, `github.com/bufbuild/protocompile`, `google.golang.org/protobuf/types/dynamicpb` | Dynamic messages from reflection or proto files |
| OAuth 1.0 (v1.1) | Our own signer, checked against the RFC 5849 examples | |

OAuth 2.0 is written by hand on top of our transport (a few hundred lines), not with a library, so that token requests go through the same proxy, TLS and Timeline as everything else.

### 10.6 Scripting

**Engine.** The first choice is `goja`, a JavaScript engine written in Go. It keeps the build free of cgo, like the rest of Overdrive, and one engine instance per send is cheap. Bruno's Safe Mode uses QuickJS. What has to be proven in M0: that `goja` runs the bundled libraries (Chai, Moment, crypto-js, tv4, jsonwebtoken, lodash, ajv), that `async` and `await` work with our request functions, and that a runaway script can be interrupted. The fallback is QuickJS compiled to WebAssembly and run through the pure-Go `wazero` runtime, which is the same engine Bruno uses. I have not tested either.

**Shape.** One fresh engine per send. The libraries are JavaScript bundles embedded in the binary and loaded on first `require`. `bru`, `req` and `res` are Go objects exposed to the script. Calls that wait (`bru.sendRequest`, `bru.runRequest`, `bru.sleep`, cookie jar calls) return promises that Go resolves.

**The API.** The same names as Bruno 4.4, taken from its JavaScript reference. "No" in the last column means the call exists but fails with a message that says why.

| Object | Methods and properties | v1 |
|---|---|---|
| `req` | `getUrl`, `setUrl`, `getHost`, `getPath`, `getQueryString`, `getPathParams`, `getMethod`, `setMethod`, `getName`, `getAuthMode`, `getTags`, `getHeader`, `getHeaders`, `setHeader`, `setHeaders`, `deleteHeader`, `deleteHeaders`, `getBody`, `setBody`, `setTimeout`, `getTimeout`, `setMaxRedirects`, `getExecutionMode`, `disableParsingResponseJson` | Yes |
| `req.headerList` | `get`, `one`, `all`, `count`, `has`, `find`, `filter`, `indexOf`, `each`, `map`, `reduce`, `toObject`, `toString`, `toJSON`, `add`, `upsert`, `remove`, `clear`, `populate`, `repopulate`, `assimilate` | Yes |
| `req` | `onFail` | No (Developer Mode only in Bruno) |
| `res` | Properties `status`, `statusText`, `headers`, `body`, `responseTime`, `url`. Methods `getStatus`, `getStatusText`, `getHeader`, `getHeaders`, `getBody`, `setBody`, `getUrl`, `getResponseTime`, `getSize`. `res.headerList` (read-only). Callable as `res('path')` | Yes |
| `bru` environment | `getEnvName`, `getEnvVar`, `setEnvVar`, `hasEnvVar`, `deleteEnvVar`, `getAllEnvVars`, `deleteAllEnvVars`, `getGlobalEnvVar`, `setGlobalEnvVar`, `hasGlobalEnvVar`, `deleteGlobalEnvVar`, `getAllGlobalEnvVars`, `deleteAllGlobalEnvVars` | Yes |
| `bru` variables | `getVar`, `setVar`, `hasVar`, `deleteVar`, `deleteAllVars`, `getAllVars`, `getCollectionVar`, `setCollectionVar`, `hasCollectionVar`, `deleteCollectionVar`, `deleteAllCollectionVars`, `getCollectionName`, `getFolderVar`, `getRequestVar`, `getProcessEnv` | Yes |
| `bru` OAuth | `getOauth2CredentialVar`, `resetOauth2Credential` | Yes |
| `bru` runner | `setNextRequest`, `runner.setNextRequest`, `runner.skipRequest`, `runner.stopExecution`, `runner.iterationData.has`, `.get`, `.stringify`, `.unset`, `runner.iterationIndex`, `runner.totalIterations` | Yes |
| `bru` utilities | `sendRequest`, `runRequest`, `sleep`, `interpolate`, `cwd`, `isSafeMode` (always true), `getTestResults`, `getAssertionResults` | Yes |
| `bru.cookies` | `get`, `has`, `one`, `all`, `count`, `idx`, `indexOf`, `toObject`, `toString`, `each`, `find`, `filter`, `map`, `reduce`, `add`, `upsert`, `remove`, `delete`, `clear`, and `jar()` with `setCookie`, `setCookies`, `getCookie`, `hasCookie`, `getCookies`, `deleteCookie`, `deleteCookies`, `clear` | Yes |
| `bru` | `getSecretVar`, `visualize` | No |
| `bru.grpc` | `request.*`, `response.*` | v1.1 |
| Globals | `test`, `expect`, `console`, `require`, `atob`, `btoa`, `setTimeout`, `clearTimeout` | Yes |

About 150 methods. Most are one-line accessors over the request, the response and the variable scopes.

**Assertions** do not need the engine for simple expressions (`res.status`, `res.body.a.b`): those are evaluated in Go. Anything else (`res('...')`, arithmetic) is evaluated as a JavaScript expression.

### 10.7 The runner

A run is a loop over the pipeline of 10.4 with shared runtime variables and cookies.

| Part | Design |
|---|---|
| Plan | The requests in scope, in sidebar order or the saved order, filtered by tags and by type (HTTP and GraphQL only) |
| Iterations | For each iteration: load the data row, then walk the plan. `setNextRequest` changes the index. A guard stops a run after 10,000 requests in one iteration, so a loop cannot run forever |
| Results | Each send is a history row linked to the run. The run row holds the totals. Progress is published per request |
| Stop | Cancels the current send and marks the run as stopped |
| Reports | Built from the stored results, so a report can be made for a past run |
| Running in the background | A run belongs to the backend, not to its tab. Closing the tab does not stop it, and the collection tab shows it as running |

### 10.8 Prompts

Some steps need the user in the middle of a send: an untrusted certificate, a prompt variable, an OAuth sign-in. This uses the mechanism of Overdrive's SSH gatekeeper: the backend publishes `prompts:requested` with an identifier and blocks on a channel, the frontend shows the dialog and calls `Prompts.Answer(identifier, answer)`, and the send continues or stops. A prompt has a timeout (two minutes, five for OAuth) and is cancelled with the send. The runner never prompts: it fails the request with the reason.

### 10.9 Failure kinds

Added to Overdrive's `failures` package. The frontend reacts to the kind, and the message is already written for the user.

| Kind | Example message | What the frontend offers |
|---|---|---|
| `collection_missing` | "The folder ~/APIs/orders-api is not there any more." | Locate, Remove |
| `collection_unreadable` | "opencollection.yml could not be read: line 12, unexpected key." | Open the file |
| `file_conflict` | "Create order was changed on disk." | Keep mine, Load, Compare |
| `variable_cycle` | "The variables a and b refer to each other." | Open the environment |
| `file_not_found` | "The file invoice.pdf used in the body does not exist." | Choose a file |
| `dns_failed` | "Could not resolve staging.api.example.com." | - |
| `connection_refused`, `connection_reset` | "Nothing is listening on localhost:8080." | - |
| `timeout` | "No response after 30 s." | Open the request settings |
| `tls_untrusted` | "The server's certificate is not trusted." | The certificate prompt |
| `tls_handshake` | "The TLS handshake failed: the server wants a client certificate." | Open the certificate settings |
| `proxy_failed` | "The proxy proxy.corp:3128 refused the connection." | Open the proxy settings |
| `too_many_redirects` | "Stopped after 5 redirects." | Open the request settings |
| `auth_failed` | "The token request returned 401: invalid_client." | Open the Auth tab |
| `oauth_cancelled` | "The sign-in window was closed." | Try again |
| `script_error` | "TypeError: x is undefined, post-response line 4." | Jump to the line |
| `script_timeout` | "The pre-request script ran longer than 10 s." | Open the script settings |
| `script_unsupported` | "bru.getSecretVar is not available in Rivet." | - |
| `cancelled` | "Cancelled." | - |
| `import_unrecognised` | "This file is not a format Rivet can import." | The list of formats |

---

## 11. Frontend architecture

Angular 22 as in Overdrive: zoneless, standalone components, signals, CodeMirror 6, Phosphor icons.

```
frontend/src/app/
  core/            runtime bridge, theme, shortcuts, dialogs, plugins, i18n (from Overdrive)
    collections/   collections-store, tree model
    tabs/          tabs-store, request-draft-store
    environments/  environments-store, variables-store
    sending/       send-store (one state per tab), console-store
    prompts/       prompts-store (answers prompts:requested)
  shared/          icon, dialog-frame, tab-strip, select-menu, code-editor ... (from Overdrive)
                   key-value-table, variable-field, method-badge, split-pane, timing-bars (new)
  features/
    workspace-shell, title-bar, status-bar, sidebar, command-palette, settings (from Overdrive, new content)
    collection-tree, history-list
    request-tabs, url-bar, request-editor (one folder per tab), response-pane
    environments, collection-settings, folder-settings
    runner, graphql, websocket, grpc
    console-panel, import, code-generation, cookies, welcome
```

| Topic | Design |
|---|---|
| Stores | Signal stores, one per concern, as in Overdrive. They call the bound services and listen to the runtime events of section 8.5. Components read stores and emit outputs |
| Drafts | `request-draft-store` holds the edited copy of each open request. Every edit updates the draft signal, marks the tab as changed when the draft differs from the saved request, and (debounced by one second) calls `Tabs.SaveDraft`. Save writes the file and drops the draft |
| Two-way URL and params | One function parses the URL into parts and one builds it back. Both the URL bar and the Params table edit the same draft fields |
| Editor | Overdrive's `code-editor` wrapper around CodeMirror 6, extended with: JSON, XML, JavaScript and GraphQL (`cm6-graphql`) languages, a variable extension (chip decoration, hover card, autocomplete) shared by every editor and by single-line fields, JSON linting that tolerates `{{variables}}`, and a read-only mode for responses that loads long bodies in pages |
| Large lists | The collection tree, the history, the console and the WebSocket log render only the visible rows |
| Code generation | The `httpsnippet` package runs in the frontend on the resolved request from `Sending.Resolved` |
| Import conversion | Proposal: run Bruno's MIT-licensed converter package in the frontend for Postman, Insomnia, OpenAPI and WSDL, and its `.bru` parser for legacy collections. The result (a collection as JSON) goes to `Importing.WriteCollection`, which writes the YAML. This reuses the conversions Bruno users already rely on, including the `pm` to `bru` script translation. cURL and HAR are parsed in Go because they are simple and useful without the window. If the packages do not run in a webview (M0), the converters are ported to Go one format at a time, Postman and OpenAPI first |
| GraphQL | The `graphql` package builds the schema from the introspection result for the editor and the explorer |
| Previews | Rendered HTML goes into a sandboxed `iframe` with no scripts and no same-origin access. Images, PDF, audio and video load from the local asset route |
| Dialogs | Loaded on first use with `@defer`, as in Overdrive |
| Commands | Each feature registers its commands with the `CommandRegistry` at start |
| Translations | Every string goes through Overdrive's i18n pipe from day one. Only English is written |

---

## 12. Keyboard shortcuts and commands

Every row is a command in the `CommandRegistry`, shown in the palette and rebindable. Defaults follow Bruno where it has one, so habits carry over.

| Command | Default | Group |
|---|---|---|
| Send the request, or cancel it | `Cmd+Enter` | Request |
| Save | `Cmd+S` | Request |
| Save all | `Cmd+Shift+S` | Request |
| New request | `Cmd+N` | Request |
| New scratch tab | `Cmd+T` | Tabs |
| Close the tab | `Cmd+W` | Tabs |
| Close all tabs | `Cmd+Shift+W` | Tabs |
| Reopen the closed tab | `Cmd+Shift+T` | Tabs |
| Next and previous tab | `Cmd+Shift+]`, `Cmd+Shift+[` | Tabs |
| Recently used tab | `Ctrl+Tab` | Tabs |
| Go to tab 1 to 8, last tab | `Cmd+1` to `Cmd+8`, `Cmd+9` | Tabs |
| Focus the URL | `Cmd+L` | Request |
| Go to the Params, Body, Headers, Auth, Vars, Script, Tests, Docs tab | `Option+1` to `Option+8` | Request |
| Format the body | `Shift+Option+F` | Editor |
| Find in the editor or the response | `Cmd+F` | Editor |
| Variable autocomplete | `Ctrl+Space` | Editor |
| Copy as cURL | `Cmd+Shift+C` | Request |
| Generate code | `Cmd+Shift+G` | Request |
| Clone the request | `Cmd+D` | Sidebar |
| Rename | `Enter` in the sidebar | Sidebar |
| Delete | `Cmd+Backspace` | Sidebar |
| Filter the sidebar | `Cmd+Shift+F` | Sidebar |
| Show or hide the sidebar | `Cmd+B` | View |
| Show or hide the console | `Cmd+J` | View |
| Response beside or below | `Cmd+Shift+J` | View |
| Command palette | `Cmd+K` | Application |
| Edit the environments | `Cmd+E` | Environments |
| Switch the environment | `Cmd+Shift+E` | Environments |
| Import | `Cmd+O` | Application |
| Run the collection or folder | `Cmd+Shift+R` | Runner |
| Cookies | `Cmd+Shift+K` | Application |
| Settings | `Cmd+,` | Application |
| Zoom in, out, reset | `Cmd+=`, `Cmd+-`, `Cmd+0` | View |

Two deliberate differences from Bruno: `Cmd+J` opens the console (Bruno uses it to change the layout) and `Cmd+F` searches the editor in focus (Bruno uses it for the sidebar search), because that is what those keys do in most Mac apps.

Commands without a default shortcut: New collection, Open a collection, Close the collection, New folder, Reveal in the sidebar, Show in Finder, Clear the response, Save the response to a file, Show the variables, Clear the runtime variables, Clear the cookies, Clear the history, Get a new token, Clear the token, Load the GraphQL schema, Switch theme, Reload the collections, Open the data folder, Check for updates.

---

## 13. Errors and edge cases

| Situation | Behavior |
|---|---|
| A request file is edited outside the app while open without changes | The tab reloads quietly |
| The same, with unsaved changes | The "Changed on disk" dialog. Until answered, Save is blocked so nothing is overwritten by accident |
| A request file is deleted outside the app while open | The tab stays, marked "deleted on disk". Save writes it again |
| A file is renamed outside the app | Seen as a delete and an add. An open tab follows when the content matches |
| Two requests in a folder would get the same file name | The second gets a numeric suffix. Names differing only by case are treated as the same, for case-insensitive disks |
| A YAML file does not parse | Warning icon in the tree, opens as text, the rest of the collection loads |
| A collection folder is on a disk that is not mounted | "Missing" state. It comes back by itself when the disk does |
| The collection is in a synced folder (Dropbox, iCloud) | Works. Conflict copies made by the sync tool appear as extra requests, which is the honest thing to show |
| A variable refers to itself | Left as written, with a warning |
| A variable has no value | Sent as written, red in the field, warned in the console |
| The URL has no scheme | `http://` is added, as Bruno does |
| The URL is empty | Send is disabled |
| A JSON body is not valid JSON | Sent anyway. The editor shows the error. Some APIs want odd bodies, and blocking would be worse |
| A body file is missing | The send fails before anything goes on the wire |
| The response is larger than the display limit | Shown in part, with "Save to a file" and "Open anyway" |
| The response is still arriving and very large | A live byte counter and Cancel. Nothing is held in memory |
| The disk is full while saving a body | The send fails with that reason, and the partial file is removed |
| The response has no `Content-Type`, or a wrong one | The first bytes are sniffed. The view can always be changed by hand |
| The body is not valid in its declared character set | Shown with replacement characters and a note. Hex and Raw still show the real bytes |
| A redirect goes to another host | The `Authorization` header is dropped unless the request says to keep it |
| A redirect loop | Stops at the limit, with every hop in the Timeline |
| The server's certificate is untrusted | The certificate prompt. The runner fails the request and does not prompt |
| An OAuth token request fails | The send stops there. The token exchange is shown in the Timeline with the server's error text |
| The OAuth window is closed by the user | `oauth_cancelled`. Nothing is sent |
| A token expires during a run | Refreshed before the next request when "Refresh when it expires" is on |
| A script loops forever | Stopped at the script timeout |
| A script changes the request into something invalid | The build step fails with the reason, attributed to the script |
| `bru.runRequest` calls itself | A depth limit of 10 |
| Two tabs edit the same environment | The environments dialog is the only editor, and it is modal |
| A script writes an environment variable while the dialog is open | The dialog shows a note that the file changed and offers to reload |
| The app quits during a send | The send is cancelled and recorded as cancelled |
| The app quits during a run | The run is marked as stopped at the next launch |
| The app crashes with unsaved edits | Drafts are restored with the tabs |
| A second copy of the app is started | Overdrive's single-instance guard brings the first window forward |
| A file is opened with the app from Finder (`.yml` in a collection) | The collection opens and the request gets a tab |
| A Bruno collection uses a feature Rivet lacks (Apps, gRPC before v1.1) | The item is shown with a muted "not supported yet" label and is left untouched on disk |
| History grows large | Pruned by age and count. Body files without a row are removed at launch |

---

## 14. Security and privacy

| Topic | Design |
|---|---|
| No network use of its own | The app sends the user's requests and checks for updates. Nothing else. No telemetry, no crash reports, no fonts or scripts loaded from the internet |
| Secrets at rest | Keychain only. Not in collection files, not in the database, not in `localStorage`, not in logs |
| Secrets on screen and in records | Shortened in the Timeline, console, history, reports and generated code unless the user reveals them. History stores the shortened form, so it cannot leak them later |
| Scripts are code from a folder | A collection from someone else can contain scripts. They run in a sandbox with no file system and no process access, and can only reach the network through the app's request functions. On first open of a collection with scripts, the user is told and can open it with scripts off (`scripts_allowed`) |
| What a script can still do | Read every variable in scope, including secrets, and send them somewhere with `bru.sendRequest`. That is inherent to the feature and the same in Bruno and Postman. The notice says so in plain words. `scripts.allow_requests` turns script requests off entirely |
| Script limits | A time limit per script, a depth limit for nested requests, and a memory limit if the engine supports one (unverified for `goja`) |
| TLS | Verification on by default. Turning it off is visible in the status bar at all times. Exceptions are per host and pinned to a certificate fingerprint |
| HTML previews | Rendered in a sandboxed frame without scripts and without access to the app. Turning scripts on is per response |
| The OAuth window | A separate webview that shows its address, shares nothing with the main window and is closed after the flow. Its cookies are kept (so a provider session lasts) and "Clear the sign-in sessions" in the settings removes them |
| File references | A body file path from a collection may point anywhere on disk. The first send of a request that reads a file outside its collection folder asks for confirmation, so an imported collection cannot quietly upload `~/.ssh/id_ed25519` |
| Imports | Parsed locally. Imported scripts are never run during import |
| Cookies | Stored in the database in plain form, like a browser profile. The cookies dialog says so |
| Database | Holds history and cookies. It lives in the user's Application Support folder with the default permissions, like Overdrive's |
| Updates | Signed and notarized builds, checked by the Wails updater as in Overdrive |
| Other platforms | Overdrive's secret store falls back to a file only the user can read on Windows and Linux. Before shipping there, it should use the Windows Credential Manager and the Secret Service. Not in this plan |

---

## 15. Testing

Overdrive's conventions: tests next to the code, table-driven for parsers, `vitest` for the frontend.

| Area | How |
|---|---|
| File codec | Golden files. Every sample from Bruno's docs, plus collections written by Bruno 4.4, must load and save back byte for byte when nothing changed, and keep unknown keys when something did |
| Variables | Table tests for precedence, nesting, cycles, object paths, typed values and each dynamic variable name |
| Auth signers | Published test vectors: the AWS Signature v4 test suite, the Digest examples in RFC 7616, the OAuth 1.0 examples in RFC 5849. NTLM against a recorded handshake |
| OAuth 2.0 | A small fake authorization server in the tests, for each grant type, refresh and error |
| Transport | `httptest` servers for redirects, compression, cookies, timeouts, proxies, TLS with a custom CA and with client certificates, HTTP/2, slow and very large bodies |
| Script API | One test per documented method of `bru`, `req` and `res`, written as small scripts with expected results. The same scripts can be run in Bruno to confirm they mean the same thing there |
| Libraries in the engine | Each bundled library has a smoke script |
| Assertions | A table of every operator against matching and non-matching values |
| Runner | Flow control, data files, tags, stop on failure, the loop guard, report output compared with golden files |
| Importers | Fixture files per format, including messy real-world Postman exports, compared with expected collections |
| Compatibility with Bruno | A checklist run by hand before each release: open a Rivet-made collection in Bruno, open a Bruno-made collection in Rivet, edit in each, confirm nothing is lost. Bruno keeps a test collection in its repository (`bruno-tests`) that may serve as the fixture. I have not looked at it closely |
| Frontend | `vitest` for stores and pure functions (URL and params sync, draft diffing, variable parsing). Component tests for the key-value table and the variable field |
| Performance checks | Scripts that generate a 5,000-request collection and serve a 500 MB response, with time and memory recorded per release. The targets in this plan are goals, not measurements |

---

## 16. Build, packaging and milestones

### 16.1 Build

Overdrive's setup, renamed: `wails3 dev` for development, `wails3 task bindings` to regenerate the TypeScript bindings, Taskfiles for the macOS app bundle, signing and notarization, GitHub Actions for lint, tests and releases, Conventional Commits and the release script. Bundle identifier `app.rivet.desktop` (a placeholder). The app registers itself for `opencollection.yml` so a collection can be opened from Finder.

### 16.2 Milestones

Sizes are rough guesses for one person working with a coding agent. Nothing here has been estimated from real work.

| Milestone | Content | Done when | Guess |
|---|---|---|---|
| M0 Spikes | The file codec against real Bruno 4.4 collections (and the open points of 8.2). `goja` with the bundled libraries, promises and interruption. A second window for OAuth. Serving large bodies to the webview. Bruno's converter packages in a webview. Reading the macOS proxy settings. The file watcher options. FTS5 in the SQLite driver | Each open point has an answer and the plan is corrected | 1 week |
| M1 Skeleton and first request | Fork Overdrive and strip it. Shell, sidebar, tabs. Open and create a collection, the tree, live reload. HTTP requests with params, headers and all body types. Response viewer with JSON, raw and headers. Save. Scratch requests. cURL paste | A Bruno collection opens, a request can be edited, sent and saved, and Bruno still opens the folder | 3 weeks |
| M2 Variables and auth | Environments dialog, six scopes, secrets in the Keychain, dynamic and prompt variables, the variable field (chips, hover, autocomplete). Auth: inherit, none, Basic, Bearer, API key, Digest, OAuth 2.0, AWS, NTLM, WSSE. Collection and folder tabs | A real API with OAuth 2.0 client credentials and per-environment URLs works end to end | 3 weeks |
| M3 Scripts and tests | The engine and the API, libraries, both script orders, assertions, tests, the console, the Timeline, script errors | Bruno's documented script examples run with the same results | 3 weeks |
| M4 Runner and records | Runner with data files, tags, flow control, reports, past runs. History with search. Cookies. Proxy. Certificates and the certificate prompt | A smoke test folder runs against a CSV file and writes a JUnit report | 2 weeks |
| M5 Import and GraphQL | Import dialog: Postman, OpenAPI, cURL. Export. Code generation. GraphQL with introspection and the explorer. Server-sent events | A real Postman export imports with its scripts and runs | 2 weeks |
| M6 Finish | Command palette, all settings sections, themes, plugins, updates, welcome screen, large-collection and large-response work, signing and notarization | 1.0 on my own machine for daily use | 2 weeks |
| M7 Version 1.1 | WebSocket, gRPC, OAuth 1.0, implicit grant, PAC, `.bru`, Insomnia, HAR and WSDL import, Postman export, response examples, parallel runs | Each ships when ready | Open |

M1 alone is already useful as a viewer and sender for Bruno collections. If time runs short, M5's import and M4's runner are the parts that can move without blocking daily use.

---

## 17. Risks and open questions

### Risks

| Risk | Why it matters | What reduces it |
|---|---|---|
| The OpenCollection format keeps moving | It is at 1.0.0 and Bruno's own docs disagree with themselves in places. A change could break compatibility | Keep unknown keys. Golden files from real Bruno versions. Read-only mode for a newer major version |
| Script compatibility is a long tail | About 150 API methods and ten libraries. Small differences show up in other people's scripts | One test per method. The same test scripts run in Bruno. A clear "not supported" error instead of a silent difference |
| `goja` cannot run a library, or has no usable interrupt or memory limit | The scripting plan depends on it | M0 spike, with QuickJS on `wazero` as the fallback |
| The converter packages do not run in a webview | Import would need Go ports | M0 spike. Port Postman and OpenAPI first |
| Wails v3 cannot watch a second window's navigation | The embedded OAuth flow depends on it | The system browser with a local listener works without it |
| File watching on macOS at scale | Descriptor limits with kqueue | Three options are compared in M0, and a plain scan is enough to ship |
| Scope | "Match Bruno" is a large surface, and Bruno ships fast | The parity table in 3.6 is the contract. Everything marked "No" or "Later" stays out of v1 |
| Large responses in a webview | The system webview is not under our control the way Electron's is | Never hand it more than the display limit. Page through the rest |
| Bruno's license terms for the pieces we reuse | The repository is MIT, but I have not read the license file of each package | Check the converter and language packages before depending on them |

### Open questions

1. **Is the Bruno file format the right native format?** Answered 2026-12-18: I have no Bruno or Postman collections to carry over, so compatibility with existing work is not a reason. The plan keeps Bruno's format anyway. It is a published format, so there is nothing to design and document. Scripts and examples written for Bruno apply as they are. Bruno and its CLI stay available on the same folder as a fallback. What changes is priority: `.bru` conversion moved from v1 to v1.1, and if the M0 spike shows the format is hard to follow, a format of our own is a cheaper fallback than it would have been, because nothing has to be migrated.
2. **Should `.bru` collections be editable in place?** Answered 2026-12-18: no. There are none to edit.
3. **Do you need Developer Mode scripts?** Answered 2026-12-18: no. Scripts stay in the sandbox, with the built-in libraries only. No npm packages and no file access.
4. **Workspaces: really out?** Bruno groups collections into workspaces and keeps global environments there. I kept one flat list. If you want to split, say, PPFA and personal collections, a simple switcher could be added.
5. **Which protocols matter for 1.0?** Answered 2026-12-18: I do not use WebSocket or gRPC daily, so both stay in 1.1. Version 1 is HTTP/REST, GraphQL and server-sent events.
6. **Is history wanted by default?** Answered 2026-12-18: yes. History is on by default, kept for 30 days or 1,000 entries, and can be turned off in the settings or per collection.
7. **A CLI?** Bruno's CLI may work on our folders, which would cover CI use. A `rivet run` subcommand is possible later because the engine is in Go and Overdrive already has a subcommand structure.
8. **macOS only for now?** The same question as in the other two plans.
9. **Personal tool or something to publish?** If it is published, signing, the updater, the license notice for Overdrive's code, and a clear statement that it is not affiliated with Bruno all matter. The name also needs a check: I did not search for existing products called Rivet.
10. **Accent color and name.** Blue and "Rivet" are placeholders that fit the file name you asked for.

---

## 18. Sources

Overdrive, reviewed locally at commit `e33df1e` (release 0.25.0):

- [Repository](https://github.com/on-overdrive/overdrive), [conventions](https://github.com/on-overdrive/overdrive/blob/main/docs/conventions.md), [configuration](https://github.com/on-overdrive/overdrive/blob/main/docs/configuration.md), [plugins](https://github.com/on-overdrive/overdrive/blob/main/docs/plugins.md)
- [Wails v3](https://v3.wails.io/)

Bruno:

- [Product page](https://www.usebruno.com/), [pricing](https://www.usebruno.com/pricing), [changelog](https://www.usebruno.com/changelog), [Golden Edition announcement](https://blog.usebruno.com/bruno-update)
- [Documentation](https://docs.usebruno.com/): [OpenCollection YAML overview](https://docs.usebruno.com/opencollection-yaml/overview), [structure reference](https://docs.usebruno.com/opencollection-yaml/structure-reference), [samples](https://docs.usebruno.com/opencollection-yaml/samples), [JavaScript reference](https://docs.usebruno.com/testing/script/javascript-reference), [request settings](https://docs.usebruno.com/send-requests/REST/request-settings)
- [OpenCollection specification](https://spec.opencollection.com/)
- [Source code](https://github.com/usebruno/bruno), including the [`.bru` grammar](https://github.com/usebruno/bruno/blob/main/packages/bruno-lang/v2/src/bruToJson.js)
- Issues cited in the text: [#322](https://github.com/usebruno/bruno/issues/322), [#841](https://github.com/usebruno/bruno/issues/841), [#1529](https://github.com/usebruno/bruno/issues/1529), [#1636](https://github.com/usebruno/bruno/issues/1636), [#2416](https://github.com/usebruno/bruno/issues/2416), [#5205](https://github.com/usebruno/bruno/issues/5205), [#5801](https://github.com/usebruno/bruno/issues/5801), [#5807](https://github.com/usebruno/bruno/issues/5807), [#5887](https://github.com/usebruno/bruno/issues/5887), [#5944](https://github.com/usebruno/bruno/issues/5944), [#6511](https://github.com/usebruno/bruno/issues/6511), [#6742](https://github.com/usebruno/bruno/issues/6742), [#7222](https://github.com/usebruno/bruno/issues/7222), [#8562](https://github.com/usebruno/bruno/issues/8562), [#9943](https://github.com/usebruno/bruno/issues/9943), [#10073](https://github.com/usebruno/bruno/issues/10073)

Postman:

- [Product page](https://www.postman.com/product/), [pricing](https://www.postman.com/pricing/), [March 2026 announcement](https://blog.postman.com/new-capabilities-march-2026/)
- Documentation: [variables](https://learning.postman.com/docs/sending-requests/variables/variables/), [dynamic variables](https://learning.postman.com/docs/tests-and-scripts/write-scripts/variables-list/), [script reference](https://learning.postman.com/docs/tests-and-scripts/write-scripts/postman-sandbox-api-reference/), [request settings](https://learning.postman.com/docs/use/send-requests/create-requests/request-settings), [code snippets](https://learning.postman.com/docs/sending-requests/create-requests/generate-code-snippets/), [import](https://learning.postman.com/docs/getting-started/importing-and-exporting/importing-data/), [the lightweight client](https://learning.postman.com/docs/getting-started/basics/using-api-client/), [collection format v2.1](https://schema.postman.com/collection/json/v2.1.0/draft-07/docs/index.html)
- [The New Stack on the agent plugins](https://thenewstack.io/postman-plugin-coding-agents/)

Other clients and discussions:

- [Insomnia pricing](https://insomnia.rest/pricing), [Insomnia 8.3 notes](https://konghq.com/blog/product-releases/insomnia-8-3), [Insomnia import and export](https://developer.konghq.com/insomnia/import-export/)
- [Yaak](https://github.com/mountain-loop/yaak), [Hoppscotch](https://github.com/hoppscotch/hoppscotch), [HTTPie Desktop](https://httpie.io/desktop), [Thunder Client pricing](https://www.thunderclient.com/pricing), [Kreya pricing](https://kreya.app/pricing/), [Scalar](https://scalar.com/products/api-client), [Posting](https://github.com/darrenburns/posting), [Voiden](https://github.com/VoidenHQ/voiden)
- [RapidAPI for Mac discontinued](https://www.macg.co/logiciels/2026/09/nokia-annonce-labandon-immediat-de-rapidapi-pour-mac-ex-paw-311089)
- Hacker News: [Milkman](https://news.ycombinator.com/item?id=50362993), [Hoppscotch](https://news.ycombinator.com/item?id=42895108), [Yaak](https://news.ycombinator.com/item?id=43185836)
- Reddit r/webdev: [Postman alternatives for batch runs](https://www.reddit.com/r/webdev/comments/1rrsvkd/postman_alternative_for_batch_processing/), [an open source client launch](https://www.reddit.com/r/webdev/comments/1rtjwdj/showoff_saturday_i_built_an_open_source_api/), [the Postman free tier](https://www.reddit.com/r/webdev/comments/1qyi3wz/rip_postman_free_tier_heres_an_opensource/)
- [httpsnippet](https://github.com/Kong/httpsnippet)

Not verified, and marked so where used: the exact place of collection-level settings in `opencollection.yml`, the environment color key, Bruno's real variable precedence where its docs disagree, Bruno's default request timeout, several competitor prices and protocol lists, every Go library named in section 10.5, `goja`'s fitness for the bundled libraries, whether Bruno's converter packages run in a webview, whether Wails v3 can watch navigation in a second window or serve large files to the webview, FTS5 in the SQLite driver, and all milestone sizes.
