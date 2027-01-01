-- Everything that belongs to one play of a problem carries run_uid.

CREATE TABLE runs (
    run_uid            text PRIMARY KEY,
    env                text NOT NULL,
    key_fingerprint    text NOT NULL,
    city_run_id        text NOT NULL,
    generation         int  NOT NULL,           -- a new Test Runner container starts again at R-1
    status             text NOT NULL DEFAULT 'JOINING'
                       CHECK (status IN ('JOINING', 'RUNNING', 'ENDED', 'ABANDONED')),
    starts_at          timestamptz,             -- city time
    ends_at            timestamptz,             -- city time
    seconds_per_minute int,
    clock_started_at   timestamptz,             -- real time when the city clock started
    created_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (env, key_fingerprint, city_run_id, generation)
);

CREATE TABLE events (
    run_uid     text NOT NULL REFERENCES runs,
    n           int  NOT NULL,
    kind        text NOT NULL,
    city_at     timestamptz,
    payload     jsonb NOT NULL,                 -- holds bank tokens: never show it in the portal
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_uid, n)
);

CREATE TABLE jobs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_uid     text REFERENCES runs,
    kind        text NOT NULL,
    group_key   text NOT NULL,                  -- jobs in one group never run at the same time
    dedupe_key  text UNIQUE,
    payload     jsonb NOT NULL DEFAULT '{}',
    priority    int  NOT NULL DEFAULT 100,      -- lower runs first
    due_at      timestamptz NOT NULL DEFAULT now(),
    status      text NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'running', 'done', 'parked')),
    lease_until timestamptz,
    attempts    int  NOT NULL DEFAULT 0,
    last_error  text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX jobs_ready ON jobs (priority, due_at, id) WHERE status IN ('pending', 'running');
CREATE INDEX jobs_running_group ON jobs (group_key) WHERE status = 'running';

CREATE TABLE run_banks (
    run_uid      text NOT NULL REFERENCES runs,
    bank         text NOT NULL,
    name         text NOT NULL,
    connected_at timestamptz,
    PRIMARY KEY (run_uid, bank)
);

CREATE TABLE cases (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_uid            text NOT NULL REFERENCES runs,
    city_case_id       text,
    state              text NOT NULL DEFAULT 'INVESTIGATING'
                       CHECK (state IN ('INVESTIGATING', 'WAITING', 'ACTING', 'CLOSING', 'CLOSED')),
    matter             text NOT NULL DEFAULT '',
    certainty          text NOT NULL DEFAULT 'UNSUPPORTED'
                       CHECK (certainty IN ('UNSUPPORTED', 'SUSPECTED', 'SUPPORTED')),
    urgent             boolean NOT NULL DEFAULT false,
    unsure             boolean NOT NULL DEFAULT false,
    summary            text NOT NULL DEFAULT '',
    victim_customer_id text,
    source_transfer    text,
    loss_amount        bigint NOT NULL DEFAULT 0,
    frozen_amount      bigint NOT NULL DEFAULT 0,
    cashed_out_amount  bigint NOT NULL DEFAULT 0,
    outcome            text,
    message_to_caller  text,
    report_to_bank     text,
    opened_at          timestamptz,             -- city time
    closed_at          timestamptz,             -- city time
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_uid, city_case_id)
);

-- Which banks a case concerns. Every portal query goes through this table.
CREATE TABLE case_banks (
    case_id bigint NOT NULL REFERENCES cases,
    bank    text NOT NULL,
    reason  text NOT NULL,
    PRIMARY KEY (case_id, bank)
);
CREATE INDEX case_banks_by_bank ON case_banks (bank, case_id);

CREATE TABLE messages (
    run_uid       text NOT NULL REFERENCES runs,
    message_id    text NOT NULL,
    bank          text NOT NULL,
    customer_id   text NOT NULL,
    customer_name text NOT NULL,
    accounts      text[] NOT NULL DEFAULT '{}',
    body          text NOT NULL,
    transfer_ref  text,
    attachments   jsonb NOT NULL DEFAULT '[]',
    city_at       timestamptz,
    claims        jsonb,
    route         text NOT NULL DEFAULT 'PENDING'
                  CHECK (route IN ('PENDING', 'REPLIED', 'CASE', 'IGNORED')),
    route_reason  text,
    reply         text,
    case_id       bigint REFERENCES cases,
    PRIMARY KEY (run_uid, message_id)
);

CREATE TABLE actions (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_uid         text NOT NULL REFERENCES runs,
    case_id         bigint NOT NULL REFERENCES cases,
    type            text NOT NULL,
    idempotency_key uuid NOT NULL UNIQUE,
    request         jsonb NOT NULL,
    status          text NOT NULL DEFAULT 'INTENDED'
                    CHECK (status IN ('INTENDED', 'SENT', 'DONE', 'REJECTED', 'UNKNOWN', 'FAILED')),
    city_action_id  text,
    ready_at        timestamptz,                -- city time
    result          jsonb,
    error_code      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_uid, city_action_id)
);
CREATE INDEX actions_by_case ON actions (case_id);

CREATE TABLE freezes (
    run_uid    text NOT NULL REFERENCES runs,
    freeze_id  text NOT NULL,
    case_id    bigint REFERENCES cases,
    account_id text NOT NULL,
    bank       text NOT NULL,
    amount     bigint NOT NULL CHECK (amount > 0),
    kind       text NOT NULL CHECK (kind IN ('TEMPORARY', 'PERMANENT')),
    status     text NOT NULL,
    basis      text,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_uid, freeze_id)
);

