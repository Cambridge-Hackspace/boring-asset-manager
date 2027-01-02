# Contributing to BAM!

Thank you for helping. This page covers the terms for contributions, how to get a change accepted, and what we ask of translations and tool-assisted work.

## The terms

BAM! is published by Axonibyte Innovations, LLC under the [PolyForm Shield License 1.0.0](LICENSE). Anyone may use, change and share it for any purpose except building a product that competes with it. The name and logo are trademarks ([TRADEMARKS.md](TRADEMARKS.md)).

Before we can merge your first pull request, you need to sign the [Contributor License Agreement](CLA.md). The agreement has three main points:

- **You keep the copyright** in what you contribute. You give Axonibyte a license to use it, including under other licenses in the future.
- **You confirm that the work is yours to contribute.** If you contribute as part of your job, your employer also signs the [Corporate Addendum](CLA.md#corporate-addendum).
- **You stay responsible for anything a tool wrote for you**, and you say in the pull request that a tool was used.

On your first pull request, the CLA Assistant bot posts a link. Follow it, sign in with GitHub and select "I agree". You sign once for each version of the agreement.

## Before you start

- **Open an issue first for anything larger than a fix.** Agreeing on the shape first saves you rework. This matters especially for new features, changes across many files, and translations.
- **Keep a pull request to one purpose.** A refactor, a fix and a feature are three pull requests.
- **Write in American English** in code, comments, docs and commit messages: *color*, *behavior*, *labeled*.

## Making the change

- **Test the way BAM! tests.** Read [TESTING.md](TESTING.md) before writing tests. It covers the [Portfolio of Oracles](https://blog.axonibyte.com/a-portfolio-of-oracles) approach we hold every change to. In short:
  - every fix comes with a test that would have caught it;
  - every new assertion is seen to fail against broken code;
  - no test is weakened to make it pass.
- **Run the suites** that your change could affect. [docs/testing.md](docs/testing.md) describes them:
  - Go: `go test ./...`
  - Web: `tools/web/build.sh check` (this runs `svelte-check` and Vitest)
  - Browser tests: the Playwright battery, for changes to what the interface shows or does.
- **Say in the pull request which suites you ran and which you skipped**, and why.
- **Follow the existing code.** Match its structure, naming and comments. Don't add a dependency without asking in the issue first.

## Translations

We would love BAM! in more languages. BAM! doesn't have a language layer yet, so a translation can't land on its own. Please don't replace the English strings in place. English stays the source, and each language will be a separate catalog chosen per user or browser.

If you want to translate:

1. **Open an issue first**, so the language layer can be designed with you.
2. **Agree on a glossary** of BAM!'s core terms before translating. Examples are asset, category, scope, role, flow, kiosk, relay, label, template and print queue. Use one word for each term everywhere. Never use one word for two terms, such as *archive* and *file*.
3. **Leave syntax alone.** Search keywords (`today`, `me`), import column names, API values and anything the server parses stay in English. So do names people typed.
4. **Translate tests along with the UI.** A test that checks English text is *absent* must check the translated text instead. Otherwise it can never fail.

## Tools and AI

You may use tools, including AI models, to write code, tests or translations. The rules are the same as ours:

- **Commits are for responsibility.** A commit's author is the person who answers for it. Don't add trailers that credit a tool or model, such as `Co-Authored-By: <model>`, `Generated-By`, or a link to a tool's session. If your tool adds one by default, turn it off. We will ask you to remove any that appear.
- **Disclose in the pull request.** If a tool helped, end the pull request description with this line:

  ```
  :robot: AI-assisted engineering
  ```

  You may also say which tools you used and what for. For example: "Chinese strings drafted with an AI model, then reviewed by me."
- **Review everything the tool produced before you submit.** You are responsible for it as if you had written it yourself ([CLA.md, Section 7](CLA.md#7-tools-including-ai)). A large generated change that nobody has read costs more to review than it saves.

## Reporting a security problem

Please don't open a public issue for a vulnerability. Email info@axonibyte.com with what you found and how to reproduce it.
