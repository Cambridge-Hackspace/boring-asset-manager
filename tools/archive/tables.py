"""Writes internal/archive/tables.go, the tables an archive holds
(docs/backups.md), from a migrated SQLite database: each archived table, in the order a
restore writes them, with its kind of information, columns, types and key.

What is decided by hand is here: ORDER (every archived table, its kind, and
the order), JSON (text columns holding JSON), SECRET (columns kept in auth/),
BY_KEY and COMMENT. A table a migration adds must be put in ORDER, or in the
archive's Excluded list with why; TestTheRegistryMatchesTheSchema fails until
it is, and until this has been run again.

Each table's Since, the migration from which every schema has had it, is
found by running the migrations' SQL into an empty SQLite database one at a
time: an archive written before it may lack the table.
TestEveryTableSaysSince checks it against the migrations as bam runs them.

    go run ./cmd/bam migrate --config <a config whose database is x.db>
    python3 tools/archive/tables.py x.db internal/archive/tables.go
"""
import os
import re
import sqlite3
import sys

db = sys.argv[1]
out = sys.argv[2]
c = sqlite3.connect(db)


def since():
    """Each table's Since: the first migration after which it is in the
    schema, and stays in it through the last. A table dropped and made
    again within one migration keeps its first; one gone for a while counts
    from its return. Migrations written in Go make no tables."""
    folder = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'internal', 'store', 'migrations')
    files = sorted((int(m.group(1)), f) for f in os.listdir(folder) if (m := re.match(r'(\d+)_.*\.sql$', f)))
    mem = sqlite3.connect(':memory:')
    found = {}
    for version, f in files:
        with open(os.path.join(folder, f), encoding='utf-8') as sql:
            mem.executescript(sql.read())
        now = {r[0] for r in mem.execute("select name from sqlite_master where type='table' and name not like 'sqlite_%'")}
        found = {t: found.get(t, version) for t in now}
    return found


SINCE = since()

