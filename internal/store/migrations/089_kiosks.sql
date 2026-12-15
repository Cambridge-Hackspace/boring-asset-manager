-- 089_kiosks.sql: the kiosk job, a paired machine that runs flows as itself
-- (#412, docs/machines.md#the-kiosk-job).
--
-- A kiosk is known to everything that asks who acted as an API token
-- holding roles: api_tokens.machine_id names the machine whose kiosk job
-- the token is. Such a token has no secret anyone holds: the machine
-- presents its own credential, and is given the token's roles. It is made
-- as the job is given, revoked as the job is taken away or the machine
-- revoked, and never listed among the tokens people make. A machine holds
-- at most one that is not revoked.
--
-- A flow's run was a person's: flow_runs.user_id, required. A run may now
-- be a kiosk's instead, by its token. Runs last 12 hours at most and hold
-- nothing a person cannot begin again, so the table is made anew, as
-- migration 050 dropped the runs under way; flow_filings, which is kept,
-- gains the token that filed.

ALTER TABLE api_tokens ADD COLUMN machine_id VARCHAR(36) NULL;
CREATE INDEX idx_api_tokens_machine ON api_tokens (machine_id);

DROP TABLE flow_runs;
CREATE TABLE flow_runs (
    id VARCHAR(36) PRIMARY KEY,
    flow_id VARCHAR(36) NOT NULL,
    user_id VARCHAR(36) NULL,
    token_id VARCHAR(36) NULL,
    state TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL,
    CONSTRAINT fk_flow_runs_flow FOREIGN KEY (flow_id) REFERENCES flows(id) ON DELETE CASCADE,
    CONSTRAINT fk_flow_runs_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_flow_runs_token FOREIGN KEY (token_id) REFERENCES api_tokens(id) ON DELETE CASCADE
);

ALTER TABLE flow_filings ADD COLUMN token_id VARCHAR(36) NULL;
