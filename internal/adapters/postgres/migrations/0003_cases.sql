-- What the case engine must remember between events.
ALTER TABLE cases
    ADD COLUMN flow text NOT NULL DEFAULT 'CLARIFY'
        CHECK (flow IN ('CLARIFY', 'THEFT', 'RELEASE', 'REFUSE')),
    ADD COLUMN source_refs text[] NOT NULL DEFAULT '{}',    -- the stolen payments
    ADD COLUMN duplicate_of bigint REFERENCES cases;

ALTER TABLE messages
    ADD COLUMN files jsonb NOT NULL DEFAULT '[]',           -- what its PDFs say
    ADD COLUMN in_city boolean NOT NULL DEFAULT false;      -- the city knows that it belongs to the case

-- Everything a caller told us after we asked.
CREATE TABLE caller_answers (
    run_uid     text NOT NULL REFERENCES runs,
    evidence_id text NOT NULL,
    case_id     bigint NOT NULL REFERENCES cases,
    info        text NOT NULL,
    body        text NOT NULL DEFAULT '',
    attachments jsonb NOT NULL DEFAULT '[]',
    claims      jsonb,
    files       jsonb NOT NULL DEFAULT '[]',
    city_at     timestamptz,
    PRIMARY KEY (run_uid, evidence_id)
);

-- Every account that stolen money reached, and how we judged it.
CREATE TABLE case_accounts (
    case_id         bigint NOT NULL REFERENCES cases,
    account_id      text NOT NULL,
    bank            text NOT NULL,
    depth           int NOT NULL,
    arrived         bigint NOT NULL,
    remaining       bigint NOT NULL,
    involved        boolean NOT NULL,
    certainty       text NOT NULL,
    signals_for     text[] NOT NULL DEFAULT '{}',
    signals_against text[] NOT NULL DEFAULT '{}',
    PRIMARY KEY (case_id, account_id)
);
CREATE INDEX case_accounts_by_account ON case_accounts (account_id);

ALTER TABLE freezes ADD COLUMN ends_at timestamptz;          -- city time, for temporary freezes
CREATE INDEX jobs_by_group ON jobs (group_key) WHERE status = 'pending';
