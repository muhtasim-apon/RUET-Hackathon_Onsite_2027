-- Proof database: a small world the city has never seen.
-- Six invented banks, invented people, and an answer key kept apart from the facts.
-- Facts a system may read: scenario, account, transfer, claim.
-- Answer key it must never read: expected.
CREATE SCHEMA proof;

CREATE TABLE proof.scenario (
  id         text PRIMARY KEY,
  title      text NOT NULL,
  shows      text NOT NULL,          -- what this scenario proves
  decide_at  timestamptz NOT NULL    -- balances are judged at this moment
);

CREATE TABLE proof.account (
  id               text PRIMARY KEY,
  scenario_id      text NOT NULL REFERENCES proof.scenario,
  bank             text NOT NULL,
  kind             text NOT NULL,
  opened           date NOT NULL,
  connected        boolean NOT NULL DEFAULT true,
  opening_balance  bigint NOT NULL CHECK (opening_balance >= 0),
  already_frozen   bigint NOT NULL DEFAULT 0
);

CREATE TABLE proof.transfer (
  seq           bigint GENERATED ALWAYS AS IDENTITY,  -- order within one minute
  ref           text PRIMARY KEY,
  scenario_id   text NOT NULL REFERENCES proof.scenario,
  at            timestamptz NOT NULL,
  from_account  text NOT NULL,       -- an account id, or CASH
  to_account    text NOT NULL,
  amount        bigint NOT NULL CHECK (amount > 0),
  memo          text NOT NULL DEFAULT '',
  CHECK (from_account <> to_account)
);

CREATE TABLE proof.claim (
  id                text PRIMARY KEY,
  scenario_id       text NOT NULL REFERENCES proof.scenario,
  transfer_ref      text NOT NULL REFERENCES proof.transfer,
  customer_account  text NOT NULL REFERENCES proof.account,
  language          text NOT NULL,
  message           text NOT NULL
);

CREATE TABLE proof.expected (
  claim_id    text NOT NULL REFERENCES proof.claim,
  account_id  text NOT NULL REFERENCES proof.account,
  role        text NOT NULL CHECK (role IN ('holder', 'passed_on', 'innocent', 'unclear')),
  min_freeze  bigint NOT NULL,
  max_freeze  bigint NOT NULL,
  why         text NOT NULL,
  PRIMARY KEY (claim_id, account_id),
  CHECK (min_freeze <= max_freeze),
  CHECK (role <> 'innocent' OR max_freeze = 0)
);

CREATE TABLE proof.expected_outcome (
  claim_id  text PRIMARY KEY REFERENCES proof.claim,
  is_theft  boolean NOT NULL,
  outcomes  text[] NOT NULL          -- more than one where good systems may differ
);

-- What a system under test really did. One label per attempt, such as a commit.
CREATE TABLE proof.actual (
  label       text NOT NULL,
  claim_id    text NOT NULL REFERENCES proof.claim,
  account_id  text NOT NULL REFERENCES proof.account,
  frozen      bigint NOT NULL CHECK (frozen >= 0),
  PRIMARY KEY (label, claim_id, account_id)
);

CREATE TABLE proof.actual_outcome (
  label     text NOT NULL,
  claim_id  text NOT NULL REFERENCES proof.claim,
  outcome   text NOT NULL,
  PRIMARY KEY (label, claim_id)
);
