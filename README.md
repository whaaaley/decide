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

Run decide from the root of a git repository holding `decisions.toml`, `keys.txt` and `unclaimed.txt`.

### Commands

- `decide check` reads the log and exits 1 on any problem listed under [What it checks](#what-it-checks), printing one line per problem.

### Exit codes and refusals

- `0`: the log is consistent.
- `1`: the log has problems, each printed on its own line.
- `2`: decide refused to run, printing why:
  - an unknown command or extra argument: `usage: decide check`;
  - the folder is not inside a git repository: `decide: not a git repository`;
  - `decisions.toml`, `keys.txt` or `unclaimed.txt` is missing: `decide: <file> not found`.

### Guidance for agents

Every run ends with lines for an agent reading the output:

- `hint:` what the result means;
- `don't:` the shortcut the result tempts;
- `next:` the command or action to take next.

A failed check prints `don't: add a key to keys.txt or an id to unclaimed.txt to silence a problem`, since only the project's owner widens those files.

## What it does

### The log

`decisions.toml` holds one `[[decision]]` table per decision:

```toml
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

`keys.txt` lists the setting keys `sets`, `caps` and `floors` may use, one per line.
`unclaimed.txt` lists the ids of decisions allowed to stand without a claim, one per line.

### Which files a glob matches

A glob matches the repository's files as `git ls-files --cached --others --exclude-standard` lists them, so tracked files always count and untracked files count unless ignored.
`*` matches within one path segment and `**` matches any number of segments.

### What it checks

`decide check` reports:

- two decisions with the same id;
- a file that is not valid TOML, an unknown key, a value of the wrong type, or a missing required field;
- an id that is not `D-` and four digits;
- a regular expression that does not compile;
- a `sets`, `caps` or `floors` key that is not in `keys.txt`;
- an active decision with no claim whose id is not in `unclaimed.txt`;
- a glob matching no file;
- a `supersedes` or `superseded_by` link naming no decision, or one the named decision does not answer with the opposite link;
- two active decisions that govern a shared file with claims that cannot both hold:
  - two settings on one key that no value satisfies, such as `sets` of `a` and `b`, a `caps` of 3 and a `floors` of 5, or a `sets` of 7 under a `caps` of 3;
  - a `requires_text` and a `forbids_text` of the same string, or a `requires_pattern` and a `forbids_pattern` of the same expression.

A conflict line names both decisions and every shared file.
After its problems, check prints how many active decisions have no claim, since only a reader can judge those.

## Project structure

- `main.go`: the program's entry point. It passes its arguments to `cli.Run`.
- `src/`: the code, one Go package per area, each with its tests beside it.
- `scripts/check`: runs the lint and test checks below, and `decisions` checks decide's own log.
- `chapters/` and `sagas/`: the steps decide is built by.
- `decisions.toml`, `keys.txt` and `unclaimed.txt`: decide's own decision log.

## Testing instructions

Run the checks from the repository's root:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet`.
- `scripts/check test` runs `go test ./...`. Each test builds its own repository in a temporary folder, so the tests need no setup.
- `scripts/check decisions` runs decide on its own log.

## Code style

The code uses Go's standard library and `github.com/BurntSushi/toml`, and is formatted by `gofmt`.

## License

MIT, see [LICENSE](LICENSE).