ORDER = [
    ('reports', 'KindReports'),
    ('scopes', 'KindCatalog'), ('relation_types', 'KindCatalog'), ('fields', 'KindCatalog'), ('asset_actions', 'KindCatalog'),
    ('categories', 'KindCatalog'), ('category_fields', 'KindCatalog'), ('category_actions', 'KindCatalog'),
    ('category_relation_types', 'KindCatalog'), ('category_scopes', 'KindCatalog'), ('category_attachments', 'KindCatalog'),
    ('vendors', 'KindCatalog'), ('vendor_contacts', 'KindCatalog'), ('vendor_scopes', 'KindCatalog'), ('vendor_attachments', 'KindCatalog'),
    ('category_vendors', 'KindCatalog'), ('category_catalog_entries', 'KindCatalog'), ('category_comments', 'KindCatalog'), ('category_implies', 'KindCatalog'),
    ('contracts', 'KindCatalog'), ('contract_categories', 'KindCatalog'), ('contract_attachments', 'KindCatalog'),
    ('term_imports', 'KindCatalog'), ('terms', 'KindCatalog'), ('term_links', 'KindCatalog'), ('contract_notices', 'KindCatalog'),
    ('templates', 'KindLabels'), ('images', 'KindLabels'), ('category_label_templates', 'KindLabels'),
    ('icon_palette', 'KindIcons'), ('icon_settings', 'KindIcons'), ('icon_library', 'KindIcons'), ('category_icons', 'KindIcons'),
    ('icon_revisions', 'KindIcons'), ('icon_param_bindings', 'KindIcons'), ('icon_text_bindings', 'KindIcons'),
    ('roles', 'KindPeople'), ('role_permissions', 'KindPeople'), ('role_permission_scopes', 'KindPeople'), ('users', 'KindPeople'),
    ('user_roles', 'KindPeople'), ('user_role_scopes', 'KindPeople'), ('user_favorites', 'KindPeople'), ('saved_searches', 'KindPeople'),
    ('comment_mentions', 'KindPeople'),
    ('assets', 'KindAssets'), ('asset_categories', 'KindAssets'), ('asset_field_values', 'KindAssets'), ('asset_field_people', 'KindAssets'), ('asset_generator_keys', 'KindAssets'),
    ('asset_links', 'KindAssets'), ('asset_placements', 'KindAssets'), ('asset_loans', 'KindAssets'), ('loan_reminders', 'KindAssets'), ('loan_comments', 'KindAssets'), ('asset_attachments', 'KindAssets'),
    ('asset_comments', 'KindAssets'),
    ('asset_purchases', 'KindAssets'), ('warranty_notices', 'KindAssets'), ('asset_proposals', 'KindAssets'), ('contract_assets', 'KindAssets'), ('asset_catalog_entries', 'KindAssets'),
    ('purchase_orders', 'KindAssets'), ('purchase_order_lines', 'KindAssets'), ('purchase_order_attachments', 'KindAssets'),
    ('events', 'KindAssets'),
    ('flows', 'KindFlows'), ('flow_filings', 'KindFlows'), ('flow_filing_comments', 'KindFlows'), ('assistant_guides', 'KindFlows'),
    ('settings', 'KindSettings'), ('label_stock', 'KindSettings'), ('printers', 'KindSettings'), ('displays', 'KindSettings'), ('laser_materials', 'KindSettings'), ('laser_jobs', 'KindSettings'), ('laser_calibrations', 'KindSettings'), ('printer_pools', 'KindSettings'),
    ('printer_pool_members', 'KindSettings'), ('notification_channels', 'KindSettings'), ('spool_jobs', 'KindSettings'),
    ('spool_batches', 'KindSettings'), ('spool_job_members', 'KindSettings'), ('spool_entries', 'KindSettings'),
    ('auth_providers', 'KindSettings'), ('auth_provider_rules', 'KindSettings'), ('machines', 'KindSettings'),
    ('incoming_hooks', 'KindSettings'), ('incoming_hook_roles', 'KindSettings'), ('incoming_hook_role_scopes', 'KindSettings'),
    ('assistant_settings', 'KindSettings'),
    ('sessions', 'KindAuth'), ('user_factors', 'KindAuth'), ('user_identities', 'KindAuth'), ('oauth_clients', 'KindAuth'), ('oauth_codes', 'KindAuth'), ('api_tokens', 'KindAuth'),
    ('api_token_roles', 'KindAuth'), ('api_token_role_scopes', 'KindAuth'), ('relay_mesh', 'KindAuth'), ('display_tokens', 'KindAuth'),
    ('assistant_conversations', 'KindConversations'), ('assistant_messages', 'KindConversations'),
]
JSON = {
    'fields': {'options'}, 'events': {'payload'}, 'reports': {'spec'}, 'templates': {'layout_json'},
    'printers': {'options'}, 'laser_jobs': {'material', 'placement'}, 'laser_calibrations': {'homography'}, 'notification_channels': {'options', 'events'}, 'oauth_clients': {'redirect_uris'},
    'flows': {'definition'}, 'icon_settings': {'stroke_widths', 'reserved', 'limits', 'states'},
    'category_icons': {'draft_errors'}, 'icon_library': {'draft_errors'}, 'asset_actions': {'triggers', 'actions'},
    'auth_providers': {'settings', 'default_role_ids', 'allowed_domains', 'allowed_groups', 'mfa_amr', 'mfa_acr'}, 'auth_provider_rules': {'scope_ids'},
    'machines': {'allowlist'},
    'terms': {'alt_labels'},
    'incoming_hooks': {'settings'},
    'assistant_guides': {'category_ids', 'link_type_ids', 'questions'}, 'assistant_conversations': {'progress'},
    'assistant_messages': {'content', 'context', 'raw'},
}
SECRET = {'users': ['password_hash', 'totp_secret'], 'notification_channels': ['options'], 'auth_providers': ['secrets'],
          'machines': ['code_hash', 'credential_hash'],
          'incoming_hooks': ['secret_hash', 'sealed_secret'], 'display_tokens': ['token_hash'],
          'assistant_settings': ['api_key']}
