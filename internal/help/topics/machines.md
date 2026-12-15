# Machines

A **machine** is a computer in the space that does a job for BAM, such as one beside a label printer. It is paired with BAM once, and then given its jobs. A machine with no job is paired and can do nothing.

**Machines**, under Admin, lists each one: whether it is paired, when it was last heard from, the jobs it has, its version, and the address it last connected from.

**Add machine** names a machine and gives a code that pairs it once, within the hour, with the command to run on the machine: `bam join` followed by BAM's address and the code. The machine makes its own key there, which never leaves it, and is given a credential of its own. BAM keeps only what it needs to recognize that credential, never the credential itself. The pairing is kept in one file on the machine, which every `bam` command there reads.

**Jobs** are given apart from pairing, as the machine is added or later, and taken away apart from revoking it:

- **Relay** lets BAM reach printers and devices on the machine's own network ([Relays](/help/relays)). **Give the relay job** to a machine already paired and it becomes a relay without pairing again; **Take the relay job away** and it stops at once, and stays paired. The relay job needs `[auth] secret_key` in BAM's configuration.

- **Kiosk** lets the machine run [flows](/help/flows) as itself, for whoever walks up to it: a terminal by the wood shop door, where anyone leaves a board with their name on it. **Give the kiosk job** and choose its roles, each in every scope or only some: they decide what the kiosk may do, so give it only what its flows need. History then names the kiosk, by the machine's name. Giving the job, and changing its roles, takes someone who may make API tokens, signed in; **Take the kiosk job away** stops it at once, and it stays paired. On the machine, `bam kiosk` then lists those flows on its terminal, to run with a keyboard and a scanner. Nobody signs in at a kiosk, so a step that lends something to whoever runs the flow is refused there.

**New code** pairs a machine again, as after its disk was replaced. What it holds works until the new code is used.

**Revoke** ends every job a machine has, at once: its credential stops working. A machine that was a relay keeps its name until its last certificate expires; any other is removed, and its name is free. A machine that never paired is simply removed.

A relay added under **Relays** is a machine with the relay job, and is listed here too. `bam relay join` still pairs one.
