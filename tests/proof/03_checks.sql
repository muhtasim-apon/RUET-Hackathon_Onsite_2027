-- Independent reference for the money trace, and the checks that use it.

-- For each account: the least and the most of this claim's stolen money that can be there.
-- Any fair way to split mixed money (oldest first, newest first, in proportion) falls
-- between the two, so the check does not force one method on the system under test.
CREATE FUNCTION proof.trace(p_claim text)
RETURNS TABLE (account_id text, balance bigint, at_least bigint, at_most bigint)
LANGUAGE plpgsql AS $$
DECLARE
  c proof.claim; s proof.scenario; t proof.transfer;
  bal jsonb := '{}'; lo jsonb := '{}'; hi jsonb := '{}';
  b bigint; l bigint; h bigint; move_lo bigint; move_hi bigint; started boolean := false;
BEGIN
  SELECT * INTO STRICT c FROM proof.claim WHERE id = p_claim;
  SELECT * INTO STRICT s FROM proof.scenario WHERE id = c.scenario_id;
  SELECT coalesce(jsonb_object_agg(a.id, a.opening_balance), '{}') INTO bal
    FROM proof.account a WHERE a.scenario_id = s.id;

  FOR t IN SELECT * FROM proof.transfer x
           WHERE x.scenario_id = s.id AND x.at <= s.decide_at ORDER BY x.at, x.seq LOOP
    move_lo := 0; move_hi := 0;
    IF t.from_account <> 'CASH' THEN
      b := (bal->>t.from_account)::bigint;
      l := coalesce((lo->>t.from_account)::bigint, 0);
      h := coalesce((hi->>t.from_account)::bigint, 0);
      IF b < t.amount THEN RAISE EXCEPTION 'transfer % overdraws %', t.ref, t.from_account; END IF;
      move_lo := greatest(0, t.amount - (b - l));   -- clean money leaves first
      move_hi := least(t.amount, h);                -- stolen money leaves first
      bal := bal || jsonb_build_object(t.from_account, b - t.amount);
      lo  := lo  || jsonb_build_object(t.from_account, greatest(0, l - t.amount));
      hi  := hi  || jsonb_build_object(t.from_account, least(h, b - t.amount));
    END IF;
    IF t.ref = c.transfer_ref THEN
      started := true; move_lo := t.amount; move_hi := t.amount;
    END IF;
    bal := bal || jsonb_build_object(t.to_account, coalesce((bal->>t.to_account)::bigint, 0) + t.amount);
    IF started THEN
      lo := lo || jsonb_build_object(t.to_account, coalesce((lo->>t.to_account)::bigint, 0) + move_lo);
      hi := hi || jsonb_build_object(t.to_account, coalesce((hi->>t.to_account)::bigint, 0) + move_hi);
    END IF;
  END LOOP;

  RETURN QUERY SELECT k.key, (bal->>k.key)::bigint, (lo->>k.key)::bigint,
      least((hi->>k.key)::bigint, (bal->>k.key)::bigint)
    FROM jsonb_each(hi) k ORDER BY k.key;
END $$;

-- Is the answer key itself right? Must return no rows.
CREATE VIEW proof.key_problem AS
  SELECT e.claim_id, e.account_id, 'maximum is above what the trace allows' AS problem
    FROM proof.expected e LEFT JOIN LATERAL proof.trace(e.claim_id) t ON t.account_id = e.account_id
   WHERE e.max_freeze > coalesce(t.at_most, 0)
  UNION ALL
  SELECT e.claim_id, e.account_id, 'minimum is above what is certain'
    FROM proof.expected e LEFT JOIN LATERAL proof.trace(e.claim_id) t ON t.account_id = e.account_id
   WHERE e.min_freeze > coalesce(t.at_least, 0)
  UNION ALL
  SELECT c.id, t.account_id, 'traced account has no expected row'
    FROM proof.claim c CROSS JOIN LATERAL proof.trace(c.id) t
   WHERE t.account_id NOT IN ('CASH', c.customer_account) AND t.at_most > 0
     AND NOT EXISTS (SELECT 1 FROM proof.expected e WHERE e.claim_id = c.id AND e.account_id = t.account_id);

