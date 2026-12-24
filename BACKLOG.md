# Backlog

<!-- The lead's working file, prose only. The lead appends; nothing else writes. Accepted review findings are not here:
`obor review close --accept` writes them to docs/accepted.md.
Running and waiting tasks come from `obor status`; a task that waits for others is `obor dispatch T-xx --after T-yy`.
Finished items leave this file (history: git log, task specs, reviews). Owner decisions go to docs/decisions.md. -->

## Handoff
<!-- Who holds the lead seat (agent/pane), the date, current state in 2–3 lines, then numbered next steps. Rewrite at
every handoff (`obor restart <you> --handoff`, whose next session starts with `/obor:lead handoff` and continues from
these next steps) or before the lead's quota runs out. -->

## Owner decisions pending
<!-- Questions only the owner can answer, one line each with the lead's recommendation. Move the answer to
docs/decisions.md and delete the line. -->

## Open
<!-- Work not dispatched yet, reminders, things waiting on someone (deferred work, review batches due). Delete when
done. -->
- First signed release: the owner tries `bun run release --no-publish` (Gatekeeper via a browser download, a check, a notification, start at login across the ad-hoc → signed switch), then bump the version (0.5.0 with T-5 and T-6) and release. After it: test the in-app update from ad-hoc 0.4.0, and fix the outdated comment at `src/go/loginitem.go:33-35`.
- Start at login is lost in the ad-hoc → signed switch: seen on the owner's Mac 2026-12-24 (`login-item status`: not found on the signed build). 0.4.0 never stored the choice, so the new version cannot tell who had it on; a silent loss means the app stops starting after a reboot. Proposed for 0.5.0, waiting for the owner: a one-time line in the panel with a Turn on button. At least: a line in the release notes.

## Concerns
<!-- Systemic issues any agent raised (complexity, fragile dependencies, effort vs value, friction), each with a
recommendation. -->
- The updater installs what the manifest points to without checking a signature or checksum (`src/go/updater/updater.go:297-357`, T-6). Recommendation: once releases are signed, a small task that requires our Developer ID before installing.
- Hutch refuses a symlinked `.hutch`, so no lane can run `bun run build` or a sync, and a sync changes the main checkout (T-1, T-6). Recommendation: give each lane a real `.hutch`.

## Ideas
<!-- Parked: don't start without the owner. -->
- Electrobun UI for the panel (T-2, `docs/research/electrobun-ui-panel.md`): about 3.5x faster first open (178 vs 632 ms median), but not adopted. Revisit when Electrobun's Go SDK binds the UI engine (`ebui_*`) and the panel's CSS gaps close. The WebKit-cold case is still unmeasured; the protocol is in `experiments/electrobun-ui/`.
