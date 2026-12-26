# Configuration

BAM! reads a small TOML file at startup, and is set up and maintained from the `bam` command line.
The file holds only what is needed to start: the listening address, the database connection, where
uploaded files are kept, which printer devices and Bluetooth printers may be used, whether the MCP endpoint is on, the
email server, if any, and how relays connect.
Everything else lives in the database and is managed through the web interface or the API.

## The configuration file

`bam init` writes a default `config.toml`. Its schema:

```toml
[server]
host = "0.0.0.0"
port = 8080
# The address people use. Links in email lead here, and passkeys are bound
# to its host: changing the host makes them unusable (access.md#passkeys).
base_url = "http://localhost:8080"
# Reverse proxies whose X-Forwarded-For and Forwarded headers say who the
# client is, as addresses or CIDR ranges. Empty trusts no header.
# Environment: BAM_SERVER_TRUSTED_PROXIES, comma-separated.
# trusted_proxies = ["127.0.0.1", "10.0.0.0/8"]

[database]
# Drivers: "sqlite", "postgres", "mariadb"
type = "sqlite"
# SQLite DSNs use modernc.org/sqlite `_pragma` parameters. Foreign key
# enforcement is always switched on by BAM regardless of the DSN.
dsn = "data/bam.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"

[storage]
# Where uploaded files (attachments, photos among them, and label images) are kept: "local", a
# directory, or "s3", a bucket of an S3-compatible store (below).
# Environment: BAM_STORAGE_BACKEND, BAM_STORAGE_LOCAL_PATH.
backend = "local"
local_path = "./data/uploads"
# Where archives uploaded through the web wait until they are used (docs/backups.md),
# with the local backend; empty is a directory named staging beside
# local_path. With s3, they wait in the bucket. Environment:
# BAM_STORAGE_STAGING_PATH.
# staging_path = ""

# Only with backend = "s3". Environment: BAM_STORAGE_S3_ENDPOINT, _REGION,
# _BUCKET, _PREFIX, _PATH_STYLE (true or false), _ACCESS_KEY_ID and
# _SECRET_ACCESS_KEY.
# [storage.s3]
# endpoint = "https://s3.eu-west-2.amazonaws.com"
# region = "eu-west-2"
# bucket = "bam"
# prefix = ""
# path_style = false
# access_key_id = ""
# secret_access_key = ""

[printers]
# Device paths printers may be connected to directly (docs/printing.md), as
# path.Match patterns. Empty (the default) turns device connections off.
# Environment: BAM_PRINTERS_DEVICES, comma-separated.
devices = []
# Bluetooth LE printers' addresses ble connections may reach (docs/printing.md#bluetooth),
# or path.Match patterns of them, such as "7C:2F:80:*". Empty (the default) turns ble
# connections off. Environment: BAM_PRINTERS_BLUETOOTH, comma-separated.
bluetooth = []

[mcp]
# The MCP endpoint, /api/v1/mcp, for assistants (docs/mcp.md). On unless turned
# off, including for files written before it existed.
# Environment: BAM_MCP_ENABLED (true or false).
enabled = true

[assistant]
# The assistant beside the page (docs/assistant.md) is set up under Admin, Assistant.
# Any of its settings given here takes the place of Admin's, which shows it as set
# here: enabled, provider ("anthropic" or "openai"), endpoint, model, api_key, name,
# max_tokens, max_steps, max_tools, person_messages, person_tokens,
# instance_messages, instance_tokens and keep_days. Left out, each is Admin's.
# Environment: BAM_ASSISTANT_<SETTING>, such as BAM_ASSISTANT_API_KEY.

[attachments]
# Files attached to assets and categories (docs/data-model.md#attachments): the
# largest, in megabytes, and how many one asset or category may have. Images
# are also held to 15 MB, as they are decoded. allowed_types are the types
# beyond images and documents (PDF, text, Markdown, CSV) that may be attached:
# media types the content must show, such as "application/zip", or
# extensions, such as ".stl", for content that shows no type of its own.
# Empty allows none. Environment: BAM_ATTACHMENTS_MAX_FILE_MB,
# BAM_ATTACHMENTS_MAX_PER_OBJECT, and BAM_ATTACHMENTS_ALLOWED_TYPES,
# comma-separated.
max_file_mb = 25
max_per_object = 50
allowed_types = []

[purchases]
# How many days before an asset's warranty ends its warranty.expiring event is
# recorded, for notification channels (docs/notifications.md#warranties): 0 to
# 365, and 0 on the day it ends. Environment:
# BAM_PURCHASES_WARRANTY_NOTICE_DAYS.
warranty_notice_days = 30

[contracts]
# How many days before a contract ends, or before the deadline for giving
# notice on one that renews automatically, its contract.expiring event is
# recorded, for notification channels (docs/contracts.md#reminders): 0 to 365,
# and 0 on the day. Environment: BAM_CONTRACTS_REMINDER_DAYS.
reminder_days = 30

[relay]
# The relay bus's transports (docs/relays.md), each on or off: BoneMesh, on a
# port of its own, and WebSocket, at /api/v1/relay/live on the server's own
# port. Both off, the default, turns relays off. Environment:
# BAM_RELAY_BONEMESH and BAM_RELAY_WEBSOCKET (true or false), and
# BAM_RELAY_BONEMESH_PORT.
bonemesh = false
bonemesh_port = 7443
websocket = false

[notifications]
# How many days finished deliveries stay in the delivery log, and when a
# channel that keeps failing is turned off: after failing every attempt for
# disable_after_hours, or, when set, after disable_after_failures failed
# attempts in a row (docs/notifications.md). 0 turns each off.
keep_days = 30
disable_after_hours = 24
disable_after_failures = 0

[updates]
# Whether to ask, once a day, if a newer release of BAM! is out, announcing
# it as instance.update_available (docs/installing.md). Off unless turned on,
# as it reaches out to GitHub. url answers with the latest release, as
# GitHub's releases API does; another serves a fork or a mirror.
# Environment: BAM_UPDATES_CHECK (true or false) and BAM_UPDATES_URL.
check = false
url = "https://api.github.com/repos/Cambridge-Hackspace/boring-asset-manager/releases/latest"

[email]
# The SMTP server email is sent through (docs/notifications.md). Email is off
# while host is empty. tls is "starttls" (the default, port 587), "implicit"
# (port 465) or "none", which sends in the clear. ca is a PEM certificate to
# trust, for a server whose certificate no public authority signed.
# Environment: BAM_EMAIL_HOST, _PORT, _TLS, _USERNAME, _PASSWORD, _FROM,
# _REPLY_TO and _CA.
host = ""
port = 0
tls = "starttls"
username = ""
password = ""
from = "BAM! <bam@example.org>"
reply_to = ""
ca = ""

[auth]
# Seals second factors' secrets in the database, so a copy of the database
# alone cannot make their codes (docs/access.md): 32 random bytes as base64.
# bam init writes one. Keep it, and keep it the same: with another key, apps
# set up before cannot be checked. Without it, two-factor sign-in cannot be
# set up. Environment: BAM_AUTH_SECRET_KEY.
secret_key = "…"

```

