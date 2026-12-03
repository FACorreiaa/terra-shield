-- +goose Up
-- Ask, the agent (ADR 40). Conversations are anonymous: no IP, no
-- identity, deleted 24 hours after their last turn. native is the
-- provider's own transcript, json and not jsonb so that it comes back byte
-- for byte (its prompt cache depends on it); summary_text the plain history a hand-off to
-- another provider carries. events are those its tools returned, which its
-- answers may cite. leased_until holds a conversation for the one
-- turn running on it.
CREATE TABLE agent_conversations (
    id             uuid        PRIMARY KEY,
    provider       text        NOT NULL,
    model          text        NOT NULL,
    native         json        NOT NULL,
    summary_text   text        NOT NULL DEFAULT '',
    events         jsonb       NOT NULL DEFAULT '[]',
    turns          integer     NOT NULL DEFAULT 0,
    context_tokens bigint      NOT NULL DEFAULT 0,
    leased_until   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_conversations_updated_idx ON agent_conversations (updated_at);

-- Spend per UTC day, provider and model, for the daily budget.
CREATE TABLE agent_usage (
    day                date    NOT NULL,
    provider           text    NOT NULL,
    model              text    NOT NULL,
    attempts           integer NOT NULL DEFAULT 0,
    input_tokens       bigint  NOT NULL DEFAULT 0,
    output_tokens      bigint  NOT NULL DEFAULT 0,
    cache_read_tokens  bigint  NOT NULL DEFAULT 0,
    cache_write_tokens bigint  NOT NULL DEFAULT 0,
    cost_micros        bigint  NOT NULL DEFAULT 0,
    PRIMARY KEY (day, provider, model)
);

-- +goose Down
DROP TABLE agent_usage;
DROP TABLE agent_conversations;
