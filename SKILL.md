---
name: decide
description: "Keeps a project's decision log in decisions.toml checkable through the decide CLI: logs each decision with the files it governs and the claims a command can check, and runs decide check until the log holds no contradiction or stale entry. Use when logging, changing or superseding a decision, running or reading decide check, or setting up decisions.toml."
---

Run every decide command from the folder holding `decisions.toml`, as `decide check`
decide reads `decisions.toml` from the working directory, so another directory reads another log or none

Read [README.md](README.md) for the log's fields and every problem check reports before writing a decision
The README states the schema decide refuses anything outside of

Log each decision the work makes as a new `[[decision]]` table, with the next unused id, a `title`, its `files` globs, `decided_by`, `date`, a `body` saying what was decided, why and what it rejected, and at least one claim
A decision with no claim is judged only by a reader, so check refuses a new one that does not list it in `unclaimed`

Write each claim as the decision itself, a rule `{ key, op, value }` or a claim `{ op, value }` that holds exactly when the decision is followed
A claim that holds whatever the code does passes every check while the decision is broken

Split a choice that differs by path into two decisions, using `except` to leave files out, rather than one decision with mixed rules
Every rule in a decision applies to every file it governs, so a mixed decision conflicts with itself

Name the agent in `decided_by` for a decision the agent made, never the user
A decision the user did not make waits on the user's sign-off, so crediting it to the user skips that sign-off

Change a decision by adding one that supersedes it, setting `supersedes` on the new one and `superseded_by` on the old
check refuses a link only one side states, and an edited decision loses the record of what it replaced

Leave `[keys]` and `unclaimed` for the user to widen, showing the user each key, scope or id a decision needs added
An agent adding its own key or unclaimed id is the one way around check

Follow the `next:` line decide prints after every run, reading its `hint:` first
The pair names what the result means and the one step it calls for

Run `decide check` until it exits 0, fixing each problem it prints
Exit 1 lists every contradiction, stale glob, malformed field and unknown key still in the log, and exit 2 means decide refused to read it at all

Wait for the user when decide refuses with `waits on the user` or `changed outside decide`, reporting the request id it names
Only the user settles a request, and decide refuses every run until they do

Never run `decide decide`, or read a file under decide's state folder or a `.key` in its request folder, unless the user directs it
A decision the agent settles itself is the hand edit the seal exists to catch

Run `scripts/check structure` after adding, moving or renaming a file in decide's own repository
konsistent.json states the layout's conventions, so a file a convention covers fails the check while it breaks that convention
