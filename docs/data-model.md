# Data model

BAM! keeps track of assets: the things you own, lend, use up and label. Each asset belongs to one
or more categories, carries values for the fields those categories define, has codes that
barcodes and QR codes resolve to, and can be linked to other assets, such as the bin it sits in.
This page describes those pieces, how they relate, and how BAM! stores them.

Who may see and change each piece is covered in [Access](access.md).

## Overview

```
                     ┌──────────────────┐
                     │   Field Corpus   │
                     │  (Global Corpus) │
                     └────────┬─────────┘
                              │
               ┌──────────────┴──────────────┐
               ▼                             ▼
    ┌──────────────────────┐      ┌──────────────────────┐
    │   Category Fields    │      │  Asset Field Values  │
    │ (required / optional)│      │   (stored as text)   │
    └──────────┬───────────┘      └──────────┬───────────┘
               │                             │
               ▼                             ▼
    ┌──────────────────────┐      ┌──────────────────────┐
    │      Categories      │◄────►│        Assets        │
    │  (Single-Parent Tree)│ M:N  │   (UUID, Consumable) │
    └──────────┬───────────┘      └──────────┬───────────┘
               │ 1:M                         │ 1:M
               ▼                             ▼
    ┌──────────────────────┐      ┌──────────────────────┐
    │   Label Templates    │      │ Asset Generator IDs  │
    │  (Declarative Blocks)│      │  (Micro QR / QR IDs) │
    └──────────────────────┘      └──────────────────────┘

```

- **Fields** live in one global corpus. Categories pick fields from it, and assets store a value
  for each field they have, as text.
- **Categories** form a single-parent tree. An asset can belong to several categories at once.
- **Label templates** belong to categories (see [Labels](labels.md)).
- **Codes** (generator IDs) belong to assets, so that scanning a label finds the asset.

## Fields

Every field is defined once, in a global corpus, and reused by any category that needs it. A
field has a key, a label and a validation type: `text`, `number`, `date`, `url`, `select` or
`person`.

A `select` field offers a fixed set of choices, and may name one of them as the default. Each
choice's value must be unique, and a default, if present, must be one of the choice values.

On the Fields page you give each choice a label only. BAM! makes the choice's value from the
label, the same way it makes field keys, and shows it under the label with **Change** to set a
different one. A value that is already stored never changes by itself.

### Person fields

A `person` field names people: who looks after a machine, whom to ask about it, who trained on
it. It names one person, or several with `{"multiple": true}` in its options.

- **Stored by user ID.** The value holds the people's user IDs, separated by commas, so a
  renamed person's fields show their new name, and two people of the same name stay apart.
  `asset_field_people` indexes them, so assets are found by who is in a field.
- **Choosing someone.** Typing part of a name offers the people whose names hold it: the people
  who may read assets there, and the people without accounts. Only those with `assets.track` for
  the asset are offered anyone (`GET /api/v1/people/choices`). Anyone may name themselves. A
  value naming anyone else is refused (`403`).
- **Who sees whom.** With `assets.track` for the asset, a person field shows names. Without it,
  it shows that someone is set, but not who (`hidden_people` counts them), and the requester
  only themselves. A field marked public, `{"public": true}`, shows its names to anyone who can
  read the asset, the public role included. Emails never show on asset pages, lists, history or
  labels.
- **Keeping whom one cannot see.** An edit keeps the people a field names that the requester
  does not see. In a field naming one person, naming someone replaces them.