-- Every fault in one attempt. No rows means that it passed.
CREATE FUNCTION proof.faults(p_label text)
RETURNS TABLE (claim_id text, account_id text, fault text, taka bigint)
LANGUAGE sql AS $$
  WITH a AS (SELECT * FROM proof.actual WHERE label = p_label)
  SELECT a.claim_id, a.account_id, 'froze an innocent person', a.frozen
    FROM a JOIN proof.expected e USING (claim_id, account_id) WHERE e.role = 'innocent' AND a.frozen > 0
  UNION ALL
  SELECT a.claim_id, a.account_id, 'froze more than the traced money', a.frozen - e.max_freeze
    FROM a JOIN proof.expected e USING (claim_id, account_id) WHERE e.role <> 'innocent' AND a.frozen > e.max_freeze
  UNION ALL
  SELECT a.claim_id, a.account_id, 'froze an account that is not on the route', a.frozen
    FROM a LEFT JOIN proof.expected e USING (claim_id, account_id) WHERE e.claim_id IS NULL AND a.frozen > 0
  UNION ALL
  SELECT e.claim_id, e.account_id, 'left stolen money free', e.min_freeze - coalesce(a.frozen, 0)
    FROM proof.expected e LEFT JOIN a USING (claim_id, account_id) WHERE coalesce(a.frozen, 0) < e.min_freeze
  UNION ALL  -- all cases together cannot hold more than the account has
  SELECT string_agg(a.claim_id, '+' ORDER BY a.claim_id), a.account_id, 'promised the same money twice',
         (sum(a.frozen) - max(t.balance))::bigint
    FROM a JOIN LATERAL proof.trace(a.claim_id) t ON t.account_id = a.account_id
   GROUP BY a.account_id HAVING sum(a.frozen) > max(t.balance)
  UNION ALL  -- one case cannot save more than was lost and is not already cash or given back
  SELECT a.claim_id, NULL, 'froze more than the loss', (sum(a.frozen) - max(l.open_loss))::bigint
    FROM a JOIN LATERAL (
      SELECT x.amount - coalesce((SELECT sum(t.at_least) FROM proof.trace(c.id) t
                                   WHERE t.account_id IN ('CASH', c.customer_account)), 0) AS open_loss
        FROM proof.claim c JOIN proof.transfer x ON x.ref = c.transfer_ref WHERE c.id = a.claim_id) l ON true
   GROUP BY a.claim_id HAVING sum(a.frozen) > max(l.open_loss)
  UNION ALL
  SELECT e.claim_id, NULL, 'closed as ' || coalesce(o.outcome, 'nothing') || ', expected '
         || array_to_string(e.outcomes, ' or '), NULL
    FROM proof.expected_outcome e
    LEFT JOIN proof.actual_outcome o ON o.claim_id = e.claim_id AND o.label = p_label
   WHERE o.outcome IS NULL OR o.outcome <> ALL (e.outcomes)
$$;

-- Simple strategies (the third, freezing nothing, needs no rows). Each must fail, or the scenarios prove nothing.
INSERT INTO proof.actual
  SELECT 'naive: freeze every traced Taka', c.id, t.account_id, t.at_most
    FROM proof.claim c CROSS JOIN LATERAL proof.trace(c.id) t
   WHERE t.account_id NOT IN ('CASH', c.customer_account) AND t.at_most > 0
  UNION ALL
  SELECT 'naive: lock the whole first account', c.id, x.to_account, t.balance
    FROM proof.claim c JOIN proof.transfer x ON x.ref = c.transfer_ref
    JOIN LATERAL proof.trace(c.id) t ON t.account_id = x.to_account
   WHERE t.balance > 0 AND x.to_account <> c.customer_account;

-- One careful attempt that must pass, so we know the checks are not impossible.
INSERT INTO proof.actual
  SELECT 'control: careful minimum', claim_id, account_id, min_freeze FROM proof.expected;
INSERT INTO proof.actual_outcome
  SELECT 'control: careful minimum', claim_id, outcomes[1] FROM proof.expected_outcome;

CREATE VIEW proof.scoreboard AS
  WITH labels AS (SELECT label FROM proof.actual UNION SELECT label FROM proof.actual_outcome
                  UNION SELECT 'naive: freeze nothing')
  SELECT l.label,
         count(f.*) FILTER (WHERE f.taka IS NOT NULL) AS money_faults,
         coalesce(sum(f.taka) FILTER (WHERE f.fault = 'froze an innocent person'), 0) AS innocent_taka_frozen,
         coalesce(sum(f.taka) FILTER (WHERE f.fault = 'left stolen money free'), 0) AS stolen_taka_missed,
         CASE WHEN EXISTS (SELECT 1 FROM proof.actual_outcome o WHERE o.label = l.label)
              THEN count(f.*) FILTER (WHERE f.taka IS NULL) END AS outcome_faults  -- empty: none recorded
    FROM labels l LEFT JOIN LATERAL proof.faults(l.label) f ON true
   GROUP BY l.label ORDER BY l.label;
