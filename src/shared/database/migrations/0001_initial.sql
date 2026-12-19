-- Preferences, exactly as in Overdrive: one row per setting, named
-- <feature>.<setting>.
CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- The collections the app knows about. The collection folder itself knows
-- nothing about the app.
CREATE TABLE collections (
    identifier TEXT PRIMARY KEY,
    path TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    position INTEGER NOT NULL,
    expanded INTEGER NOT NULL DEFAULT 1,
    active_environment TEXT,
    scripts_allowed INTEGER,
    history_excluded INTEGER NOT NULL DEFAULT 0,
    added_at TEXT NOT NULL,
    last_opened_at TEXT,
    closed_at TEXT
);

CREATE TABLE folder_states (
    collection_identifier TEXT NOT NULL REFERENCES collections(identifier) ON DELETE CASCADE,
    relative_path TEXT NOT NULL,
    expanded INTEGER NOT NULL,
    PRIMARY KEY (collection_identifier, relative_path)
);

-- Requests that are not in a collection.
CREATE TABLE scratch_requests (
    identifier TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

-- Open tabs and unsaved edits.
CREATE TABLE tabs (
    identifier TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    collection_identifier TEXT,
    relative_path TEXT,
    scratch_identifier TEXT,
    position INTEGER NOT NULL,
    preview INTEGER NOT NULL DEFAULT 0,
    focused INTEGER NOT NULL DEFAULT 0,
    view_state TEXT NOT NULL DEFAULT '{}',
    last_send_identifier TEXT,
    last_focused_at TEXT
);

CREATE TABLE drafts (
    tab_identifier TEXT PRIMARY KEY REFERENCES tabs(identifier) ON DELETE CASCADE,
    content TEXT NOT NULL,
    base_fingerprint TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

-- Runs of the runner.
CREATE TABLE runner_runs (
    identifier TEXT PRIMARY KEY,
    collection_identifier TEXT NOT NULL,
    collection_name TEXT NOT NULL,
    scope_path TEXT NOT NULL,
    environment_name TEXT,
    configuration TEXT NOT NULL,
    state TEXT NOT NULL,
    started_at TEXT NOT NULL,
    finished_at TEXT,
    requests_total INTEGER NOT NULL DEFAULT 0,
    requests_failed INTEGER NOT NULL DEFAULT 0,
    tests_passed INTEGER NOT NULL DEFAULT 0,
    tests_failed INTEGER NOT NULL DEFAULT 0,
    duration_milliseconds INTEGER
);

CREATE TABLE runner_results (
    run_identifier TEXT NOT NULL REFERENCES runner_runs(identifier) ON DELETE CASCADE,
    iteration INTEGER NOT NULL,
    position INTEGER NOT NULL,
    relative_path TEXT NOT NULL,
    request_name TEXT NOT NULL,
    method TEXT NOT NULL,
    outcome TEXT NOT NULL,
    skipped_reason TEXT,
    send_identifier TEXT,
    status INTEGER,
    status_text TEXT,
    duration_milliseconds INTEGER,
    tests_passed INTEGER NOT NULL DEFAULT 0,
    tests_failed INTEGER NOT NULL DEFAULT 0,
    failures TEXT NOT NULL DEFAULT '[]',
    redirected INTEGER NOT NULL DEFAULT 0,
    data_row TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (run_identifier, iteration, position)
);

CREATE TABLE runner_orders (
    collection_identifier TEXT NOT NULL,
    scope_path TEXT NOT NULL,
    items TEXT NOT NULL,
    PRIMARY KEY (collection_identifier, scope_path)
);

-- Every send.
CREATE TABLE history (
    identifier TEXT PRIMARY KEY,
    sent_at TEXT NOT NULL,
    collection_identifier TEXT,
    collection_name TEXT,
    relative_path TEXT,
    request_name TEXT,
    environment_name TEXT,
    request_type TEXT NOT NULL,
    method TEXT NOT NULL,
    url TEXT NOT NULL,
    host TEXT NOT NULL,
    status INTEGER,
    status_text TEXT,
    failure_kind TEXT,
    failure_message TEXT,
    duration_milliseconds INTEGER,
    request_size INTEGER,
    response_size INTEGER,
    request_snapshot TEXT NOT NULL,
    response_headers TEXT,
    response_meta TEXT,
    body_file TEXT,
    timeline TEXT,
    tests TEXT,
    tests_passed INTEGER NOT NULL DEFAULT 0,
    tests_failed INTEGER NOT NULL DEFAULT 0,
    run_identifier TEXT REFERENCES runner_runs(identifier) ON DELETE CASCADE
);
CREATE INDEX history_sent_at ON history (sent_at DESC);
CREATE INDEX history_request ON history (collection_identifier, relative_path, sent_at DESC);
CREATE INDEX history_run ON history (run_identifier);

-- The cookie jar.
CREATE TABLE cookies (
    domain TEXT NOT NULL,
    host_only INTEGER NOT NULL DEFAULT 0,
    path TEXT NOT NULL,
    name TEXT NOT NULL,
    value TEXT NOT NULL,
    expires_at TEXT,
    secure INTEGER NOT NULL DEFAULT 0,
    http_only INTEGER NOT NULL DEFAULT 0,
    same_site TEXT,
    created_at TEXT NOT NULL,
    last_used_at TEXT,
    PRIMARY KEY (domain, path, name)
);

-- What is known about cached OAuth 2.0 tokens. The tokens are in the
-- Keychain.
CREATE TABLE oauth_tokens (
    collection_identifier TEXT NOT NULL,
    token_identifier TEXT NOT NULL,
    token_type TEXT,
    scope TEXT,
    obtained_at TEXT NOT NULL,
    expires_at TEXT,
    has_refresh_token INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (collection_identifier, token_identifier)
);

-- TLS.
CREATE TABLE certificate_exceptions (
    host TEXT NOT NULL,
    port INTEGER NOT NULL,
    fingerprint_sha256 TEXT NOT NULL,
    subject TEXT NOT NULL,
    trusted_at TEXT NOT NULL,
    PRIMARY KEY (host, port)
);

CREATE TABLE client_certificates (
    identifier TEXT PRIMARY KEY,
    host_pattern TEXT NOT NULL,
    kind TEXT NOT NULL,
    certificate_path TEXT,
    key_path TEXT,
    pfx_path TEXT,
    enabled INTEGER NOT NULL DEFAULT 1,
    position INTEGER NOT NULL
);

-- GraphQL schemas.
CREATE TABLE graphql_schemas (
    collection_identifier TEXT NOT NULL,
    url TEXT NOT NULL,
    source TEXT NOT NULL,
    schema TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (collection_identifier, url)
);

-- Notifications, as in Overdrive.
CREATE TABLE notification_history (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    read_at TEXT NOT NULL DEFAULT ''
);
