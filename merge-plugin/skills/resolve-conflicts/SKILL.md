---
name: resolve-conflicts
description: Resolve the conflicts of a merge Redpact stopped on. Use when Redpact started you in a worktree with a merge in progress and named the files that conflict.
---

# Resolve a merge's conflicts

Edit the files the prompt lists so that both sides' intent is kept. A person
may read your resolution before it goes in, so make the smallest change that
does it.

1. Read both sides before you edit: `git show :2:<path>` is what is merged
   into, `git show :3:<path>` what is being merged, and `git show :1:<path>`
   their common ancestor. `git log` on either side says why a line changed.
2. Combine them. Keep code that only one side changed as that side has it,
   and do not tidy, rename or reformat anything along the way.
3. When a file was deleted on one side and changed on the other, keep the
   file with the change unless the deletion is clearly what both sides need.
4. Check that no conflict marker (`<<<<<<<`, `=======`, `>>>>>>>`) is left.

When every listed file is resolved, stop.

## Limits

Redpact checks these after you exit and refuses the whole merge otherwise.

- Change only the files the prompt lists.
- Leave no conflict marker behind.
- Do not run `git add`, `git commit`, `git merge` or `git checkout`: you
  cannot write to the repository. Redpact stages and commits the files after
  you exit, then runs the project's tests on them.
