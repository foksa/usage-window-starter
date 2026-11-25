# Role: triage (bug monitor) — usage-window-starter specifics

Role text: `templates/agents/triage.md` in the obor kit, read in place (the session start names its path). This file
holds only what differs in this project.

## This project
<!-- fill in with the user: -->
- Pane / agent: `usag-triage` in the main checkout (`obor setup role triage`), model ref `agents.roles.triage`;
  `OBOR_ROLE=triage` (its name, session and inbox are derived like every role's; git reads only, no MCP tools).
- Lead agent (every bug goes to it): <!-- the project's lead agent -->

- Test command for a single file: <!-- e.g. `make test T=<file>` -->
- Environment fields to record per bug: <!-- e.g. device, browser/OS, build, server version -->
- How to run the app for a repro, and ports not to use: <!-- fill in -->
