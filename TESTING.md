# How BAM! is tested

BAM! follows the [Portfolio of Oracles](https://blog.axonibyte.com/a-portfolio-of-oracles) approach to testing. This page states the principles every change is held to. [docs/testing.md](docs/testing.md) covers the practice: the tiers, the suites, and how to run them locally or through reaper.

## A portfolio, not a pyramid

- **Each test earns its place by a defect no cheaper test can see.** A test that only repeats what a test below it already proves is one to delete, not one to keep for the count.
- **Decide what to write by the failure it would catch.** Don't decide by a coverage target. Name the defect first, then write the test that catches it.

## Every fix ships with a test

- **A bug fix comes with a test that fails before the fix and passes after it.**
- **Where a change truly can't be tested on its own, say so** in the commit message and the pull request. Examples are removing dead code, bumping a version, or changing a comment. Don't invent a test that only asserts a constant.

## See every new assertion fail

- **Mutation-check each new assertion.** Break the code it covers, confirm the test fails, then restore the code.
- **A test never observed failing has an unmeasured value.** This step is what catches an assertion that matches a fixture, a comment, or its own re-export rather than the code.
- **Self-test the oracle.** If you add a check, an invariant or a watchdog, feed it the output a broken system would produce, and confirm it complains. An oracle that never fires looks exactly like a passing suite.

## Never weaken a test to get past a failure

- **None of these are fixes:**
  - skipping or excluding a test;
  - loosening an assertion;
  - matching less text;
  - adding a sleep;
  - catching and swallowing an error;
  - narrowing a suite.
- **Each one is a decision about what BAM! permanently stops noticing.**
- **If a test is genuinely wrong, fix it in its own change**, and say why in the pull request.
- **Every narrowing needs a stated reason**, and the reason must cover exactly what it narrows. Report it in the pull request, not only in a code comment.

## Two oracles for claims that matter

- **Assert an important claim from both sides.** For example, prove that the client made no request, and separately prove that nothing arrived at the server.
- **Neither assertion is enough alone.** That is the point of having both.

## Assert absence, and allow time to pass

- **Give "nothing happens" tests time.** When a test claims that something does not happen, let enough time pass for it to have happened.
- **Check the precondition first.** Assert the thing that would leak before the success signal. A failure then reads as "it made this call", not as a missing signal several steps downstream.
- **Make sure a negative check can fail.** A check that some text is absent must use text the page could actually show. After a translation or rewording, an outdated negative check passes forever.

## Determinism and replay

- **Seed anything random, and print the seed.** Accept it back through the environment. `BAM_FUZZ_SEED` is the example to follow.
- **Keep values that must vary between runs out of the seeded stream**, so that a replay reproduces the sequence exactly.
- **A fuzzer you can't replay is one you can't act on.**

## Test against the source, not a copy of it

- **A check derived from the structure it checks will always agree with itself.** So where a test needs a mapping the code also has, duplicate the mapping in the test on purpose. The duplication is the check.
- **Leave the thing being checked out of the corpus being searched.**

## Name what a test does not prove

- **If a test's name claims more than the test shows, say so in the test.** For example, a walk through a flow that touches nothing proves the flow is passive, not that it is contained. Point to the test that carries the stronger claim.

## Match the effort to the change

- **Run every suite your change could plausibly affect.** A comment doesn't need the browser battery. A schema change needs every database.
- **Say in the pull request which suites you ran, which you skipped, and why.**
- **A failure that also happens on an unchanged checkout is not yours to fix in the same change.** Show that it reproduces there, and name it in the pull request.
