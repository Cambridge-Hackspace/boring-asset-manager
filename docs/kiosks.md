# Kiosks

A **kiosk** is a machine left in the space for people to walk up to: a keyboard, a barcode scanner
that types, and a terminal. `bam kiosk` runs [flows](flows.md) there. It needs no browser, and draws
on anything that shows text: a console, an emulator, or a serial terminal on a bench.

It knows nothing of any workflow. It lists the flows it may run, asks what each step asks, and
shows what was done. What a kiosk is for is decided by the flows made for it, and by the roles its
machine was given ([Machines](machines.md#the-kiosk-job)).

```
bam join https://bam.example.org ABCD-EFGH-JKMN-PQRS
bam kiosk
```

## Who it runs as

- **The paired machine,** from its pairing file ([Machines](machines.md#the-pairing-file)), where
  that machine holds the kiosk job. History names it: "kiosk “wood-shop”, via flow “Leave
  something”".
- **Or a person,** with their own API token: `bam kiosk --token-env BAM_TOKEN https://bam.example.org`
  reads the token from the variable named, as `bam mcp` does, and runs flows as them. This is for
  trying flows from a desk.

Before it draws anything it asks BAM! who it is. A machine not yet given the kiosk job, and a token
that is no person's, are told so and the command ends. A server that is not answering is waited
for on the screen, so a kiosk may start before BAM! does.

BAM!'s certificate is checked against the system's roots. For one issued by a private authority,
name that authority's certificate in `SSL_CERT_FILE`.

## The home screen

```
BAM!                                                                   wood-shop
--------------------------------------------------------------------------------
Scan something, or type a number and press Enter.

   1  Collect it
   2  Leave something: Leave something here, with your name on it.

> 
```

- **One line takes what is typed or scanned.** A scanner that types, and ends with Enter, needs
  nothing set up.
- **The flows it may run** are numbered, each with its line of instructions. Typing a flow's number
  starts it.
- **Anything else is looked up** as a code ([Scanning](scanning.md)). A scanned address of an
  asset's page or scan page, on this server, is that asset, so labels that carry an address work
  as those that carry a code do.
- **What is found is shown:** its name, its categories, where it is, its condition when something
  is wrong, its codes and its fields. Under it are the flows that start from it, numbered, as BAM!
  lists them ([Flows](flows.md#starting-from-an-asset)): no flow is offered that BAM! did not
  list. From there the next thing can be scanned without going back.
- **What is not found says so,** and nothing is changed.

Two kinds of flow are listed without a number, saying why: one that only searches, whose page is
for a browser, and one that requires a photo.

## Running a flow

Each step is a screen. Its heading has the flow's name and how far along the run is ("step 2 of
3").

| Step | At a kiosk |
| :--- | :--- |
| Choose category | The categories, numbered. |
| Form | One question at a time, with its help and its default in brackets; Enter alone keeps the default. A choice is typed as its number; yes or no as `y` or `n`; people by name, several with commas between. Each answer is held to what its question takes before the next is asked. A photo question that is not required is left out. |
| Find, Link | Scan it; or type a number from the list; or, where the step may search, type some of its name, which narrows the list. A Link takes `+` and a name to file something new, where it may, and Enter when done. |
| Create, where it asks | Scan where it was put. |
| Confirm | What will happen; Enter goes on. |
| Done | What was done; Enter, or being left alone, returns to the home screen. |

- **A refusal is shown as BAM! gave it,** marked `!`, and the run stays on its step, to try again.
- **Esc and then Enter, or Ctrl-C, gives the run up.** A terminal read a line at a time sees Esc
  only once Enter follows it.
- **Left alone** for `--idle` (a minute, unless set), a run under way is given up and the home
  screen returns, cleared, for the next person.
- **BAM! not answering** is said, and asked again every few seconds. An answer BAM! may not have
  had is sent again once it answers: an answer given twice does its step once
  ([Flows](flows.md#what-a-run-does)).

## The screen

One color, no mouse, and only what the terminal says it can do.

- **It fills the terminal.** The flow's name and how far along the run is are in a bar across the
  top. The page is set in a column in the middle, at most 96 characters wide, so a wide screen has
  margins rather than long lines. What is asked is always on the third row from the bottom, with
  the cursor after it, and a line of help is on the last row: BAM!'s address at the home screen,
  and how to give a run up while one is under way.
- **Its size is the terminal's own,** asked before each page, so a terminal that changes size is
  filled again from the next page. Where the terminal does not say, `$COLUMNS` and `$LINES` do, and
  where they do not, it is 80 by 24.
- **For a bigger kiosk, use a bigger font.** A terminal's letters are the size its font makes them.
  On a console at a panel's own resolution a 16 by 32 font makes about 85 columns by 24 rows, which
  reads from a step back (on FreeBSD, `vidcontrol -f` on the kiosk's terminal).
- **A terminal that cannot be filled is drawn a line at a time,** as every terminal was at
  first: the heading over a rule, the page, and the question on the last line. That is a
  terminal under 40 columns or 12 rows, or one that `tput clear` does not clear with an ANSI
  sequence for its `$TERM`, such as a teletype, a `dumb` terminal or many serial ones; where it
  clears with nothing at all, a screen's worth of blank lines does. `--plain` draws any terminal so.
- **A page that does not fit** is cut above its question, saying how many lines are not shown.
- **Text that is not ASCII** is shown as it is where the locale is UTF-8. Elsewhere letters are
  written without their marks, quotes and dashes plainly, and anything else as `?`.

## Running it as a service

```
bam kiosk --exit=false --idle 90s
```

- `--exit=false` leaves no way out of the kiosk from its keyboard: Ctrl-C at the home screen does
  nothing, and only stopping the service ends it. Without it, Ctrl-C at the home screen leaves.
- `--state <file>` names the pairing file, as `$BAM_MACHINE_STATE` does.
- `--plain` draws a line at a time on a terminal that would otherwise be filled
  ([The screen](#the-screen)).

`packaging/linux/bam-kiosk.service` runs it on the first console, in place of a login prompt.
`packaging/freebsd/bam-kiosk.ttys.example` shows the same for FreeBSD, for a console or a serial
terminal: a `gettytab` entry whose login program runs `bam kiosk`, and the line in `/etc/ttys` that
uses it. Neither has been run on hardware by a test: they are starting points, and say so.
