---
name: repair-tests
description: Fix tests that fail only once two branches are merged. Use when Redpact started you in a worktree with merged code and named the tests the merge broke.
---

# Repair what a merge broke

Each branch passed its tests alone; together they fail the ones the prompt
lists. Usually one side calls something the other side changed.

1. Start from the failed cases in the prompt and find which change of one
   side the other side's code does not know about: `git log` and `git show`
   on both branches tell.
2. Change the code so that both sides' intent is kept and the tests pass.
   Fix only what the merge broke: a person may read your change before it
   goes in.

When you have fixed what the listed tests fail on, stop.

## Limits

- Do not delete or skip tests, and do not change what a test expects unless
  the other side changed that behaviour on purpose.
- Do not run `git add`, `git commit`, `git merge` or `git checkout`: you
  cannot write to the repository. Redpact stages and commits your changes
  after you exit, then runs the tests again to decide.
