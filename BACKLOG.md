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
- 0.5.0 is out (2026-12-24, signed and notarized). Confirmed on the owner's Mac: in-app update signed → signed, the start-at-login line, Turn on. Still open: start at login after a reboot, and whether it survives the update to 0.5.1. Untested: the in-app update from an ad-hoc 0.4.0.
- Superseded update archives are never removed: about 14 MB in Application Support `self-extraction/` for each skipped version (T-9 report, RV-4). Small follow-up after 0.5.1: delete archives that belong to neither the running build nor the waiting update.
- Clicking Install hides the panel, so a newer download that starts then is not visible (T-9 report). Consider keeping it open.

## Concerns
<!-- Systemic issues any agent raised (complexity, fragile dependencies, effort vs value, friction), each with a
recommendation. -->
- Hutch refuses a symlinked `.hutch`, so no lane can run `bun run build` or a sync, and a sync changes the main checkout (T-1, T-6). Recommendation: give each lane a real `.hutch`.

## Ideas
<!-- Parked: don't start without the owner. -->
- Electrobun UI for the panel (T-2, `docs/research/electrobun-ui-panel.md`): about 3.5x faster first open (178 vs 632 ms median), but not adopted. Revisit when Electrobun's Go SDK binds the UI engine (`ebui_*`) and the panel's CSS gaps close. The WebKit-cold case is still unmeasured; the protocol is in `experiments/electrobun-ui/`.
