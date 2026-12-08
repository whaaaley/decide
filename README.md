# decide

decide keeps a project's decision log checkable: it refuses a log that contradicts itself or names files that no longer exist.

## Background

A long decision log is read whole and judged by eye.
An agent adding a decision greps for related ones, misses some, and nothing notices when two decisions contradict each other or one goes stale.
decide gives each decision the files it governs and claims a command can check, so a contradiction fails a check instead of waiting for a reader.

## Install

```sh
go install github.com/whaaaley/decide@latest
```

## Usage

Run decide from the folder holding `decisions.toml`, which holds all of decide's configuration as well as the log.

### Commands

- `decide check` reads the log and exits 1 on any problem listed under [What it checks](#what-it-checks), printing one line per problem.

### Exit codes and refusals

- `0`: the log is consistent.
- `1`: the log has problems, each printed on its own line.
- `2`: decide refused to run, printing why:
  - an unknown command or extra argument: `usage: decide check`;
  - `decisions.toml` is missing: `decide: decisions.toml not found`.

### Guidance for agents

Every run ends with lines for an agent reading the output:

- `hint:` what the result means;
- `next:` the command or action to take next.

decide names only what to do, never a shortcut to avoid, so a failed check's `next:` says to fix each problem it printed.

## What it does

### The log

`decisions.toml` opens with three lists, then holds one `[[decision]]` table per decision:

```toml
keys = ["code.layout", "code.file_lines"]
unclaimed = []
ignore = ["build/**"]

[[decision]]
id = "D-0058"
title = "Split the code by area"
files = ["src/**"]
decided_by = "Dustin"
date = 2026-12-04
supersedes = "D-0007"
sets = { "code.layout" = "split-by-area" }
caps = { "code.file_lines" = 400 }
forbids_text = ["panic("]
body = """
Any amount of free text: the decision, why, and what it rejected.
"""
```

- `id` is `D-` and four digits, unique in the log.
- `title` names the decision in a few words.
- `files` lists the globs of the files it governs, at least one.
- `decided_by` names who decided, a person or an agent, and `date` is a TOML date.
- `supersedes` and `superseded_by` name another decision's id; a decision with `superseded_by` is inactive.
- `body` is free text of any length, which decide never reads.
- The claims, each a list or table a decision may hold any of:
  - `requires_text`: some governed file contains each string;
  - `forbids_text`: no governed file contains any of them;
  - `requires_pattern` and `forbids_pattern`: the same for regular expressions, each matched against a whole file, where `^` and `$` match at every line boundary;
  - `sets`: a table of setting keys to the value the decision fixes;
  - `caps` and `floors`: a table of setting keys to the number the setting may be at most or at least.

Any other key, a value of the wrong type, or a missing `id`, `title`, `files`, `decided_by` or `date` is a problem check reports with its line.

`keys` lists the setting keys `sets`, `caps` and `floors` may use.
`unclaimed` lists the ids of decisions allowed to stand without a claim.
`ignore` lists globs of files no decision governs.
All three are required arrays of strings, and they come before the first `[[decision]]`, as TOML requires of top-level keys.
Any other top-level key is a problem.

### Which files a glob matches

A glob matches the files under the folder holding `decisions.toml`, at any depth, as paths relative to that folder.
A file matching any glob in the top-level `ignore` list never counts, so a project lists `.git/**` there to leave out its git folder.
decide needs no version control.
`*` matches within one path segment and `**` matches any number of segments.

### What it checks

`decide check` reports:

- two decisions with the same id;
- a file that is not valid TOML, an unknown key, a value of the wrong type, or a missing required field;
- an id that is not `D-` and four digits;
- a regular expression that does not compile;
- a `sets`, `caps` or `floors` key that is not in `keys`;
- an active decision with no claim whose id is not in `unclaimed`;
- a glob matching no file;
- a `supersedes` or `superseded_by` link naming no decision, or one the named decision does not answer with the opposite link;
- two active decisions that govern a shared file with claims that cannot both hold:
  - two settings on one key that no value satisfies, such as `sets` of `a` and `b`, a `caps` of 3 and a `floors` of 5, or a `sets` of 7 under a `caps` of 3;
  - a `requires_text` and a `forbids_text` of the same string, or a `requires_pattern` and a `forbids_pattern` of the same expression.

A conflict line names both decisions and every shared file.
After its problems, check prints how many active decisions have no claim, since only a reader can judge those.

## Prior art

Decision records are an old idea, and decide adds only the checking.
Each tool below shaped a part of its design.

### Decision record tools

- [adr-tools](https://github.com/npryce/adr-tools) writes each architecture decision record as a markdown file and links a new record to one it supersedes. decide keeps that supersede link, and checks that both records name each other.
- [log4brains](https://github.com/thomvaill/log4brains) creates records and publishes them as a website. [MADR](https://github.com/adr/madr) is a markdown template for one record. Neither checks a record against another record or against code.
- [mcp-adr-analysis-server](https://github.com/tosin2013/mcp-adr-analysis-server) has a language model judge decisions against code and against each other. decide instead has each decision state claims a command checks, so the same log and files always give the same result: a file that breaks a claim fails the check, and two decisions whose claims cannot both hold fail `decide check`.

### Pattern checkers

- [dependency-cruiser](https://github.com/sverweij/dependency-cruiser) writes each rule as a pair of path patterns with a kind such as forbidden. A decision's `files` globs and its `requires` and `forbids` claims follow the same shape: where the rule applies, then what must or must not appear.
- [ast-grep](https://ast-grep.github.io/) and [Semgrep](https://semgrep.dev/) match code by its syntax tree. decide matches plain text and regular expressions instead, which works on any file type, and leaves syntax-aware rules to those tools.
- [oxlint](https://oxc.rs/docs/guide/usage/linter.html) overrides apply a rule only to the files a glob matches, the same scoping a decision's `files` gives.

### Formats and manifests

- [TOML](https://toml.io/) holds the log, for its multi-line strings, its dates and numbers, and parsers that refuse a malformed file.
- [pre-commit](https://pre-commit.com/) hooks are declared by `id`, `name` and `entry` in a manifest another project references. decide is meant to be run the same way, as a command any harness calls, with no knowledge of the harness.
- [GitHub Actions](https://docs.github.com/en/actions/reference/workflows-and-actions/metadata-syntax) declares an action's `name`, inputs and how it runs in an `action.yml` that a workflow references with `uses:`. decide needs no such manifest, since a harness calls it as a plain command, but follows the same idea of a tool that plugs into a runner it knows nothing about.
- `gofmt -l` lists files that differ from the one accepted form and exits without changing them. `decide check` reports problems the same way and never rewrites the log.

## Project structure

- `main.go`: the program's entry point. It passes its arguments to `cli.Run`.
- `src/`: the code, one Go package per area, each with its tests beside it.
- `scripts/check`: runs the lint and test checks below, and `decisions` checks decide's own log.
- `chapters/` and `sagas/`: the steps decide is built by.
- `decisions.toml`: decide's own decision log.

## Testing instructions

Run the checks from the repository's root:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet`.
- `scripts/check test` runs `go test ./...`. Each test builds its own repository in a temporary folder, so the tests need no setup.
- `scripts/check decisions` runs decide on its own log.

## Code style

The code uses Go's standard library and `github.com/BurntSushi/toml`, and is formatted by `gofmt`.

## License

MIT, see [LICENSE](LICENSE).
