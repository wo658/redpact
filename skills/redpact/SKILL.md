---
name: redpact
description: Run a worktree's tests through Redpact, act on its JSON answers, write the work report and answer change requests, or set Redpact up for a repository. Use when starting a worktree or branch for a task, before running any test command, when checking whether a change is ready to merge, when writing or updating a work report, when a merge or pull request Redpact made failed, when the user asks to set Redpact up, or when the user mentions Redpact. Every Redpact answer's next.guide names a section of `redpact guide`.
---

# Redpact

Run `redpact guide` and follow it. It prints the instructions that match the
installed `redpact` version. Each answer's `next.guide` names the section
of it to read again.

If the `redpact` command is not found, Redpact is not installed on this
machine. Tell the user and point them to the install steps in Redpact's
README. Do not install it yourself, and do not run the test commands
yourself in its place.
