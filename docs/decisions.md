# Decisions

<!-- Owner decisions on record, newest first: "- (owner|lead YYYY-MM-DD) **decision** and why". The lead writes
here when the owner answers a pending question (BACKLOG.md "Owner decisions pending"). -->

## Decisions on record
- (owner 2026-12-24) **The updater installs only updates signed by the same developer** (T-10): same Team ID as the running app, read at run time. A copy without a Team ID (a local build) skips the check.
- (trial default 2026-12-24) **Only a higher version counts as an update, and Install looks for a newer one first** (T-9), after the owner found a waiting 0.4.0 blocking 0.5.0.
- (owner 2026-12-24) **0.5.0 shows one panel line, "Start at login is off", with Turn on and dismiss (T-7), no notification.** macOS dropped the registration when the app went from ad-hoc to Developer ID signed (seen on the owner's Mac), and 0.4.0 never stored the choice, so the app cannot restore it.
- (owner 2026-12-24) **Only the owner signs, notarizes and releases.** `rules.deny_commands` stops agents from `codesign --sign`, `notarytool submit|store-credentials` and the release script. The Apple API key and settings live in `~/.config/usage-window-starter/`, outside the repo. A guard against mistakes, not a lock: agents run as the same user.
- (owner 2026-12-24) **No notification when a 5h session starts** (T-5). Failures, a damaged config and updates still notify.
- (owner 2026-11-25) **Models: hard opus:high, medium and simple deepseek (opencode) then sonnet as backup, integrator sonnet, reviewer terra:xhigh, lead opus:high; 2 lanes.** Confirmed at the first lead session.
- (owner 2026-11-25) **Merge check is `bun run typecheck && sh scripts/go.sh test ./...`, with `.hutch` linked into lanes.** go.mod's `replace electrobun => ./.hutch/devkit/go-sdk` points at a gitignored dir, so the first nightly failed `[setup failed]` in its worktree.
