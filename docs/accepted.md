# Accepted findings

Review findings accepted instead of fixed, one line each, written by `obor review close --accept` (newest
last). Nobody reads this file at session start: look a line up when its symptom shows, and fix it then.

- (RV-5, accepted) A background update refusal or download failure shows no reason in the panel (src/go/updates.go status, src/panel/index.ts); the log has it, and a manual check or a refused Install notifies it. Unlikely; fix about 40 lines across Go, RPC and the panel.
