# 0002: Use detached Git worktrees for real checkout isolation

**Accepted for Milestone 2.** The built-in demo still uses its own fixture. The new `workspace` commands are a separate local feature and do not enable live agents.

A detached worktree starts at the source's committed HEAD without copying staged, unstaged, or untracked source changes. The source and workspace share a Git object store and worktree metadata, but have different files and indexes. Starting dirty is allowed; its changes are deliberately outside the workspace. The temporary parent stores the original commit and Git common directory so later diffs can include changes the user committed inside the workspace.

Diff collection seeds a temporary index from the workspace's current HEAD and marks non-ignored new paths intent-to-add. Git diffs the working copy against the original base with that temporary index, then Heimdall discards only the temporary index directory. This includes new and deleted files without staging changes in the real workspace index. Worktrees are retained for inspection. Remove them explicitly with Git after saving any work you want to keep.

A worktree is editing isolation, not a security sandbox. These commands are for repositories you trust. They disable hooks, filesystem monitors, external diff drivers and lazy network fetches. Repositories with active Git filters are rejected rather than running filter executables. They do not execute project commands or contact a model.
