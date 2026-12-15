-- 088_machines.sql: a machine pairs once, and is then given jobs (#411,
-- docs/machines.md).
--
-- Pairing was a relay's alone: relays held both that a machine was paired
-- (its one-time code, identity key, credential, when it paired and was
-- revoked) and how it was as a relay (its certificate's end, allowlist and
-- health). The table becomes machines, which is what its rows are, and
-- relaying becomes a job a machine holds: relay_job. Every row there was is
-- a relay, and keeps what it holds, so a relay paired before this links as
-- it did.
--
-- cert_expires_at, online, status_at and allowlist stay where they were,
-- for the relay job, and are empty for a machine without it. A machine with
-- no job is paired and can do nothing.
--
-- seen_at is when a machine last presented its credential, to pair, renew
-- or act: what Admin › Machines shows as last heard from.

ALTER TABLE relays RENAME TO machines;
ALTER TABLE machines ADD COLUMN relay_job BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE machines ADD COLUMN seen_at TIMESTAMP NULL;
UPDATE machines SET relay_job = TRUE;
