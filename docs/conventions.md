# Conventions

This document is the reference for anyone contributing to Rivet. It covers
repository layout, naming, error handling, testing and commit rules.

## Repository layout

Code is split **vertically by feature**. A feature is a self-contained slice
that owns its model, its persistence and the service exposed to the frontend.

```
main.go                 entry point
src/
  app/                  bootstrap and dependency wiring only
  domain/               pure entities shared by several features
  features/<name>/      service.go, repository.go, *_test.go, ...
  shared/<name>/        low-level helpers without business rules
frontend/src/app/
  core/                 runtime bridge, theme, shortcuts, application-wide stores
  shared/               presentational components without business state
  features/<name>/      components and the feature store (`<name>-store.ts`)
```

Forbidden:

- horizontal packages such as `models/`, `services/`, `handlers/`, `utils/`;
- a feature importing another feature;
- business logic in `src/app`, which only wires dependencies.

Allowed:

- a feature importing `src/domain` and `src/shared`;
- a feature consuming another feature through an interface it declares itself
  (ports and adapters), with the implementation wired in `src/app`;
- cross-feature notifications through `shared/eventbus`.

## Naming

Write full words. Abbreviations are banned except canonical initialisms.

Allowed initialisms: `ID`, `URL`, `HTTP`, `HTTPS`, `JSON`, `YAML`, `XML`, `CSV`, `HTML`, `SQL`,
`API`, `UUID`, `TLS`, `CA`, `PEM`, `PFX`, `JWT`, `OAuth`, `PKCE`, `AWS`, `NTLM`, `WSSE`, `SSE`,
`GraphQL`, `CSS`, `PNG`.

| Banned | Use instead |
| --- | --- |
| `cfg`, `conf` | `configuration` |
| `repo` | `repository` |
| `conn` | `connection` |
| `cmd` | `command` |
| `msg` | `message` |
| `ctx` (outside Go's `context.Context` parameters) | `operationContext` |
| `btn`, `dlg` | `button`, `dialog` |
| `i`, `j` | `index`, `position` |
| `err` in TypeScript | `error` |

Go keeps the idiomatic `ctx context.Context` and `err error` names, which the
standard library and every linter expect.

### Files and symbols

- Go files use lower snake case: `script_host.go`.
- Angular files omit the `.component` suffix: `file-row.ts`,
  `file-row.html`, `file-row.css`.
- Exported Go identifiers carry a doc comment starting with the identifier.
- TypeScript constants global to a module use `UPPER_SNAKE_CASE`.

## Small components

- A component does one thing. If a template needs a comment to separate two
  parts, split it into two components.
- Aim for at most about 150 lines of template plus TypeScript.
- Components read state from stores and emit outputs; stores call the backend.
- Presentational components in `shared/` take inputs and emit outputs only.

## Readability

No magic values in expressions. Extract named constants:

```go
const progressInterval = 100 * time.Millisecond
```

## Error handling

- Go: wrap errors with context and `%w`. Return typed failures from
  `shared/failures` when the frontend must react to a specific cause.
- Never swallow an error silently.
- TypeScript: components render a message, never a raw stack trace.

## Testing

- Tests live next to the code under test.
- Parsers and codecs (OpenCollection YAML, cURL, Postman, OpenAPI, interpolation) use
  table-driven tests, and the YAML codec is checked for byte-identical round trips.
- Sends are tested end to end against `net/http/httptest` servers on localhost; tests never
  reach the internet, the real Keychain (`secrets.NewMemoryStore()`) or the user's folders
  (`t.TempDir()`, `database.OpenInMemory()`).
- Frontend logic that has no template (URL and query rows, tree rows, formatting, code
  targets, the palette ranking) has a Vitest spec next to it.
- Every bug fix ships with a regression test.

## Commits

Conventional Commits with a feature scope: `feat(runner): stop at the first failure`.
