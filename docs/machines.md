# Machines

A **machine** is a computer in the space that does a job for BAM!: one beside a label printer, say.
It **pairs once**, and is then **given jobs**. Pairing says which machine it is; a job says what it
may do. The two are apart, so a machine paired for one job takes on another without pairing again,
and loses one without losing its pairing.

There are two jobs: relaying ([Relays](relays.md)), and running flows as a kiosk
([The kiosk job](#the-kiosk-job)). A machine may hold either, both or neither. With no job it is
paired and can do nothing.

This page describes pairing, jobs, the one file a machine keeps its pairing in, and revoking.

## Pairing

Machines are added under **Admin › Machines**, by someone with `settings.manage`.

1. **An admin adds a machine,** naming it: lowercase letters, digits and hyphens, at most 63, and
   not `main`. A name is one machine's, whatever its jobs. BAM! gives a one-time code, which works
   once, for an hour, and the command to run on the machine:

   ```
   bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS
   ```

2. **The machine makes its own identity key,** an ML-DSA-65 key pair, and sends the public half
   with the code (`POST /api/v1/machines/join`). The private key never leaves the machine.
3. **BAM! answers with the machine's name and a credential.** It keeps the machine's public key
   and the credential's SHA-256, never the credential itself.
4. **The machine keeps its pairing** in a file only its owner reads (see
   [The pairing file](#the-pairing-file)). `bam join` refuses to replace a pairing already kept.

**Pairing needs nothing of relays.** It works on an instance with both relay transports off and no
`[auth] secret_key`: the mesh root that issues relays' certificates is not involved until a machine
is a relay.

A code is used up by pairing, and refused after its hour: "This code has expired". A code used
already, or mistyped, is refused alike: "This code is not valid, or was used already". **New
code** gives a machine a new one, as to pair it again after its disk was replaced; what it holds
works until the new code is used.

## Jobs

A job is given as the machine is added, or later, and taken away apart from revoking it
(`PUT /api/v1/machines/{id}/jobs`). A job not named is left as it is.

| Job | Lets the machine | Needs |
| :--- | :--- | :--- |
| `relay` | Reach printers and devices on its own network for BAM! ([Relays](relays.md)). | `[auth] secret_key`, which seals the mesh root; and a relay transport on, to link. |
| `kiosk` | Run flows as itself, for whoever walks up to it, with the roles the job is given ([The kiosk job](#the-kiosk-job)). | Someone signed in who may make API tokens (`users.manage`), to give it. |

### The relay job

- **Given as the machine is added,** it pairs as a relay with the one `bam join`: where BAM! can
  issue a certificate, the answer carries it, with what the relay needs to link.
- **Given to a machine already paired,** it becomes a relay without pairing again. `bam relay`, as
  it starts, finds its pairing holds no certificate and asks for one with the credential it has
  (`POST /api/v1/relays/renew`), and keeps what it is given with its pairing.
- **Where no certificate can be issued yet,** as with both transports off, the machine is paired
  all the same, and `bam relay` asks again as it starts. A machine without the job that asks is
  told so (`403`), not that it is nobody.
- **Taken away,** the machine is a relay no longer, at once: its credential links no bus, its key
  is refused on the mesh, it can renew nothing, and what it said of its allowlist is forgotten. It
  stays paired. Given the job again, it starts as a relay afresh, with a new certificate.

A relay added under **Admin › Relays**, or with `bam admin relay add`, is a machine added with the
relay job, and is listed under Machines too. `bam relay join` still pairs one: it takes the code of
a machine that holds the relay job, and refuses any other machine's code, leaving that code to be
used with `bam join`.

### The kiosk job

A **kiosk** is a machine left in the space to run [flows](flows.md): a terminal by the wood shop
door, where anyone leaves a board with their name on it. It runs flows **as itself**. It is no
person: nobody signs in at it, and it sits in no list of people.

- **Given as the machine is added, or later.** The form that adds a machine offers the job with
  its roles, to someone who may give it; the page adds the machine and then gives the job, by its
  own request, so a machine is added, with its code, even where the job is then refused. Later, it
  is given from the machine's row.
- **Given with roles,** each in every scope or narrowed to some, as an API token holding roles is
  given them ([Access](access.md)). They decide what the kiosk may do, exactly as they would a
  token: give it only what its flows need, in the scopes they file into.
- **Giving it is a signed-in person's,** holding `users.manage` as well as `settings.manage`. The
  job holds roles and acts by itself, as an API token does, so it is given as one is made: never by
  a token, an assistant or a script, which could otherwise leave itself a way back in. Changing
  its roles is the same. Taking it away needs only `settings.manage`.
- **The machine presents its own credential,** the one pairing gave it, as
  `Authorization: Machine <credential>`. There is no second secret. Without the kiosk job the
  credential is refused (`401`), saying so.
- **It holds its roles' permissions and the public role's,** and nothing else. Whatever needs a
  person refuses it, as it refuses any token holding roles: it makes no tokens, signs in to nothing,
  and gives no kiosk job, its own included, whatever its roles hold.
- **It may start a flow's run** where a person may: holding `flows.run` in the scopes of one of
  the flow's categories ([Flows](flows.md#what-a-run-does)). The run is the kiosk's alone.
- **History names it,** by the machine's name: "kiosk “wood-shop”, via flow “Leave something”".
- **`bam kiosk` runs it** at the machine's terminal ([Kiosks](kiosks.md)).
- **Taken away, or the machine revoked,** the kiosk may run nothing at once, and the runs it had
  under way are gone. What it did stays attributed to it by name.

To everything that asks who acted, a kiosk is an API token holding roles: the job is a row of
`api_tokens`, of the machine's name, with `machine_id` set. So there is one way to hold roles and
one way to be named in history. That token has no secret, is not listed under **API tokens**, and
is not revoked there: it ends with the job, or the machine.

`GET /api/v1/auth/me` answers a kiosk with `kind: "machine"`, the machine's `id` and `name`, and its
`permissions`.

## The pairing file

A machine has **one pairing**, in one file, and every `bam` command that acts as the machine reads
it. It holds the main node's address, the machine's name, its identity key pair and its credential,
and, for a relay, its certificate and what it links with.

| Command | Reads, in order |
| :--- | :--- |
| `bam join` | `--state`, `$BAM_MACHINE_STATE`, `$BAM_RELAY_STATE`, `machine.json`, or `relay.json` where that is the one there |
| `bam relay`, `bam relay join` | `--state`, `$BAM_RELAY_STATE`, `$BAM_MACHINE_STATE`, `relay.json`, or `machine.json` where that is the one there |

So a relay paired before machines keeps `relay.json` and reads it as it always did, and a machine
paired with `bam join` keeps `machine.json`, which `bam relay` finds once it is given the job.

## Revoking

**Revoke** ends every job a machine has, at once: its credential stops working.

- **A machine issued a certificate as a relay** stays listed, revoked, until that certificate
  expires, refusing its key and keeping its name, as a revoked relay does
  ([Relays](relays.md#revoking)).
- **Any other** has nothing outstanding: it is forgotten, and its name is free.
- **One that never paired** is removed.

### Rotating the mesh root

**Rotate the mesh root**, under Relays, unpairs every machine that holds the relay job, each to
pair again with a new code, as it always unpaired every relay: rotating is what is done when the
root may have leaked, and everything issued under it goes. A machine without the relay job holds
nothing the root issued, and stays paired.

## API

| Method and route | Permission | Purpose |
|---|---|---|
| `GET /api/v1/machines` | `settings.manage` | The machines, each with its jobs, whether it is paired, when it was last heard from and whether it is linked as a relay; and whether a relay transport is on (`relays`) and `secret_key` is set |
| `POST /api/v1/machines` | `settings.manage` | Add a machine, `{name, jobs: {relay}}`: answers its `code`, when it expires, and the `command` that pairs it |
| `POST /api/v1/machines/{id}/code` | `settings.manage` | Give a machine a new code |
| `PUT /api/v1/machines/{id}/jobs` | `settings.manage`; to give the kiosk job, a signed-in session with `users.manage` too | Give or take away jobs: `{relay, kiosk}`. `kiosk` is `{roles: [{role_id, scope_ids}]}` to give the job or change its roles, and `null` to take it away |
| `DELETE /api/v1/machines/{id}` | `settings.manage` | Revoke a machine, or remove one that never paired |
| `POST /api/v1/machines/join` | The code | Pair: `{code, identity_key, version, protocol}`, answered with the machine's name, credential and `jobs`, and a relay's certificate where it holds that job |

Over MCP, `list_machines`, `add_machine`, `new_machine_code`, `set_machine_jobs` and
`revoke_machine` manage machines. `set_machine_jobs` takes the kiosk job away (`take_kiosk`) and
never gives it. Pairing is a machine's own.

## Storage

| Migration | Change |
|---|---|
| `088` | Renamed `relays` to `machines`, with `relay_job` (true for every relay there was) and `seen_at` |
| `089` | Added `api_tokens.machine_id`, for the kiosk job; made `flow_runs` anew, a run being a person's (`user_id`) or a kiosk's (`token_id`), dropping the runs under way; added `flow_filings.token_id` |

`machines` holds each machine: its name; until it pairs, its code's SHA-256 and when it lapses; once
paired, its public identity key and its credential's SHA-256; when it paired, was last heard from
and was revoked; its version and address; and its jobs. The relay job's own columns are there too,
empty for a machine without it: when its certificate expires, whether it is linked, and its
allowlist. An archive written before `088` restores its relays as machines with the relay job
([Backups](backups.md)).
