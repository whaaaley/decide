# Decisions

## D-0001 · chapters/*.toml
A feature runs as one loop: update README.md and PLAN.md, log its decisions, write failing tests, implement, then commit, with a reviewer loop after each of the first four.
The docs are the contract the decisions, tests and code answer to, so they change first, and every stage a command cannot judge gets a second reader.
Drafted first as the build saga's feature chapter.
claim: set chapter.loop = docs-decisions-tests-implementation-commit
claim: require /^saga = "docs"\n\n\[\[step\]\]\nsaga = "decisions"\n\n\[\[step\]\]\nsaga = "tdd"\n\n\[\[step\]\]\nsaga = "commit"$/
by: Dustin, 2026-12-08

## D-0002 · tools.config.json
Codex is the only reviewer, and no build agent runs: the working agent builds every step itself.
A builder agent costs more context than it saves, and one reviewer kept to one session per saga keeps its verdicts consistent.
claim: require /--agent codex/
claim: forbid /agent_build/
by: Dustin, 2026-12-08

## D-0003 · chapters/*.toml
No chapter holds a build gate, so no step hands its work to a builder agent.
The working agent builds, matching D-0002.
claim: forbid /agent_build/
by: Dustin, 2026-12-08

## D-0004 · chapters/decisions.toml
A change to keys.txt or unclaimed.txt holds the saga for the user's sign-off.
An agent adding its own key or leaving a decision unclaimed is the one way left around decide check, so only the user widens either file.
claim: require /keys\.txt and unclaimed\.txt.*\n.*\ncheck = \{ gate = "user_review" \}/
by: Dustin, 2026-12-08

## D-0005 · sagas/decide.toml
decide is built through one long-lived backbone saga, grown with saga add, whose first chapters build the reusable chapter library the rest plugs into.
One backbone keeps every piece of work in one ordered, checked history, where a saga per task scatters it.
claim: set saga.backbone = decide
claim: require /^name = "decide"$/
by: Dustin, 2026-12-08

## D-0006 · chapters/commit.toml
Each piece of work lands as one commit of its docs, decisions, tests and code, made only at its commit step.
A docs, test or code commit alone records a step nobody can use apart from the others.
claim: require /together as one commit/
claim: require /git commit -o/
by: Dustin, 2026-12-08