### Identity providers

Providers can be set here rather than under Admin, for instances provisioned by a script
(docs/access.md#signing-in-with-an-identity-provider). Admin shows them, read-only, and the server
makes them match this file as it starts. Their secrets stay in this file. Rules name roles and
scopes by name.

```toml
[[auth.providers]]
key = "hackspace"
name = "Hackspace"
protocol = "oidc"
settings = { issuer = "https://id.hackspace.org", client_id = "bam" }
secrets = { client_secret = "…" }
button_label = "Sign in with Hackspace"   # optional
icon = ""                                 # optional
disabled = false
provision = true                          # make accounts on first sign-in
default_roles = ["Members"]
default_role_scopes = { "Members" = ["laser_cutting"] }  # optional: a default role narrowed to scopes
allowed_domains = ["hackspace.org"]
allowed_groups = []
link_by_email = false
trust_email = false
mfa_amr = ["mfa", "otp", "hwk", "swk", "fpt"]  # optional: amr values that count as two-factor
mfa_acr = []                              # optional: acr values that do
mfa_fallback = false                      # ask for BAM!'s own second factor when they do not
mfa_always_local = false                  # always ask for BAM!'s own

[[auth.providers.rules]]
claim = "groups"
value = "makerspace-admins"
role = "admin"
scopes = []
```

`protocol` is `oidc`, `oauth2` or `saml`, with that protocol's settings (docs/access.md#plain-oauth2,
docs/access.md#saml-20). A GitHub sign-in, say:

```toml
[[auth.providers]]
key = "github"
name = "GitHub"
protocol = "oauth2"
settings = { preset = "github", client_id = "Iv1.…" }
secrets = { client_secret = "…" }
```

A SAML one, with BAM!'s key in the file, as a PEM RSA private key. Without it, its requests go
unsigned and it cannot open encrypted assertions:

```toml
[[auth.providers]]
key = "corp"
name = "Corp"
protocol = "saml"
settings = { metadata_url = "https://adfs.corp.example/FederationMetadata/2007-06/FederationMetadata.xml" }
secrets = { sp_key = "-----BEGIN PRIVATE KEY-----\n…\n-----END PRIVATE KEY-----" }
```

`BAM_AUTH_PROVIDERS` gives the same as a JSON list, replacing the file's, such as
`[{"key": "hackspace", "name": "Hackspace", "protocol": "oidc", "settings": {…}}]`.

### Environment overrides

Several settings can also be given in the environment:

| Setting | Environment variable |
|---|---|
| `storage.backend` | `BAM_STORAGE_BACKEND` |
| `storage.local_path` | `BAM_STORAGE_LOCAL_PATH` |
| `storage.staging_path` | `BAM_STORAGE_STAGING_PATH` |
| `storage.s3.endpoint` | `BAM_STORAGE_S3_ENDPOINT` |
| `storage.s3.region` | `BAM_STORAGE_S3_REGION` |
| `storage.s3.bucket` | `BAM_STORAGE_S3_BUCKET` |
| `storage.s3.prefix` | `BAM_STORAGE_S3_PREFIX` |
| `storage.s3.path_style` | `BAM_STORAGE_S3_PATH_STYLE` (`true` or `false`) |
| `storage.s3.access_key_id` | `BAM_STORAGE_S3_ACCESS_KEY_ID` |
| `storage.s3.secret_access_key` | `BAM_STORAGE_S3_SECRET_ACCESS_KEY` |
| `server.trusted_proxies` | `BAM_SERVER_TRUSTED_PROXIES`, comma-separated |
| `printers.devices` | `BAM_PRINTERS_DEVICES`, comma-separated |
| `printers.bluetooth` | `BAM_PRINTERS_BLUETOOTH`, comma-separated |
| `printers.test_laser` | `BAM_PRINTERS_TEST_LASER` (`true` or `false`): offers a simulated laser that engraves nothing, for automated tests only (see [Lasers](printing.md#lasers)) |
| `mcp.enabled` | `BAM_MCP_ENABLED` (`true` or `false`) |
| `assistant.*` | `BAM_ASSISTANT_ENABLED` (`true` or `false`), `BAM_ASSISTANT_PROVIDER`, `BAM_ASSISTANT_ENDPOINT`, `BAM_ASSISTANT_MODEL`, `BAM_ASSISTANT_API_KEY`, `BAM_ASSISTANT_NAME`, `BAM_ASSISTANT_MAX_TOKENS`, `BAM_ASSISTANT_MAX_STEPS`, `BAM_ASSISTANT_MAX_TOOLS`, `BAM_ASSISTANT_PERSON_MESSAGES`, `BAM_ASSISTANT_PERSON_TOKENS`, `BAM_ASSISTANT_INSTANCE_MESSAGES`, `BAM_ASSISTANT_INSTANCE_TOKENS`, `BAM_ASSISTANT_KEEP_DAYS` (see [The assistant](assistant.md#in-the-configuration)) |
| `relay.bonemesh`, `relay.websocket` | `BAM_RELAY_BONEMESH`, `BAM_RELAY_WEBSOCKET` (`true` or `false`) |
| `relay.bonemesh_port` | `BAM_RELAY_BONEMESH_PORT` |
| `attachments.max_file_mb`, `attachments.max_per_object` | `BAM_ATTACHMENTS_MAX_FILE_MB`, `BAM_ATTACHMENTS_MAX_PER_OBJECT` |
| `attachments.allowed_types` | `BAM_ATTACHMENTS_ALLOWED_TYPES`, comma-separated |
| `purchases.warranty_notice_days` | `BAM_PURCHASES_WARRANTY_NOTICE_DAYS` |
| `contracts.reminder_days` | `BAM_CONTRACTS_REMINDER_DAYS` |
| `relay.allow` | `BAM_RELAY_ALLOW`, comma-separated: on a relay, what it may reach |
| `updates.check` | `BAM_UPDATES_CHECK` (`true` or `false`) |
| `updates.url` | `BAM_UPDATES_URL` |

On a relay, `bam relay join` reads `BAM_RELAY_JOIN` (`"<url> <code>"`) and `BAM_RELAY_STATE`, where
it keeps its pairing (see [Relays](relays.md#pairing)).
| `email.host`, `email.port`, `email.tls` | `BAM_EMAIL_HOST`, `BAM_EMAIL_PORT`, `BAM_EMAIL_TLS` |
| `email.username`, `email.password` | `BAM_EMAIL_USERNAME`, `BAM_EMAIL_PASSWORD` |
| `email.from`, `email.reply_to`, `email.ca` | `BAM_EMAIL_FROM`, `BAM_EMAIL_REPLY_TO`, `BAM_EMAIL_CA` |
| `auth.secret_key` | `BAM_AUTH_SECRET_KEY` |
| `auth.providers` | `BAM_AUTH_PROVIDERS`, a JSON list |
| `auth.test_protocol` | `BAM_AUTH_TEST_PROTOCOL` (`true` or `false`): for automated tests only |

How to set them for an installed service is in [Installing](installing.md).

### Behind a reverse proxy

BAM! knows who a request comes from by the address that connected to it. Behind a reverse proxy,
that is always the proxy, so slowing down password guessing by address would hold back everyone at
once, and the live connections list would show only the proxy.

Name the proxies in `server.trusted_proxies`, as addresses (`127.0.0.1`) or CIDR ranges
(`10.0.0.0/8`). A request from one of them comes from the rightmost address in its
`X-Forwarded-For` header (or, without one, its `Forwarded` header) that is not itself a trusted
proxy. Addresses further left are whatever the client chose to send, and are ignored.

A request from anywhere else comes from its own address, whatever its headers say, so a client
cannot claim another address by sending them. Leave the list empty when BAM! is reached directly.

## Time zone

BAM! keeps and sends every time as an instant, and has no time zone of its own until it is given
one. The **instance's time zone** is the zone the space is in, and the dates BAM! works out for
people are told in it. It is a setting, not part of the configuration file: an admin sets it in the
web app, and it takes effect at once.

Under **Admin › Installed app › Time zone**, or `PUT /api/v1/settings/time` (`settings.manage`;
`GET` with `assets.read`):

```json
{"time_zone": "America/Chicago"}
```

- `time_zone` is a name from the tz database, such as `America/Chicago` or `Europe/London`, or empty
  for UTC, which is what an instance has until it is set. A name that is no zone is refused (`400`),
  as is `Local`, which would be wherever the server happens to run. The zones are built into BAM!,
  so the server needs no database of them.
- The answer also carries `today` and `now`, the date and the time it is there, so whoever sets it
  sees what it comes to.

What follows it:

| What | Becomes |
| :--- | :--- |
| A flow's `{today}` and `{now}`, and a date counted from today such as `{today+3m}` ([Flows](flows.md#values)) | The day and time in the zone when the run began. |
| `today` in a search or query ([Queries](data-model.md#queries)) | That day. |
| What a flow filed being overdue ([Left past its date](flows.md#left-past-its-date)) | The day after its date begins in the zone. |
| Dates on labels: `{{loan.due}}` and a review's dates ([Labels](labels.md)) | The day in the zone. |
| An asset's sheet, and the line saying when a PDF was made ([Reports](reports.md#pdf)) | The zone's date and time; the PDF's line names the zone. |
| The days and times a notification or a loan reminder names ([Notifications](notifications.md)) | The day in the zone; a time names the zone. Until a zone is set, an overdue loan's day says "(UTC)". |
| The day a warranty or a contract is announced as ending ([Notifications](notifications.md)) | The zone's day. |

What does not:

- Times in the API, in exports and in the database stay instants, in UTC.
- A day written out, `2026-03-01`, in a search or a date field is that calendar day wherever it is.
- A date written as a date, a warranty's end or a collect-by day, is said in a notification as it was written.
- A report's weeks and months are counted in UTC.
- A scheduled hook has its own `time_zone` ([Hooks](hooks.md)), UTC when it names none.

Changing the zone changes nothing already filed. A date a flow set yesterday is the date it set.

**Before there was this setting** a flow's `{today}` was the day in the server's own zone, its `TZ`, and everything
else was UTC's. An instance whose server ran in a zone other than UTC should set this to that zone
when it upgrades, or its flows count from UTC's day.

## Where uploaded files are kept

Attachments (photos among them), images' thumbnails and label images are files. They are kept through one interface,
`internal/filestore`, so the rest of bam treats a file in a directory and an object in a bucket
alike.

Each file is stored by a key, `photos/<id>` (every attachment, of an asset or a category, and each
image's thumbnail) or `images/<id>`. Files are always served by bam, which
checks who may see them. There are no links to the store that would work for anyone holding one.

### Backends

- **`local`** (the default): files in `storage.local_path`, each at its key below it, as they
  always were. Each is written to a temporary file and renamed into place.
- **`s3`:** objects in a bucket of any S3-compatible store (AWS, MinIO, Garage, Ceph, Backblaze
  B2, Cloudflare R2). Each object is named `prefix` followed by its key, so one bucket can hold
  more than bam's.

### S3 details

- Requests are signed with AWS Signature Version 4 by bam's own small client, with no SDK.
- `path_style` puts the bucket in the path (`endpoint/bucket/key`), as most stores but AWS expect.
  Otherwise the bucket goes in the host name.
- `region` is `us-east-1` when empty.
- The keys are never logged.

### Checking the store at startup

At startup, `bam serve` writes, reads back and deletes a small object. A store that cannot be
reached or written therefore stops it with a plain error, rather than failing the first upload.
Its log says which store it uses ("Uploaded files are kept in S3 bucket bam at https://…").

With PostgreSQL or MariaDB and `s3`, an instance keeps nothing on its own disk. It can move hosts,
or run as more than one copy, without copying a directory.

### Keeping files and rows in step

A file and its row cannot be written in one transaction. So a file is written before its row and
deleted after it, and a sweep tidies what a failure part way leaves.

The sweep:

- removes each file no row names (an attachment, an image's thumbnail, a label image) once it is a day
  old, so as never to take an upload under way
- reports the rows whose file is missing

`bam serve` sweeps at startup and every six hours, logging what it finds. `bam storage sweep`
sweeps once. It lists what it removes (or, with `--dry-run`, would remove), what it keeps for now,
and what is missing.

### Moving between stores

`bam storage copy --to <file>` copies every uploaded file to the store named by the `[storage]`
table of another configuration file. It reads each file back to check it is the same, and refuses
to copy a store onto itself.

To move:

1. Stop BAM.
2. Copy.
3. Point the configuration at the new store.

## Command line

BAM does not use a web-based setup wizard for core security initialization. Provisioning is done
with the `bam` command:

```bash
# Generate a default configuration file
./bam init --config ./config.toml

# Run database migrations
./bam migrate --config ./config.toml

# Provision the initial administrator account (bypasses lockout guards)
./bam admin create \
  --email "admin@example.com" \
  --password "temporary-secure-password" \
  --name "Ada Admin" \
  --config ./config.toml

# Later, for anyone locked out: set their password, signing them out everywhere
./bam admin password --email "admin@example.com" --password "another-password" --config ./config.toml

# For anyone who has lost their authenticator app: remove their second factors,
# signing them out everywhere (docs/access.md)
./bam admin mfa reset --email "admin@example.com" --config ./config.toml

# Stop requiring admins to sign in with a second factor, such as where none
# can be set up yet; leave --off out to require it again (docs/access.md)
./bam admin mfa require --role admin --off --config ./config.toml

# Start the daemon
./bam serve --config ./config.toml

# Back up the instance, files and all, on any database (safe while running),
# and restore it into a new one (with BAM stopped); docs/backups.md. A --to ending in
# .db copies a SQLite database instead, which restore puts back (docs/installing.md)
./bam backup --config ./config.toml --to ./bam-backup.bam.tar.gz
./bam restore --config ./config.toml --from ./bam-backup.bam.tar.gz
./bam backup --config ./config.toml --to ./bam-backup.db
./bam restore --config ./config.toml --from ./bam-backup.db

# Package part of the instance to share (docs/packages.md), and merge one into another,
# under a category, saying first what it would do
./bam export --config ./config.toml --select subtree:Tools --name Tools --to ./tools.bam.tar.gz
./bam import --config ./config.toml --from ./tools.bam.tar.gz --anchor Lab --check

# Keep uploaded files in step with the database: remove those no row names,
# older than a day, and list rows whose file is missing (--dry-run removes
# nothing); and copy every uploaded file to the store another configuration
# file's [storage] names, as from a directory to a bucket (docs/configuration.md)
./bam storage sweep --config ./config.toml --dry-run
./bam storage copy --config ./config.toml --to ./config.s3.toml

# Relay an assistant that starts local programs to a server's MCP endpoint,
# as the API token in $BAM_TOKEN (docs/mcp.md)
BAM_TOKEN=bam_… ./bam mcp --url https://bam.example.org

# Send a test email through the [email] server (docs/notifications.md)
./bam email test --config ./config.toml --to you@example.org

# Record that an update failed and was rolled back, for notifications, as
# bam-update does once the release it put back is running (docs/installing.md)
./bam update failed --config ./config.toml --tried v1.3.0 --reason "it did not answer its health check" --restored

# Add a relay on the main node, printing the code that pairs it once, within the
# hour; then pair the relay's machine with it, keeping the pairing in relay.json,
# --state or $BAM_RELAY_STATE (docs/relays.md#pairing). With no arguments, join
# reads "<url> <code>" from $BAM_RELAY_JOIN
./bam admin relay add --name front-desk --config ./config.toml
./bam relay join https://bam.example.org ABCD-EFGH-JKMN-PQRS

```

### Commands at a glance

| Command | What it does | Read more |
|---|---|---|
| `bam init` | Writes a default configuration file, with a new `[auth] secret_key`. | |
| `bam migrate` | Runs database migrations. | |
| `bam admin create` | Provisions the first administrator, bypassing lockout guards. | [Access](access.md) |
| `bam admin password` | Sets a locked-out user's password, signing them out everywhere. | [Access](access.md) |
| `bam admin mfa reset` | Removes a user's second factors, admins included, signing them out everywhere. | [Access](access.md#two-factor-sign-in) |
| `bam admin mfa require` | Sets whether a role, the admin role's included, requires two-factor sign-in; `--off` stops requiring it. | [Access](access.md#requiring-two-factor-sign-in) |
| `bam serve` | Starts the server. | |
| `bam backup` | Backs up the instance as an archive, files and all, on any database, safely while running. With a `--to` ending in `.db`, copies a SQLite database instead. | [Backups](backups.md) |
| `bam restore` | Restores an archive into a new instance, with BAM stopped, or puts back a SQLite `.db` copy. | [Backups](backups.md), [Installing](installing.md) |
| `bam export` | Packages part of the instance to share. | [Packages](packages.md) |
| `bam import` | Merges a package into the instance under a category; `--check` says first what it would do. | [Packages](packages.md) |
| `bam storage sweep` | Removes uploaded files no row names, older than a day, and lists rows whose file is missing. `--dry-run` removes nothing. | [Above](#keeping-files-and-rows-in-step) |
| `bam storage copy` | Copies every uploaded file to the store another configuration file's `[storage]` names. | [Above](#moving-between-stores) |
| `bam mcp` | Relays an assistant that starts local programs to a server's MCP endpoint, as the API token in `$BAM_TOKEN`. | [MCP](mcp.md) |
| `bam email test` | Sends a test email through the `[email]` server, so a mistake shows before a notification is missed. | [Notifications](notifications.md#email) |
| `bam update failed` | Records `instance.update_failed`: an update to `--tried` failed, `--reason` why, and was rolled back, with the database restored when `--restored`. `bam-update` runs it. | [Installing](installing.md#what-an-update-does) |
| `bam admin relay add` | Adds a relay, printing the one-time code that pairs it and the command to run on the relay. | [Relays](relays.md#without-the-web-interface) |
| `bam relay join` | Pairs this machine as a relay of the main node at an address, with its code, or with `$BAM_RELAY_JOIN`, keeping the pairing in `relay.json`, `--state` or `$BAM_RELAY_STATE`. | [Relays](relays.md#pairing) |
| `bam relay` | Runs this machine as a relay, beside its printers, with the pairing `bam relay join` kept, and the allowlist in `--config`'s `[relay] allow`, `[printers] devices` and `[printers] bluetooth`. `--bonemesh=false` or `--websocket=false` turns a transport off. | [Relays](relays.md#running-a-relay) |
