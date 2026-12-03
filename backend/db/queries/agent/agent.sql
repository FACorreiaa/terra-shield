-- name: AcquireConversation :one
-- Leases a live conversation that no turn holds.
UPDATE agent_conversations
SET leased_until = sqlc.arg(leased_until)
WHERE id = sqlc.arg(id)
  AND updated_at > sqlc.arg(live_after)
  AND (leased_until IS NULL OR leased_until < sqlc.arg(now))
RETURNING id, provider, model, native, summary_text, events, turns, context_tokens;

-- name: ConversationLive :one
SELECT EXISTS (
    SELECT 1 FROM agent_conversations WHERE id = sqlc.arg(id) AND updated_at > sqlc.arg(live_after)
);

-- name: ReleaseConversation :exec
UPDATE agent_conversations SET leased_until = NULL WHERE id = $1;

-- name: InsertConversation :exec
-- A conversation's first turn.
INSERT INTO agent_conversations (id, provider, model, native, summary_text, events, turns, context_tokens, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(provider), sqlc.arg(model), sqlc.arg(native), sqlc.arg(summary_text),
        sqlc.arg(events), sqlc.arg(turns), sqlc.arg(context_tokens), sqlc.arg(now), sqlc.arg(now))
ON CONFLICT (id) DO NOTHING;

-- name: ReplaceConversation :execrows
-- The first turn of one that continues another, which goes with it. No row:
-- the user cleared the old one during the turn, and the new one is not kept.
WITH old AS (
    DELETE FROM agent_conversations AS o WHERE o.id = sqlc.arg(replaces) RETURNING o.id
)
INSERT INTO agent_conversations (id, provider, model, native, summary_text, events, turns, context_tokens, created_at, updated_at)
SELECT sqlc.arg(id), sqlc.arg(provider), sqlc.arg(model), sqlc.arg(native), sqlc.arg(summary_text),
       sqlc.arg(events), sqlc.arg(turns), sqlc.arg(context_tokens), sqlc.arg(now), sqlc.arg(now)
FROM old
ON CONFLICT (id) DO NOTHING;

-- name: UpdateConversation :execrows
-- A later turn. No row: the user cleared it during the turn, and it stays
-- cleared.
UPDATE agent_conversations SET
    native = sqlc.arg(native),
    summary_text = sqlc.arg(summary_text),
    events = sqlc.arg(events),
    turns = sqlc.arg(turns),
    context_tokens = sqlc.arg(context_tokens),
    leased_until = NULL,
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: DeleteConversation :exec
DELETE FROM agent_conversations WHERE id = $1;

-- name: PurgeConversations :execrows
-- Idle past retention and not mid-turn.
DELETE FROM agent_conversations
WHERE updated_at < sqlc.arg(before)
  AND (leased_until IS NULL OR leased_until < sqlc.arg(now));

-- name: AddAgentUsage :exec
INSERT INTO agent_usage AS u (day, provider, model, attempts, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_micros)
VALUES (sqlc.arg(day), sqlc.arg(provider), sqlc.arg(model), 1, sqlc.arg(input_tokens), sqlc.arg(output_tokens),
        sqlc.arg(cache_read_tokens), sqlc.arg(cache_write_tokens), sqlc.arg(cost_micros))
ON CONFLICT (day, provider, model) DO UPDATE SET
    attempts = u.attempts + 1,
    input_tokens = u.input_tokens + EXCLUDED.input_tokens,
    output_tokens = u.output_tokens + EXCLUDED.output_tokens,
    cache_read_tokens = u.cache_read_tokens + EXCLUDED.cache_read_tokens,
    cache_write_tokens = u.cache_write_tokens + EXCLUDED.cache_write_tokens,
    cost_micros = u.cost_micros + EXCLUDED.cost_micros;

-- name: SpentMicros :one
SELECT COALESCE(sum(cost_micros), 0)::bigint FROM agent_usage WHERE day = $1;