# Grants are written by permission key, which is the same on every
# instance; permission IDs are not.
BY_KEY = {'role_permissions', 'role_permission_scopes'}
# Comments written above a table's entry.
COMMENT = {
    'term_imports': ['Related terms, which search expands through (docs/data-model.md#related-terms).'],
    'saved_searches': ["Saved searches (docs/data-model.md#saved-searches), each its person's own."],
    'user_factors': ["Second factors' secrets are sealed with the configuration's key: an",
                     'instance with another key keeps them, but cannot use them.'],
    'auth_providers': ["Identity providers' secrets are sealed with the configuration's key,",
                       'as second factors are; those set in the configuration file have none.'],
    'machines': ["Machines' codes and credentials are kept as hashes, in auth/: without them a",
                 'restored machine pairs again with a new code. They were relays until',
                 'migration 088 (RetiredTables).'],
    'relay_mesh': ["The mesh root's and the main node's private keys are sealed with the",
                   "configuration's key, as second factors' secrets are."],
    'display_tokens': ["Display tokens are kept as hashes, in auth/: a display restored without",
                       'them fetches nothing until it is given a new one.'],
    'assistant_settings': ["The provider's key is kept in auth/, as notification channels' secrets are."],
    'assistant_conversations': ["Each person's own: written only when asked for (docs/backups.md)."],
    'incoming_hooks': ["Incoming hooks' secrets: a bearer secret's hash, or a signing secret sealed",
                       "with the configuration's key. Restored without them, a hook refuses until given a new one."],
}


def coltype(t, table, name):
    if name in JSON.get(table, ()):
        return 'JSON'
    t = t.upper()
    if t.startswith('VARCHAR') or t == 'TEXT':
        return 'Text'
    if t in ('INTEGER', 'BIGINT'):
        return 'Int'
    if t in ('DOUBLE PRECISION', 'REAL'):
        return 'Float'
    if t == 'BOOLEAN':
        return 'Bool'
    if t == 'TIMESTAMP':
        return 'Time'
    sys.exit(f'{table}.{name}: no type for {t}')


lines = ['// Code generated by tools/archive/tables.py; DO NOT EDIT.', '// TestTheRegistryMatchesTheSchema checks it against the migrations.', '',
         'package archive', '', '// Tables are the tables an archive holds, in the order a restore writes', '// them: each after those its rows name.',
         'var Tables = []Table{']
for name, kind in ORDER:
    lines += ['\t// ' + line for line in COMMENT.get(name, [])]
    cols = c.execute(f'pragma table_info({name})').fetchall()
    key = [x[1] for x in sorted((x for x in cols if x[5]), key=lambda x: x[5])]
    parts = []
    for x in cols:
        cname, ctype = x[1], coltype(x[2], name, x[1])
        if name in BY_KEY and cname == 'permission_id':
            cname = 'permission_key'
            key = ['permission_key' if k == 'permission_id' else k for k in key]
        parts.append(f'{{"{cname}", {ctype}}}')
    lines.append(f'\t{{Name: "{name}", Kind: {kind}, Since: {SINCE[name]}, Key: []string{{{", ".join(chr(34)+k+chr(34) for k in key)}}},')
    fields = [('Columns', f'[]Column{{{", ".join(parts)}}}')]
    if name in SECRET:
        fields.append(('Secret', f'[]string{{{", ".join(chr(34)+k+chr(34) for k in SECRET[name])}}}'))
    if name in BY_KEY:
        fields.append(('ByPermissionKey', 'true'))
    # Aligned as gofmt aligns them.
    width = max(len(f) for f, _ in fields) + 1
    for f, v in fields:
        lines.append(f'\t\t{(f + ":").ljust(width)} {v},')
    lines.append('\t},')
lines.append('}')
missing = {r[0] for r in c.execute("select name from sqlite_master where type='table' and name not like 'sqlite_%'")} - {n for n, _ in ORDER}
open(out, 'w', encoding='utf-8', newline='').write('\n'.join(lines) + '\n')
print('not archived:', sorted(missing))
