-- 090_default_role_scopes.sql: a provider's default roles may each be
-- narrowed to scopes, as every other assignment may (#440,
-- docs/access.md#signing-in-with-an-identity-provider).
--
-- default_role_scopes maps a role in default_role_ids to the IDs of the
-- scopes it is narrowed to, as JSON: {"<role id>": ["<scope id>", ...]}. A
-- role it does not name is given in every scope, as before. NULL is none.

ALTER TABLE auth_providers ADD COLUMN default_role_scopes TEXT NULL;
