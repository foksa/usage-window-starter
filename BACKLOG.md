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

## Concerns
<!-- Systemic issues any agent raised (complexity, fragile dependencies, effort vs value, friction), each with a
recommendation. -->

## Ideas
<!-- Parked: don't start without the owner. -->
- Electrobun UI for the panel (T-2, `docs/research/electrobun-ui-panel.md`): about 3.5x faster first open (178 vs 632 ms median), but not adopted. Revisit when Electrobun's Go SDK binds the UI engine (`ebui_*`) and the panel's CSS gaps close. The WebKit-cold case is still unmeasured; the protocol is in `experiments/electrobun-ui/`.