CREATE TABLE accounts (
    run_uid    text NOT NULL REFERENCES runs,
    account_id text NOT NULL,
    bank       text NOT NULL,
    view       text NOT NULL,
    data       jsonb NOT NULL,
    seen_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_uid, account_id)
);

CREATE TABLE transfers (
    run_uid      text NOT NULL REFERENCES runs,
    ref          text NOT NULL,
    city_at      timestamptz NOT NULL,
    amount       bigint NOT NULL,
    memo         text NOT NULL DEFAULT '',
    from_account text,                          -- NULL when an unconnected bank hides it
    from_bank    text NOT NULL,
    to_account   text,
    to_bank      text NOT NULL,
    PRIMARY KEY (run_uid, ref)
);

CREATE TABLE trace_edges (
    case_id       bigint NOT NULL REFERENCES cases,
    transfer_ref  text NOT NULL,
    stolen_amount bigint NOT NULL CHECK (stolen_amount > 0),
    depth         int NOT NULL,
    PRIMARY KEY (case_id, transfer_ref)
);

-- The timeline. Rows are only added, never changed.
CREATE TABLE case_steps (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_uid    text NOT NULL REFERENCES runs,
    case_id    bigint REFERENCES cases,
    message_id text,
    kind       text NOT NULL,
    summary    text NOT NULL,
    result     text NOT NULL DEFAULT '',
    refs       jsonb NOT NULL DEFAULT '{}',
    city_at    timestamptz,
    real_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX case_steps_by_case ON case_steps (case_id, id);

CREATE TABLE decisions (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_uid              text NOT NULL REFERENCES runs,
    case_id              bigint REFERENCES cases,
    message_id           text,
    choice               text NOT NULL,
    certainty            text NOT NULL,
    reason               text NOT NULL,
    signals_for          text[] NOT NULL DEFAULT '{}',
    signals_against      text[] NOT NULL DEFAULT '{}',
    evidence             text[] NOT NULL DEFAULT '{}',
    documents            text[] NOT NULL DEFAULT '{}',
    doubts               text[] NOT NULL DEFAULT '{}',
    rejected_alternative text NOT NULL DEFAULT '',
    city_at              timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX decisions_by_case ON decisions (case_id, id);

CREATE TABLE llm_calls (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_uid       text REFERENCES runs,
    case_id       bigint REFERENCES cases,
    message_id    text,
    purpose       text NOT NULL,
    model         text NOT NULL,
    status        text NOT NULL,
    input_tokens  int NOT NULL DEFAULT 0,
    cached_tokens int NOT NULL DEFAULT 0,
    output_tokens int NOT NULL DEFAULT 0,
    cost_usd      numeric(14, 8) NOT NULL DEFAULT 0,
    duration_ms   int NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX llm_calls_by_case ON llm_calls (case_id);

CREATE TABLE llm_cache (
    input_hash text PRIMARY KEY,
    response   jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE policy_docs (
    doc_id       text PRIMARY KEY,
    issuer       text NOT NULL,
    title        text NOT NULL,
    issued       date,
    effective    date,
    replaces     text,
    body         text NOT NULL DEFAULT '',
    content_hash text NOT NULL
);

CREATE TABLE policy_rules (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    doc_id text NOT NULL REFERENCES policy_docs ON DELETE CASCADE,
    rule   jsonb NOT NULL
);

CREATE TABLE run_policy_changes (
    run_uid      text NOT NULL REFERENCES runs,
    event_n      int  NOT NULL,
    bank         text NOT NULL,
    withdrawn_id text NOT NULL,
    document     jsonb NOT NULL,
    rules        jsonb,
    PRIMARY KEY (run_uid, event_n)
);

-- Portal
CREATE TABLE banks (
    bank   text PRIMARY KEY,
    name   text NOT NULL,
    status text NOT NULL DEFAULT 'NONE' CHECK (status IN ('NONE', 'PENDING', 'APPROVED', 'SUSPENDED'))
);
INSERT INTO banks (bank, name) VALUES
    ('BCB', 'Byte City Bank'), ('DOEL', 'Doel Wallet'), ('NEON', 'Neon Bank'),
    ('OHB', 'Old Harbour Bank'), ('SKY', 'Skyline Bank');

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    role          text NOT NULL CHECK (role IN ('ADMIN', 'OFFICER')),
    bank          text REFERENCES banks,
    status        text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'SUSPENDED')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CHECK ((role = 'ADMIN') = (bank IS NULL))
);

CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE TABLE notices (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    bank       text NOT NULL REFERENCES banks,
    title      text NOT NULL,
    body       text NOT NULL,
    created_by bigint REFERENCES users,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz
);
CREATE INDEX notices_active ON notices (bank) WHERE removed_at IS NULL;

-- Optional tasks
CREATE TABLE case_links (
    case_a     bigint NOT NULL REFERENCES cases,
    case_b     bigint NOT NULL REFERENCES cases,
    account_id text NOT NULL,
    reason     text NOT NULL,
    PRIMARY KEY (case_a, case_b, account_id),
    CHECK (case_a < case_b)
);

CREATE TABLE corrections (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    decision_id bigint NOT NULL REFERENCES decisions,
    bank        text NOT NULL REFERENCES banks,
    user_id     bigint NOT NULL REFERENCES users,
    reason      text NOT NULL,
    pattern     jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);