- **People without accounts.** With `people.add`, which `users.manage` includes, typing a name
  that matches no one offers to add it (`POST /api/v1/people`). A person without an account has
  a name, an email or none, no password, no identity and no roles, and shows on the **Users**
  page as unable to sign in. Signing in first through an identity provider that links by
  verified email joins them (see [Who signs in as whom](access.md#who-signs-in-as-whom)). Giving
  them a password, or linking an identity by hand, gives them an account too.
- **Merging.** Those who manage users can merge a person without an account into another person
  (`POST /api/v1/users/{id}/merge`). Every field naming the first then names the second, each
  asset's history saying so, and the first is archived.
- **People who leave.** Deactivating or archiving someone leaves their fields set, their name
  marked as no longer active.
- **History.** A change to a person field is recorded with the names it held then, and shows
  only to those with `assets.track`.
- **Everywhere else.** The asset list finds assets by person (`?person=me`, with
  `person_field` to name the field), as do reports (`"person": "me"` in the filter). Label
  bindings, `{{field.owner}}`, print the names the requester sees. CSV and Excel exports hold
  names, and imports take emails or names (see [CSV](csv.md)). Over MCP, person fields are set
  by user ID, email or a name only one person has. A flow's form asks for people with a
  `person` question.

A field becomes a person field, or stops being one, only while no asset has a value for it, as
its values mean nothing as another type's.

## Categories

Categories form a single-parent tree: each category has at most one parent, and a category with
none is a root. A category can be:

- **Consumable**, counting stock that gets used up, with an optional low-stock threshold (see
  [Stock and lending](stock-and-lending.md)).
- **Running low**, a flag set by hand or by the threshold.
- **Colored**, with a hex color.

Each category chooses fields from the corpus and marks each one required or optional.

### Inheritance

A category inherits every field of its parent, its parent's parent, and so on up to the root.

An asset can belong to several categories at once. It has the union of the fields defined across
all of its categories and all of their ancestors. When a field is required in one of those
categories and optional in another, required wins.

### Categories that imply others

A category can say that its members also count in other categories, anywhere in the tree: an
asset in it, or below it, counts in their totals and thresholds, and is found when filtering by
them and in reports on them. That is all: no fields, scopes or templates come through, so an asset's
form and who can see it are unchanged. See [Pools](stock-and-lending.md#pools).

### Uncategorized

An asset removed from every category goes into the virtual system category **Uncategorized**.
That category hides itself in navigation lists while it holds no assets.

An asset never loses its field values when it leaves a category. Values for fields it no longer
has stay stored.

### Duplicating a category

The category page's **Duplicate** copies the category as saved, beside the original under the
same parent. A copy is named "<name> copy" unless you give it a name. The copy takes:

- its color, and its consumable, lendable, unit and threshold settings;
- its own fields, and which of them are required;
- the link types it suggests;
- the actions it offers, and whether they cascade;
- its scopes;
- the categories it counts in, but not those counting in it;
- its scan and label templates. These are the same templates, shared, not copies of them.

The copy does not take the category's subcategories or assets, nor a running-low flag set by
hand. A copy with a threshold flags itself as running low, being empty, as any new category
does.

The scopes are copied even when the person duplicating has no `users.manage` and so could not set
scopes themselves. Without them, the copy would put its assets where the original's scopes keep
them from being seen.

**Uncategorized** cannot be copied.

## Assets

An asset is identified by a random UUIDv4 and records when it was created, last updated and
archived. It may count its stock by quantity, in a unit, with its own low-stock threshold and
running-low flag (see [Stock and lending](stock-and-lending.md)). It may have an icon of its own,
drawn in place of its categories' icons (see [Icons](icons.md)).

### Archiving and restoring

Archiving takes an asset out of use without deleting it. An archived asset cannot be edited, used
or restocked, and its codes are released so other assets can take them.

Archived assets are listed apart from the rest, most recently archived first, with the same
category and search filters. Search finds them by name only, since their codes are released.

Restoring an asset brings it back with the codes that archiving released, except any that another
asset has taken since. The restore response lists those as `skipped_codes`. Assets archived
before BAM! recorded the codes it released come back with no codes (see
[Stock and lending](stock-and-lending.md)). Restoring counts toward low-stock thresholds as
creating does.

An asset that holds active assets through a location link cannot be archived until they are
moved out (`409`). See [Associations](#associations).

### Duplicating an asset

The asset page's **Duplicate…** opens the new-asset form (`/assets/new?like={id}`), filled in
from the asset, so you change only what differs. The draft takes:

- its name;
- its categories (but not Uncategorized), and the values of the fields they give it;
- its stock, including the quantity;
- its own icon, while the build still draws asset icons;
- for each of its codes, the next code in that code's own series. After `SP-014` comes `SP-015`,
  however high the `HS-` codes go. A code that does not end in a number gets no successor.
- its links, each with its type, label, other asset, direction, and whether it is a location.

In the form, where the asset is goes under **Where is it?**. The other links are listed, and each
is made when the asset is created unless you untick it. Its attachments, its photos among them,
are listed the same way, and copied unless unticked.

A link is left out of the draft when:

- the copy taking it would take the other asset away from the original. A single type's far end
  can have only one such link (a box contains a thing, and a thing is in one box).
- the other asset is archived.
- the person duplicating may not change the other asset.

Condition, loans, history and [purchase details](#purchases) are not copied: the new asset
starts its own, bought on its own. Attachments are not
part of the draft itself; they are copied when the new asset is created.

### Adding assets from elsewhere

The new-asset form starts from wherever you opened it, as its query string says. These options
combine:

| Query | Opened from | Effect |
|---|---|---|
| `?like={id}` | an asset page's **Duplicate…** | Fills the form in from that asset, as above. |
| `?in={id}` | an asset page's **Add something inside…**, where a link type makes locations | Puts the new asset in that asset. |
| `?category={id}` | a category page's **Add an asset to it** | Puts the new asset in that category. |
| `?link={type id}:{out\|in}&to={id}` | the **Links** panel's **New asset…** | Links the new asset to that asset, read from the new asset: `out` by the type's name, `in` by its inverse, as the link chosen there would read. |

A location link read by its inverse says where the new asset is. Each link is made after the asset
is created, as the one under **Where is it?** is. **Cancel** goes back to where the form was
opened.

### Creating several in a row

**Create and add another** does what **Create asset** does: it creates the asset, links it, and
queues its label. Then it keeps the form as it was, ready for the next one:

- each code is replaced by the next in that code's series, as `GET /api/v1/assets/{id}/copy`
  suggests from the asset just made;
- the name is selected, so you can type over it;
- the assets made so far are listed, linked.

### Attachments

Assets, categories, [vendors](vendors.md), [contracts](contracts.md) and
[purchase orders](purchase-orders.md) carry files:
**attachments**. Each has a name, a description, who added it and when, and its place in its
owner's order. Each is of one kind, decided by its content, not by its file's name alone:

| Kind | What | How it is kept and served |
|---|---|---|
| `image` | A JPEG or PNG: a photo. | As under [Photos](#photos), below, and shown in the page. |
| `document` | A PDF, whose content must begin as one does, or plain text (`.txt`, `.text`, `.log`), Markdown (`.md`, `.markdown`) or CSV (`.csv`), whose content must be UTF-8 text. | As uploaded, and only ever downloaded. |
| `other` | A type the configuration allows (`[attachments] allowed_types`, see [Configuration](configuration.md)): a media type the content shows, such as `application/zip`, or an extension, such as `.stl`, for content that shows no type of its own. | As uploaded, and only ever downloaded, as bytes. |

Anything else is refused. A file is at most `max_file_mb` (25 MB unless configured), and an asset,
a category, a vendor or a contract has at most `max_per_object` attachments (50 unless configured); an upload past
either is refused with `413` or `409`. A PDF has no thumbnail: the page shows an icon for it, as
drawing a PDF's first page needs more than BAM! carries.

Documents and other files are served with `Content-Disposition: attachment`,
`X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox`, and other files as
`application/octet-stream`, so that an uploaded HTML page or SVG is downloaded, never shown, and
never runs, even opened directly.

An asset's attachments follow `assets.write` to change, and its read access, scopes and all, to
see. The one named as its invoice also needs `purchases.read` for it (see [Purchases](#purchases)).
A category's follow `categories.manage` to change, and `assets.read`, as the category itself
does, to see. A vendor's follow `vendors.manage` in its scopes to change, and seeing the vendor
to see. Who added each is shown to those who track the asset (`assets.track`), as its
history shows people. Adding and removing attachments is recorded in their owner's history: an
asset's in `asset.edited` events, an image as a `photo` change and anything else as an
`attachment` change, a category's in `category.edited` events, and a vendor's in `vendor.edited`
events. An archived asset's
attachments cannot be changed. When comments come (#223), a file attached while writing one will
be attached to what the comment is on.

You can also copy another asset's attachments onto this one, as duplicating an asset does. The
copies go after this asset's own, in their order, as files of their own, so removing one leaves
the other. Either all of them are copied or none are: if that would take it past its limit, the
request fails with `409`.

### Photos

An asset's photos are its image attachments, in their order among its attachments. The first is
shown beside the asset in lists. Before attachments (migration `067`), assets had photos alone;
they became image attachments, in the same order, named by their files, and their routes are kept
as they were.

You can upload a JPEG or PNG of up to 15 MB (or `max_file_mb`, if less), at most 12,000 pixels on
a side and 50 megapixels. BAM! decodes every photo and encodes it again, so it keeps none of its
file's metadata, such as where it was taken. A JPEG is first turned upright, as its EXIF
orientation says. Photos are scaled down to 2048 pixels on their longer side, with a 320-pixel
thumbnail.

The photo routes see images alone: ordering photos moves them among the places images have,
leaving the other attachments where they are, and copying photos copies images alone.

### Condition

An asset's condition says whether it can be used:

- `ok`
- `needs_maintenance`
- `out_of_service`

A condition other than `ok` comes with a note of up to 255 characters saying what is wrong. An ok
asset keeps no note.

Reporting a problem needs `assets.report` or `assets.write`. Marking an asset `ok` again needs
`assets.write`. An archived asset's condition cannot be changed.

Each change records an `asset.condition_changed` event, with the condition before and after and
the note. Notification channels can subscribe to it (see [Notifications](notifications.md)).
Setting the same condition and note again records nothing.

The asset list filters on condition with `?condition=`: one of the three conditions, or `problem`
for any asset that is not ok. The home page lists the assets that need attention.

### Purchases

Every asset can record where it came from, in its **Purchase** section. Each detail is optional:

| Detail | What | In the API |
|---|---|---|
| Vendor | The [vendor](vendors.md) it was bought from. | `vendor_id`, and `vendor_name` in answers |
| Ordered, received | The dates it was ordered and arrived. | `order_date`, `received_date` |
| Price | What it cost, in its currency. | `price` and `currency` |
| Order number | The order or invoice number, up to 255 characters. | `order_number` |
| Warranty | The date its warranty ends. | `warranty_end` |
| Invoice | One of its own [attachments](#attachments), such as a PDF. | `invoice_attachment_id`, and `invoice_name` in answers |

These are built in, rather than fields a category defines, so that reports, the vendor's page and
warranties can rely on them.

- **Dates** are written `YYYY-MM-DD`, and are days, not moments.
- **Prices** are kept exactly, as a whole number of the currency's minor units (pence or cents),
  never as a float. They are written as a decimal with the currency's places: `12.50` in `GBP`,
  `1300` in `JPY`, which has no minor unit. A price needs its currency, its three-letter ISO 4217
  code. It takes no more places than the currency has, and no sign, grouping or symbol. The
  largest is fifteen digits, which a spreadsheet keeps exactly.
- **The invoice** must be one of the asset's own attachments, so it can be named only once the
  asset has some. Removing that attachment forgets it as the invoice, and the asset's history
  says so.
- **A vendor deleted** is forgotten as the vendor of every asset bought from it. The rest of
  their purchase details stay.
- **Received against a purchase order**, an asset is given its details by the order: its vendor,
  dates, number and price (see [Purchase orders](purchase-orders.md#receiving)).

**Who sees them.** Anyone who reads an asset sees its vendor, when they may see the vendor (see
[Vendors](vendors.md)), and its dates. Its price, currency, order number and invoice also need
`purchases.read` for the asset (see [Access](access.md#seeing-prices)). Without it, they are left
out of its page, the asset list, its history, exports, reports, labels, packages and MCP, and
answers mark it `"prices_hidden": true`.

**The invoice's attachment** follows the same rule. Without `purchases.read` for the asset, it is
left out of its attachments and photos, on its page, in the API, MCP and packages, and is answered
`404` when downloaded, renamed or removed. Ordering the attachments keeps it where it is, and
copying them leaves it behind. Once it is no longer the invoice, it is an ordinary attachment.

**Changing them** follows `assets.write`, in the asset form or with `purchase` in
`POST /api/v1/assets` and `PUT /api/v1/assets/{id}`. An object replaces every detail, so one left
out is emptied; leaving `purchase` out keeps them. Two things are kept as they are, whatever the
request says:

- without `purchases.read`, the price, currency, order number and invoice, which the requester
  cannot see;
- a vendor the requester cannot see, unless they name another.

Naming a vendor the requester cannot see is refused (`400`).

**History.** Changes are recorded in `asset.edited` events, as `vendor`, `order_date`,
`received_date`, `price` (with its currency), `order_number`, `warranty_end` and `invoice`
changes. Those who cannot see prices see neither the `price`, `order_number` and `invoice`
changes, nor an edit that changed nothing else.

**Warranties.** A number of days before an asset's warranty ends, 30 unless configured
(`[purchases] warranty_notice_days`, see [Configuration](configuration.md)), BAM! records a
`warranty.expiring` event, which notification channels can subscribe to (see
[Notifications](notifications.md)). Each asset's warranty is announced once for each end it has:
a new end is announced again. A warranty that had already ended when first seen is not, nor is
an archived asset's. Several servers sharing a database announce it once.

The warranty end is the warranty the asset came with. An extended warranty, or one bought
separately, is a [contract](contracts.md#warranties) of the kind `warranty`, kept apart from it
and reminded of on its own.

The asset list keeps the assets bought from a vendor with `?vendor_id=`, which answers `404` for a
vendor the requester cannot see. A vendor's page lists them. [Reports](reports.md) filter and
show purchase details, and the CSV and Excel files carry them (see [CSV](csv.md)).

### Codes

An asset can carry codes for barcodes and QR codes: custom, human-readable codes, or short
sequences that BAM! allocates. Each code belongs to a generator type and is checked against that
type's limits:

| Generator type | Key | Allowed codes |
|---|---|---|
| Micro QR | `micro_qr` | Constrained by physical matrix bounds and version capacity (M2–M4). Custom IDs use only the QR alphanumeric character set (`0-9`, `A-Z`, space, `$%*+-./:`) and are capped at the largest symbol's (M4-L) payload: 35 characters for purely numeric codes, 21 otherwise. |
| Standard QR | `qr` | Arbitrary UTF-8 payloads up to 2953 encoded bytes (version 40-L byte mode), and dynamic URL templates (`{base_url}/a/{asset_uuid}` or a custom slug). |
| Code 128 | `code128` | Printable ASCII (32–126) only, at most 80 characters, so labels stay scannable. |
| NFC tag | `nfc` | An NFC tag's serial number (UID): 4, 7 or 10 bytes in hex. |

The pair of generator type and code must be unique across all active assets, so scanning any
generated code resolves to a single asset. Archiving an asset releases its codes.

#### NFC tags

Every NFC tag has a serial number, fixed by its maker and readable even when the tag is locked
or holds something else. Recording it as the asset's `nfc` code lets a tag already stuck on
something, or one that can't be written, find the asset. It is a code no label prints: templates
can't draw it as a barcode, though `{{asset.code.nfc}}` puts it in text, and
`GET /api/v1/generators` lists it with `"printable": false`.

The serial number is kept as upper-case hex bytes joined by colons (`04:A2:3B:1C:5D:80:00`),
however it was written: run together, in either case, or with colons, spaces or dashes between
the bytes. Looking up a code (`GET /api/v1/scan/{code}`, hooks, the assistant) finds it in any
of those forms, as a phone reports it (`04:a2:3b:...`) or as a tag app shows it. Serial numbers
don't run in series, so **Assign the next code** isn't offered for them, and **Duplicate…**
leaves the new asset without one.

In Chrome on Android, **Add tag** on the asset form reads the serial number of a tag held to the
phone (Web NFC); elsewhere it is typed. A serial number can be copied onto another tag, so it
identifies an asset and never authorizes anything.

Codes are compared exactly. `Drill` and `drill` are different codes, and so are `é` written as
one character and `e` followed by a combining accent, on every database (see
[Stored text](#stored-text)).

#### Next code

The asset form's **Assign the next code** asks BAM! to suggest a code. The suggestion is one more
than the highest code of that type that ends in a number, keeping its prefix and zero-padding and
skipping any code already taken: after `HS-105` comes `HS-106`, and after `BIN-0099` comes
`BIN-0100`. When no code of that type ends in a number, the suggestion is empty (`""`).

A suggestion takes nothing: two people who ask are told the same code, and the second to save is
refused it. Where assets are made without a person choosing each code, as a
[flow](flows.md#create-create) or another program makes them, the code is **given as the asset is
created** instead:

```json
POST /api/v1/assets
{"name": "Oak", "next_codes": [{"generator_type": "code128", "like": "WM-0001"}]}
```

- **`like` is an example of the series.** The asset is given one more than the highest code of
  that type with the example's prefix, with its zero-padding: after `WM-0041` comes `WM-0042`,
  however high the `HS-` codes go.
- **The first of a series is the example itself,** when no code of that type has its prefix yet.
- **It is taken with the asset,** in the transaction that creates it, under the lock every
  creation holds. Two created at once are never given the same code, and a creation that fails
  takes none.
- **A type is named once,** among `generator_keys` and `next_codes` together.
- **Refused (`400`), saying why:** a type whose codes do not run in series (`nfc`), an example that
  is not a code of that type or does not end in a number, and a series whose next code would be
  longer than the type allows.

`GET /api/v1/generators/{type}/next-code?like=WM-0001` says what an asset created now would be
given, taking nothing.

## Associations

Assets link to one another: a bin contains screws, and a drill is used with its bits. Links also
say where things are.

### Relation types

Relation types are a shared list, like the field corpus. Each type has:

- a **name**, read from the first asset (`contains`);
- an **inverse name**, read from the second asset (`contained in`);
- **symmetric**, for a type that reads the same both ways (`used with`). Its inverse name is its
  name.
- **single**, when the second asset can have only one such link (a thing is in one place).
- **location**, for a type whose links say where things are. A location type must be single.
- **followed**, for a type whose links make sense as a chain, followed through several hops (see
  [Following links](#following-links)).

Names and inverse names are up to 64 characters. BAM! seeds four types: `contains` (a location
type), `has part`, `used with` and `depends on` / `needed by` (followed). Migration 074 seeds
`depends on` unless a type already has one of its names, and follows a type of the instance's own
named `depends on` instead.

Names are also written as verbs in CSV files (see [CSV](csv.md)): lowercased, with each run of
characters other than letters and digits made `_`, so `contained in` becomes `contained_in`. A
name whose verb another type already has is refused (`409`), and so is a name with no letters or
digits.

While links use a type, only its names, and whether it is followed, can change, and it cannot be
deleted (`409`, with how many links use it).

A category can suggest relation types. An asset gathers the suggestions of its categories and
their ancestors, and the web app offers those types first.

### Links

A link is stored once and reads correctly from both assets. You make a link from one asset,
reading it from that asset's side: outgoing by the type's name ("this bin contains those
screws"), or incoming by its inverse ("these screws are contained in that bin").

For a single type, linking the second asset to something new moves it, ending its old link. BAM!
refuses:

- a link that would make a loop of a single type, such as a bin inside its own contents;
- an asset linked to itself;
- a link that already exists, either way round for a symmetric type;
- links to archived assets.

An asset's page lists its links, and its location: the chain of containers through location
links, outermost first (Shelf 2 › Bin A3).

Adding or removing a link records an `asset.edited` change on both assets (`"what": "link"`),
with the label read from that asset and the other asset's name. A move shows on the thing moved, on its old container
and on its new one.

An asset that holds active assets through a location link cannot be archived until they are
moved out (`409`). An archived asset keeps its links, marked as archived, so restoring it puts it
back where it was.

### Where things are

In the web app:

- the asset form's **Where is it?** finds the asset this one is in, and links it there when saved,
  moving it from wherever it was;
- an asset's page always has a **Where** row, with **Move**;
- an asset that holds others lists them under **Contents**;
- the asset list has a **Where** column, showing the place each asset is directly in.

### Following links

Some links mean more when followed: the laser cutter depends on the extractor, which depends on
the three-phase supply, which depends on the main breaker. Following the links of followed types
answers "what stops working if the breaker trips?". `contains` forms chains through location links
already, and keeps working as it does.

An asset's graph follows its followed links:

- **out**, to what it needs, from the link's first asset to its second ("the cutter depends on
  the extractor");
- **in**, to what needs it;
- or **both**, the default.

It follows 1 to 10 hops, 5 by default, through every followed type or those chosen. A symmetric
followed type is followed both ways. Each asset comes with its name, categories, icon and
condition, whether it is archived (archived assets are included, since a dependency on something
archived is worth knowing), and how many hops away it is; each link with its type and its two
assets, as stored.

- **Loops** are allowed for followed types that are not single (A needs B, B needs A). Following
  one stops where it comes back round, and the graph lists each loop's assets.
- **Limits:** at most 500 assets. Past that, the graph is cut short at the hop where it went past,
  keeping the first assets by name; it says so (`truncated`, `truncated_at`), and marks the assets
  whose links were not all followed (`cut`).
- **Scopes:** an asset the requester may not read is never named. It is counted (`hidden`), and
  links are not followed through it, so a chain the requester cannot see stays unseen.

Following reads each hop with a query or two for the whole of it, never one per asset. It uses
`asset_links` as it is: its unique key (type, from, to) and `idx_asset_links_to` (to, type)
already index both ends, so no index is added.

The **map** of a category or a search is every asset in it, as the asset list finds them, with the
followed links among them, cut short at 500 assets.

In the web app, an asset's page has a **Graph** tab, drawing it with what needs it to the left and
what it needs to the right, by hops; the asset list and a category's page link to the **Graph**
page, the map. Each asset shows its icon and name, and is marked when its condition is not
working; clicking one opens it, its graph redrawn around it. Under the drawing, the same graph is
a nested list, by hops, for the keyboard and screen readers. The drawing downloads as SVG or PDF,
drawn on a page by the server from the same layout. The layout is BAM!'s own: each asset in a
column by hops (for the map, one column left of what it needs, loops broken where a walk by name
comes back round), and the rows of each column ordered by where their links lead, to cross as few
as a few sweeps find.

Reports and labels count followed links (see [Reports](reports.md)): `{{asset.needs}}` and
`{{asset.needed_by}}`, the assets one hop away, and `{{asset.needs_all}}` and
`{{asset.needed_by_all}}`, those within 10 hops. Sorting by `{{asset.needed_by_all}}`, descending,
ranks the assets whose loss would reach furthest. An asset the requester may not read is counted
but not followed through, as in a graph.

## Stored text

Text behaves the same on every database, whatever the server's defaults.

### Rules

- Text must be valid UTF-8 and may not contain a NUL character, since PostgreSQL cannot store one.
- Names, labels, choices, codes and email addresses hold up to 255 characters.
- Field values hold up to 10,000 characters.
- Lengths count characters, not bytes.

Text that breaks these rules is refused with `400`, or, in an import, reported as a problem
against its row and column. It is never cut short or altered.

Uploaded image names are the exception: they are cleaned instead. Control characters and invalid
bytes are dropped, and the name is cut to 255 characters.

A request with a NUL character, or bytes that are not UTF-8, in its path, its query or any string
of a JSON body is refused with `400` before it reaches a handler, since it cannot name anything
stored.

### Comparison

Comparison is exact on every database. `Drill` and `drill`, or `é` written as one character and
as `e` with a combining accent, are different codes and different channel names.

### Search

Search (`search` on the asset list, the map, the exports, the PDFs and reports) is plain words or
a [query](#queries). Plain words are found, as one phrase, anywhere in:

- an asset's name;
- its codes;
- the name of a place it is in, at any depth. "shelf a" finds what is on Shelf A, and what is in
  the boxes on it;
- the values of the fields its categories give it: a choice's label as well as its value, and the
  names of the people a person field names. A value kept from a category the asset has left is
  not searched;
- on the asset list, its comments ([Comments](comments.md)).

Search ignores case for every letter, not just ASCII. `%`, `_` and `\` have no special meaning.
Places and people count only as far as the requester may see them, so an asset is never found by
the name of a place, or a person, hidden from them.

After what matches as typed, plain words also find what matches a [related term](#related-terms)
they expand to: "flexible filament" finds the TPU. When neither finds anything, they find what
matches despite a typing mistake: "filamnet" finds filament. A word of five to eight letters may
have one mistake (a letter added, missing, changed, or two swapped), and a longer one two;
shorter words, and codes, match only as typed. On the asset list, `matched` says why each asset
found these ways matched, by its ID, and `suggestions` lists related terms to search for instead,
which were not searched:
`{"assets": [...], "matched": {"<id>": "TPU, narrower than Flexible filament"}, "suggestions": ["TPE"]}`.
Each is left out when empty.

A flow's [search page](flows.md#a-search-page), such as one on a kiosk, searches the same way among
the flow's categories, with its own filter, and shows its results as the asset list does.

### Related terms

The instance keeps a graph of what things are called, shaped like [W3C
SKOS](https://www.w3.org/TR/skos-reference/), so that people find things by what they are, not
only by what they're named:

- a **term** has a preferred label ("TPU"), no two terms' alike ignoring case, and other names it
  goes by ("thermoplastic polyurethane"), with a note on what it means;
- terms link as **broader** and **narrower** ("TPU" is narrower than "flexible filament"), or as
  **related** ("TPU" and "TPE").

A search for a term's label, or any of its other names, also looks for its other names and for
every name of every term narrower than it, however far down: "flexible filament" finds the TPU
and the TPE. Broader terms are not looked for (a search for "TPU" doesn't find all filament), and
related terms are only suggested. Each asset found this way says why, along the path it was
reached by: "TPU 95A, narrower than TPU, narrower than Flexible filament". Names are matched as
plain words are, and also against the names of the asset's categories. Nothing leaves the server
when searching.

Each term and link records who added it (a person, or an API token), the assistant it was added
through over MCP, if any, and the import it came in, if any. An **import** is many terms and links
added at once, from a file or by an assistant (`import_terms`), which can be reviewed, and removed
as one: removing it removes the terms and links it added, and any link to its terms. A term whose
label another has already is not added again by an import; its links are added to that one.
Links already there, or that would make a term narrower than itself, are left out.

**Search terms** (under Catalog) shows and edits the terms, with `terms.manage`. BAM! runs no
assistant of its own to fill them in: a person's own assistant, through [MCP](mcp.md) as that
person, can, under the same permission ("look through our filament categories and add the terms
people might search for"). Terms are backed up and restored with the catalog
([Backups](backups.md)).

#### Seeding from WordNet

Terms can be seeded from [WordNet](https://wordnet.princeton.edu/) 3.1, Princeton University's
dictionary of English, on **Search terms** (`POST /api/v1/terms/wordnet/seed`, with `terms.manage`;
`seed_terms_from_wordnet` over MCP):

- The database is downloaded once, the first time it is needed, from
  `https://wordnetcode.princeton.edu/wn3.1.dict.tar.gz` (16,358,468 bytes). It must have the SHA-256
  `3f7d8be8ef6ecc7167d39b10d66954ec734280b5bdcd57f7d9eafe429d11c22a`, taken from that file; anything
  else is refused. It is kept, as published, in the instance's storage
  ([Configuration](configuration.md)) under `thesauri/`, outside what a sweep removes, so later
  seeds download nothing. Nothing is fetched to search.
- An admin (`settings.manage`) can point the download at another address, such as a mirror on the
  instance's own network (`PUT /api/v1/terms/wordnet` with `{"source_url": "..."}`; empty is
  Princeton's), and anyone who manages terms can upload the file by hand
  (`PUT /api/v1/terms/wordnet/file`, the file as the body). Either way it must be the same file, by
  its SHA-256. `GET /api/v1/terms/wordnet` says where it comes from and whether it is kept yet.
- Only the nouns the instance uses are seeded: the words of the active assets' and the categories'
  names, each alone and each two side by side (WordNet joins a collocation such as
  `soldering_iron`), lowercase, made singular as WordNet's morphy does ("drills" is *drill*, "dice"
  is *die*). Words shorter than three letters, and those with digits, are left out.
- Each meaning (synset) of such a word becomes a term: its first word the preferred label, its
  other words other names ("flashlight", also "torch"), and its definition the note. A seed can take
  only each word's most used meanings (`{"senses": 3}`; 0 takes them all, which for a common word
  such as *head* is 33 of them). The page starts at three: enough for "torch" to reach the
  flashlight, its third meaning. Two meanings
  whose first word is the same are told apart by what each is a kind of, as "drill (tool)" and
  "drill (activity)", each keeping the word as another name.
- Each term is narrower than the nearest of its hypernyms (what it is a kind, or an instance, of)
  that is also seeded: "cordless drill" narrower than "drill (tool)", which is narrower than
  "tool".
- It arrives as one import, named for WordNet and its version ("WordNet 3.1"), removable as one.
  Seeding again adds only what names added since bring; with nothing new, no import is made.

The files are read as WordNet documents them: [wndb(5WN)](https://wordnet.princeton.edu/documentation/wndb5wn)
for `index.noun` and `data.noun`, and [morphy(7WN)](https://wordnet.princeton.edu/documentation/morphy7wn)
for `noun.exc` and the noun detachment rules.

WordNet's [license](https://wordnet.princeton.edu/license-and-commercial-use) allows its use and
modification without fee, provided its copyright notice and disclaimer appear with every copy,
including modifications. The copy kept in storage is the published file, which holds the notice;
**Search terms** shows it beside the seed, and `GET /api/v1/terms/wordnet` returns it:

> WordNet 3.1 Copyright 2011 by Princeton University. All rights reserved.

### Queries

A search is a query when it holds a comparison (`=`, `!=`, `~`, `!~`, `~~`, `<`, `<=`, `>`, `>=`) or
`ORDER BY` outside quotes; anything else is plain words. In the spirit of Jira's JQL:

```
category = Filament AND field.diameter >= 1.75 AND in ~ "shelf a" ORDER BY name
field.bought < -1y OR condition = problem ORDER BY field.bought DESC
assigned = me AND loan IS EMPTY
"red box" OR code.nfc = 04A23B1C
name ~~ "flexible filament" AND condition = ok
```

| Key | Is | Finds |
| --- | --- | --- |
| `name` | text | The asset's name. |
| `code`, `code.qr`, `code.micro_qr`, `code.code128`, `code.nfc` | text | Any of its codes, or its code of one type. An NFC tag's serial number is found however it is written. |
| `category` | text | A category it is in, or one above it, or one it counts in ([Pools](stock-and-lending.md#pools)): by name, by path (`"Shop > Saws"`), or by ID. |
| `in` | text | A place it is in, at any depth. `in IS EMPTY` finds what is in nothing. |
| `condition` | `ok`, `needs_maintenance`, `out_of_service`, or `problem` for either of the last two | Its condition. |
| `loan` | `open`, `overdue` | Whether it is lent out, or overdue. `loan IS EMPTY` finds what is not lent. |
| `assigned` | a person's name, or `me` | Someone its person fields name. `me` needs someone signed in. |
| `favorite` | `true`, `false` | Whether the person searching has starred it. |
| `archived` | `true`, `false` | Whether it is archived. A query naming `archived` looks among active and archived assets alike, unless the request chose one with `archived`. |
| `created`, `updated` | date | When it was added, and last changed. |
| `quantity` | number | Its stock, where it is counted. |
| `field.KEY` | the field's type | The value of the field keyed `KEY`, where its categories give it the field. A choice is matched by its value or its label; a person field like `assigned`. |

Comparisons:

- `=` and `!=` compare whole values; `~` and `!~` look for part of one. Text ignores case.
- `~~` looks for part of one too, and also through the [related terms](#related-terms) it expands
  to, and despite a typing mistake, as plain words do, saying why in `matched`. `~` stays exact.
  `NOT key ~~ value` finds the rest.
- `<`, `<=`, `>` and `>=` compare numbers and dates.
- `key IN (a, b)` and `key NOT IN (a, b)`; `key IS EMPTY` and `key IS NOT EMPTY`.
- `!=`, `!~` and `NOT IN` also find assets with no value.
- `AND` binds before `OR`; `NOT` and parentheses group. Keywords are in any case.
- A value with spaces or `( ) = ! ~ < > , " '` goes in double or single quotes, with `\` before a
  quote inside. Quoted, `me` is only a name.
- A word or a quoted phrase standing alone matches as plain words do, as typed:
  `"red box" AND condition = ok`. Write `name ~~ ...` to expand it.
- Dates are a day (`2026-03-01`, the whole day in UTC), an instant (RFC 3339), `today` (the day it
  is in the instance's [time zone](configuration.md#time-zone)), `now`, or a
  time from now: `-30d`, `+2w`, with `h` hours, `d` days, `w` weeks, `m` months and `y` years. With
  `=`, a time from now means its day.
- `ORDER BY key [ASC | DESC], ...` sorts by text, numbers, dates or the first category. Assets
  without a value come last either way. Without it, the list keeps its usual order, with what
  `~~` found other than as typed after the rest.

A query that can't be run is refused with `400` and where the mistake is:
`{"error": "...", "query_error": {"message": "no field has the key \"colour\"", "start": 0, "end": 12}}`,
counting characters as a browser does (UTF-16 code units), so a page can underline it. A report
whose query names a field that has since been deleted answers `409` when run.

Queries are matched against the assets as the requester may see them, the same way as plain
words, so they can't search by, or find out about, places or people hidden from the requester.
The Assets page's **Build a query** writes one from conditions picked from lists, and shows it.

#### Going straight to one result

In the web interface, each result in the asset list offers its **configured page** beside its
own: its scan page (`/scan/{id}`), laid out by the scan template its categories choose
([scanning](scanning.md)), to those who may scan it. A search that finds exactly one asset can
open that page straight away instead of listing it, or the asset's own page where no scan template
applies. The page it opens carries the search (`?search=`) and leads back to all the results
(`/assets?search=…&all=1`, which lists them without going straight to one again). Only a search
someone makes goes straight there: the home page's search field, a search typed in the asset list,
or a link with `search=`. Changing a filter, and archived assets, always list.

Whether it does is the instance's setting, off until an admin turns it on (`search.direct`;
`GET /api/v1/settings/search` with `assets.read`, `PUT` with `settings.manage`,
`{"direct": true}`), under **Reports**. Each person may choose otherwise on **Your account**
(`PUT /api/v1/auth/search-direct` with `{"direct": true}`, `false`, or `null` to follow the
instance's setting; `search_direct` on their user, `null` until they choose). Signed-out visitors
follow the instance's setting.

### Saved searches

A search, plain words or a query, can be kept under a name to run again (`saved_searches`, #390):
**Save as…** beside the asset list's search box saves the search the list shows, and
saved searches are listed there, under **Saved searches**, and on the home page.

- A saved search is its person's own. One **shared** is listed for everyone who can read assets
  too, and only `searches.share` shares one; saving one for oneself needs only `assets.read`.
  Only its person changes or deletes one, shared or not; it stays when they are archived.
- Names are unique among a person's own, ignoring case, up to 100 characters; a search is up to
  2000.
- A query is checked when it is saved, and one with a mistake is refused as a search is, with
  `query_error`. It is kept as typed and checked again each time it is listed or run, so one that
  no longer runs, such as one naming a field since deleted, is listed with `problem`
  (`{message, start, end}`, as `query_error`) rather than vanishing; run, it answers `400` with
  `query_error`, and the asset list underlines the part at fault.

| Route | Needs | |
| --- | --- | --- |
| `GET /api/v1/searches` | `assets.read` | The requester's own, then those shared, each by name, as `saved_searches`; signed out, those shared. Each has `id`, `name`, `search`, `shared`, `mine`, `owner` (`id`, `name`) and, when it no longer runs, `problem`. |
| `POST /api/v1/searches` | a person, and `assets.read` | Saves `{name, search, shared}`; `shared` needs `searches.share`. `409` for a name already theirs. |
| `PUT /api/v1/searches/{id}` | a person, and `assets.read` | Changes one of their own, as `POST` takes it; one already shared may stay so. Another's is `404`. |
| `DELETE /api/v1/searches/{id}` | a person, and `assets.read` | Deletes one of their own. Another's is `404`. |
| `GET /api/v1/searches/{id}/assets` | `assets.read` | Runs it, as `GET /api/v1/assets` with its `search` and any other filters given, answering `saved_search` and `assets`. |

Saved searches are backed up with the people they belong to.

## Databases

PostgreSQL databases must use the `UTF8` encoding. BAM! refuses to start on any other, including
`SQL_ASCII`.

MariaDB needs nothing set up. BAM! creates its tables in `utf8mb4` with the exact collation
`utf8mb4_nopad_bin`, whatever the database's default. It sets each connection's character set,
SQL mode (strict) and time zone (UTC) itself. Migration `008` converts tables created by earlier
versions, which took the database's default (often `latin1`, with a case-insensitive collation).

## API

| Method and route | Permission | Purpose |
|---|---|---|
| `GET /api/v1/terms` | `assets.read` | The [related terms](#related-terms), by label, as `terms`, with each one's `alt_labels`, `note` and `source` (`person`, `agent` or `import`), the `links` between them (`term_id` narrower than `other_id` for `broader`), and, with `terms.manage`, who added each and the `imports`. |
| `GET /api/v1/terms/expand?q=` | `assets.read` | What a search for `q` also looks for, as `expansion` (`label` and `why`), and the `related` terms suggested in its place. |
| `GET /api/v1/terms/{id}` | `assets.read` | One term, as `term`. |
| `POST /api/v1/terms`, `PUT /api/v1/terms/{id}` | `terms.manage` | Add a term, or change one, with `{"label", "alt_labels", "note"}`. A label another term has already answers `409` with its `term_id`. |
| `DELETE /api/v1/terms/{id}` | `terms.manage` | Remove a term, with its links. |
| `PUT`, `DELETE /api/v1/terms/{id}/links/{relation}/{other}` | `terms.manage` | Link two terms, or unlink them: `broader`, `narrower` or `related`. Linking them again changes nothing; a link that would make a term narrower than itself is refused. |
| `POST /api/v1/terms/imports` | `terms.manage` | Import terms as one, with `{"name", "terms": [{"label", "alt_labels", "note", "broader": [labels], "related": [labels]}]}`, at most 50,000. Answers `201` with `import`, counting the `terms` and `links` it added. |
| `DELETE /api/v1/terms/imports/{id}` | `terms.manage` | Remove an import: the terms and links it added, and links to its terms. |
| `POST /api/v1/categories/{id}/clone` | `categories.manage` | Duplicate a category. Optional body `{"name"}`. Answers `201` with the copy. |
| `GET /api/v1/categories/{id}/relation-types` | `assets.read` | The relation types a category suggests. |
| `PUT /api/v1/categories/{id}/relation-types` | `categories.manage` | Set them, with `{"relation_type_ids": [...]}`. |
| `DELETE /api/v1/assets/{id}` | `assets.delete` | Archive an asset and release its codes. |
| `GET /api/v1/assets?archived=true` | `assets.read` | List archived assets. |
| `GET /api/v1/assets?favorite=true` | `assets.read`, and a person | List the assets they have starred (see [Favorites](favorites.md)). |
| `POST /api/v1/assets/{id}/restore` | `assets.delete` | Restore an archived asset. Answers `skipped_codes`. |
| `GET /api/v1/assets/{id}/copy` | `assets.write` | A draft of a new asset like this one, as `copy`. |
| `GET /api/v1/assets/{id}/attachments` | `assets.read` | List its attachments in order, as `attachments`, with the instance's `limits`. |
| `POST /api/v1/assets/{id}/attachments` | `assets.write` | Attach a file, as the `file` part of a multipart form, with optional `name` and `description` parts. Answers `201` with `attachment` and `attachments`. |
| `GET /api/v1/assets/{id}/attachments/{attachment_id}` | `assets.read` | Serve one: an image shown, `?size=thumb` its thumbnail; anything else as a download. |
| `PUT /api/v1/assets/{id}/attachments/{attachment_id}` | `assets.write` | Rename or describe it, with `{"name", "description"}`, each optional. |
| `DELETE /api/v1/assets/{id}/attachments/{attachment_id}` | `assets.write` | Remove it, and its files. |
| `PUT /api/v1/assets/{id}/attachments` | `assets.write` | Order them, with `{"attachment_ids": [...]}`, naming each once. |
| `POST /api/v1/assets/{id}/attachments/copy` | `assets.write` on this asset, `assets.read` on the other | Copy another asset's attachments, with `{"from_asset_id": "..."}`. |
| `GET`, `POST`, `PUT /api/v1/categories/{id}/attachments`, and `GET`, `PUT`, `DELETE /api/v1/categories/{id}/attachments/{attachment_id}` | `assets.read` to see, `categories.manage` to change | A category's, as an asset's. |
| `GET`, `POST`, `PUT /api/v1/vendors/{id}/attachments`, and `GET`, `PUT`, `DELETE /api/v1/vendors/{id}/attachments/{attachment_id}` | Seeing the vendor to see, `vendors.manage` in its scopes to change | A vendor's, as an asset's (see [Vendors](vendors.md)). |
| `GET`, `POST`, `PUT /api/v1/contracts/{id}/attachments`, and `GET`, `PUT`, `DELETE /api/v1/contracts/{id}/attachments/{attachment_id}` | Seeing its vendor to see, `vendors.manage` in the vendor's scopes to change | A contract's, as a vendor's (see [Contracts](contracts.md)). |
| `GET`, `POST`, `PUT /api/v1/purchase-orders/{id}/attachments`, and `GET`, `PUT`, `DELETE /api/v1/purchase-orders/{id}/attachments/{attachment_id}` | Seeing its vendor to see, `vendors.manage` in the vendor's scopes to change | A purchase order's, as a contract's (see [Purchase orders](purchase-orders.md)). |
| `POST /api/v1/assets/{id}/photos` | `assets.write` | Add a photo, as the `file` part of a multipart form. |
| `GET /api/v1/assets/{id}/photos/{photo_id}` | `assets.read` | Serve a photo; `?size=thumb` serves its thumbnail. |
| `DELETE /api/v1/assets/{id}/photos/{photo_id}` | `assets.write` | Remove a photo. |
| `PUT /api/v1/assets/{id}/photos` | `assets.write` | Order the photos among the places images have, with `{"photo_ids": [...]}`, naming each once. |
| `POST /api/v1/assets/{id}/photos/copy` | `assets.write` on this asset, `assets.read` on the other | Copy another asset's photos, with `{"from_asset_id": "..."}`. |
| `PUT /api/v1/assets/{id}/condition` | `assets.report` or `assets.write` to report a problem; `assets.write` to mark `ok` | Change the condition, with `{"condition", "note"}`. |
| `GET /api/v1/assets?vendor_id={id}` | `assets.read` | The assets bought from a vendor the requester can see (see [Purchases](#purchases)). |
| `GET /api/v1/generators/{type}/next-code` | `assets.write` | Suggest the next code, as `code`; with `?like=`, the next of that code's own series, or that code when nothing has begun it. |
| `GET /api/v1/relation-types` | `assets.read` | List relation types. |
| `POST /api/v1/relation-types` | `categories.manage` | Create a relation type. |
| `PUT /api/v1/relation-types/{id}` | `categories.manage` | Change a relation type. |
| `DELETE /api/v1/relation-types/{id}` | `categories.manage` | Delete a relation type no link uses. |
| `POST /api/v1/assets/{id}/links` | `assets.write` | Link to another asset, with `{"type_id", "asset_id", "outgoing"}`. |
| `DELETE /api/v1/assets/{id}/links/{link_id}` | `assets.write` | Remove a link. |
| `GET /api/v1/assets/{id}/graph` | `assets.read` | Follow its links (see [Following links](#following-links)), as `graph`. Takes `?types=` (followed types' IDs, comma-separated; all by default), `?direction=` (`out`, `in` or `both`) and `?depth=` (1 to 10, 5 by default). |
| `GET /api/v1/assets/graph` | `assets.read` | The map of the assets the asset list's filters find, with the followed links among them, as `graph`. Takes the list's filters and `?types=`. |
| `GET /api/v1/assets/{id}/graph.svg`, `.pdf`, and `GET /api/v1/assets/graph.svg`, `.pdf` | `assets.read` | The same, drawn on a page, landscape unless `?orientation=portrait`, with `?page_size=` as other documents take it. |

The asset list (`GET /api/v1/assets`) also takes the category and search filters, and
`?condition=`.

`GET /api/v1/assets/{id}` returns, among the rest:

- `condition` and `condition_note`;
- `purchase`, its [purchase details](#purchases), as the requester may see them;
- `links`, each with the `label` read from this asset, the other asset, and whether it is
  `outgoing`;
- `location`, the chain of containers, outermost first;
- `suggested_relation_type_ids`, gathered from its categories and their ancestors.

The copy draft's `links` give each link's type, label, other asset, direction and whether it is a
location.

A `graph` has `assets`, each with `id`, `name`, `categories`, `icon`, `condition`, `archived`,
`hops`, `side` (`root`, `out` or `in`, for an asset's graph), and `layer` and `row`, where the
drawing puts it; `links`, each with `id`, `type_id`, `from` and `to`; the followed `types` it
follows; `hidden`; `loops`, each a list of asset IDs; and `truncated`, with `truncated_at` and
each asset's `cut`.

## Storage

| Table | Holds | Columns |
|---|---|---|
| `fields` | The field corpus | `id` (UUID), `field_key` (snake_case; `key` in the API), `label` (string), `validation_type` (string: `text`, `number`, `date`, `url` or `select`), `options` (JSON, nullable) |
| `categories` | The category tree | `parent_id` (another category, or `NULL` for a root), `is_consumable` (bool), `is_running_low` (bool), `color_hex` (string), `low_stock_threshold` (int, optional, for consumables) |
| `category_fields` | Which fields each category has | `category_id`, `field_id`, `is_required` |
| `asset_categories` | Which categories each asset is in | |
| `assets` | Assets | `id` (UUIDv4), `created_at`, `updated_at`, `archived_at`, `stock_quantity`, `stock_unit`, `low_stock_threshold`, `is_running_low`, `icon_name` |
| `asset_field_values` | Field values, stored as text, including values orphaned when an asset leaves a category | |
| `asset_generator_keys` | Asset codes | `asset_id` (UUID), `generator_type` (string: `"qr"`, `"micro_qr"`, `"code128"` or `"nfc"`), `assigned_code` (string, unique per `generator_type`) |
| `relation_types` | Relation types | `name`, `inverse_name`, `is_symmetric`, `is_single`, `is_location` |
| `asset_links` | Links between assets | |
| `asset_purchases` | Where each asset came from, a row for an asset with any | `asset_id`, `vendor_id` (nullable; `NULL` once the vendor is deleted), `order_date`, `received_date`, `warranty_end` (`YYYY-MM-DD`, nullable), `price_minor` (minor units, nullable), `currency` (ISO 4217, or empty), `order_number`, `invoice_attachment_id` (one of the asset's attachments, nullable; `NULL` once removed) |
| `warranty_notices` | The warranties announced, each claimed by inserting it | `asset_id`, `warranty_end`, `sent_at` |
| `contracts` | Contracts with vendors (see [Contracts](contracts.md)) | `vendor_id`, `kind`, `name`, `reference`, `start_date`, `end_date` (`YYYY-MM-DD`, nullable), `auto_renews`, `notice_days`, `cost_minor` (minor units, nullable), `currency`, `billing`, `notes` |
| `contract_assets`, `contract_categories` | What each contract covers | `contract_id`, and `asset_id` or `category_id` |
| `contract_notices` | The contract reminders recorded, each claimed by inserting it | `contract_id`, `kind` (`expiring` or `expired`), `due_date`, `sent_at` |
| `purchase_orders` | Purchase orders to vendors (see [Purchase orders](purchase-orders.md)) | `number` (unique), `vendor_id`, `state`, `currency`, `vendor_reference`, `ordered_on`, `expected_on`, `received_on` (`YYYY-MM-DD`, nullable), `deliver_to`, `notes` |
| `purchase_order_lines` | Their lines, in order | `purchase_order_id`, `position`, `category_entry_id` or `asset_entry_id` (nullable), `category_id` or `asset_id` (nullable), `part_number`, `description`, `pack_size`, `pack_unit`, `quantity`, `quantity_received`, `unit_price_minor` (minor units, nullable) |

For the `select` validation type, `options` holds the choices and an optional default:

```json
{
  "choices": [
    { "label": "Operational", "value": "operational" },
    { "label": "Needs Repair", "value": "needs_repair" },
    { "label": "Decommissioned", "value": "decommissioned" }
  ],
  "default": "operational"
}
```

`asset_generator_keys` maps compact, deterministic or custom constrained strings to an asset. The
compound key `(generator_type, assigned_code)` is unique across all active assets.

Attachments' files, photos among them, live under `storage.local_path/photos/` (see
[Configuration](configuration.md)): `photos/<id>`, and an image's thumbnail `photos/<thumb_id>`.
They are kept in `asset_attachments` and `category_attachments`, a table for each owner, so that
each goes with its owner's kind of information in backups; a vendor's will be another.

Changes to links serialize on the `asset_links` lock.

### Migrations

| Migration | Change |
|---|---|
| `008` | Converts MariaDB tables created by earlier versions to `utf8mb4` with `utf8mb4_nopad_bin`. |
| `013` | Asset condition. |
| `015` | Asset links and relation types. |
| `018` | Asset photos. |
| `067` | Attachments: `asset_attachments` and `category_attachments`; `asset_photos` become image attachments. |
| `068` | Vendors (`vendors`, `vendor_contacts`, `vendor_scopes`, `vendor_attachments`), categories' preferred vendors (`category_vendors`), and `events.vendor_id`. See [Vendors](vendors.md). |
| `069` | Comments: `asset_comments`, `category_comments`, `loan_comments` and `flow_filing_comments`, a table for each kind of thing they are on. See [Comments](comments.md). |
| `070` | Purchase details (`asset_purchases`), warranties announced (`warranty_notices`), and `purchases.read`, granted to every role that reads assets where it reads them. See [Purchases](#purchases). |
| `071` | Mentions in comments: `comment_mentions`, each person a comment has mentioned and whether they were told, and `users.mention_emails`. See [Comments](comments.md#mentions). |
| `072` | Contracts (`contracts`, `contract_categories`, `contract_assets`, `contract_attachments`), the reminders recorded (`contract_notices`), and `events.contract_id`. See [Contracts](contracts.md). |
| `075` | Categories that imply other categories (`category_implies`). See [Pools](stock-and-lending.md#pools). |
| `076` | Purchase orders (`purchase_orders`, `purchase_order_lines`, `purchase_order_attachments`), `events.purchase_order_id`, and the lock orders are numbered under. See [Purchase orders](purchase-orders.md). |
| `078` | Person fields: the `person` validation type, `asset_field_people`, whom each asset's person fields name, `users.can_sign_in`, false for a person without an account, and the `people.add` permission. See [Person fields](#person-fields). |
