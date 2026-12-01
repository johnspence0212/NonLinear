# NonLinear

A local issue tracker for Cursor. JSON on disk, a Streamable HTTP MCP server, and a sparse UI.

Built so [Matt Pocock’s `/wayfinder`](https://github.com/mattpocock/skills/blob/main/skills/engineering/wayfinder/SKILL.md) can chart maps and decision tickets without GitHub, Linear, or markdown files in your repo. Agents are the primary user. You can type.

Deleting the data directory deletes the issues. That is expected.

## Why there is no Node

The server is a **single Go binary**. Work Node versions do not matter. If you can run a file (or Docker), you can run NonLinear.

## Run

```bash
go run ./cmd/nonlinear
```

Or build once and copy the binary wherever you need it:

```bash
go build -o nonlinear ./cmd/nonlinear
./nonlinear
```

Cross-compile without a local Go toolchain on the destination machine:

```bash
make dist
# dist/nonlinear-linux-amd64
# dist/nonlinear-darwin-arm64
# dist/nonlinear-windows-amd64.exe
```

Docker:

```bash
docker compose up --build
```

Then open the **app window** (not a browser tab):

```bash
./nonlinear -open
```

That starts the server and launches Chrome/Chromium/Edge in `--app` mode: its own window, no tabs. Same thing as installing the PWA (Chrome → ⊙ / Install nonlinear). After install, nonlinear lives in the dock like any other app.

Or visit [http://127.0.0.1:3333](http://127.0.0.1:3333) once and use Install.

| Flag / env | Default | Meaning |
| --- | --- | --- |
| `-addr` / `ADDR` / `PORT` | `:3333` | Listen address (`PORT` becomes `:<port>`) |
| `-data` / `DATA_DIR` | `./data` | Directory for `db.json` |
| `-token` / `NL_TOKEN` | empty | Optional bearer token for `/api` and `/mcp` |
| `-open` / `NL_OPEN=1` | off | Dedicated Chromium app window |

## Cursor MCP

Keep NonLinear running, then add to `~/.cursor/mcp.json` (global, all workspaces) or `.cursor/mcp.json` in a repo:

```json
{
  "mcpServers": {
    "nonlinear": {
      "url": "http://localhost:3333/mcp"
    }
  }
}
```

If `NL_TOKEN` is set, send it as `Authorization: Bearer …` in the MCP config `headers`.

## Wayfinder

Copy [`templates/issue-tracker.md`](templates/issue-tracker.md) to `docs/agents/issue-tracker.md` in the repo you are wayfinding. Point `AGENTS.md` / `CLAUDE.md` at it:

```markdown
## Agent skills

### Issue tracker

Issues live in local NonLinear over MCP. See `docs/agents/issue-tracker.md`.
```

Wayfinder operations on this tracker:

| Move | MCP tool |
| --- | --- |
| Create map | `create_issue` labels `wayfinder:map` |
| Create child ticket | `create_issue` with `parentId` |
| Wire blocking | `set_blocked_by` |
| Next frontier ticket | `list_frontier` (`next` is the one to claim) |
| Claim | `claim_issue` |
| Resolve | `resolve_issue`, then `update_issue` on the map |
| Export a map | `export_map` |
| Export a project | `export_project` |
| Import a map | `import_map` |
| Add a map to a Project | `create_issue` with `projectId` and labels `wayfinder:map` |
| Optional map-to-map edge | `set_linked_maps` (does not group; map UI does not show it) |

The map UI shows children as a tree: `*` frontier, `.` blocked, `@` claimed, `x` closed. Blocked tickets list what they wait on. Opening a ticket shows **blocked by** (and **blocks**) as clickable rows.

## Project lifecycle

A **Project** (`P-{id}`) is the parent of Decision Maps → Spec → Tickets, plus bugs and a **manual tests** zone. Manual tests are markdown UI walkthroughs (`T-{n}`), not TDD or code. NonLinear stores them, sequences them with blocked-by, and hands them to a human or an AI; it does not execute the steps. Sibling maps belong to the Project; optional `linkedMaps` edges do not group them. Creating a map does not create a Project — pass `projectId` or use `move_to_project`. Stage is derived from those artifacts; tags stay classification-only. Tests do not affect stage or the wayfinding frontier. Existing `db.json` files load unchanged (`schemaVersion` missing/`0`). The first save writes `schemaVersion: 1`. Maps still open at `#/map/{id}`. Project view is `#/project/{id}`. Specs and Tickets are `#/spec/{id}` and `#/plan/{id}`.

| Move | MCP tool |
| --- | --- |
| List / get / create / update project | `list_projects`, `get_project`, `create_project`, `update_project` |
| Project status (compact JSON) | `get_project_status` (`project: "P-8"`) |
| Export a project (AI/human review JSON) | `export_project` (`project: "P-8"`) |
| List / add bugs (`B-N`) | `list_bugs`, `create_bug` (`project: "P-8"`, `title` or `titles`, optional `priority`) |
| List / add / run manual tests (`T-N`) | `list_tests`, `create_test`, `run_test`, `run_all_tests` (`project: "P-8"`). Markdown UI scripts, not code tests. NonLinear stores and sequences them; it does not execute the steps. |
| Add a Decision Map to a Project | `create_issue` with `projectId` and labels `wayfinder:map` |
| Move issues onto another project | `move_to_project` (`id` + descendants, or `fromProjectId` for the whole project) |
| Delete a project | `delete_project` (cascades to maps, specs, plans, tickets) |
| Map ready for spec | `ready_for_spec` |
| Create spec (empty to-spec skeleton; does not run `/to-spec`) | `create_spec` |
| Make the spec in one step (ready + draft spec) | `advance_to_spec` |
| Approve spec | `approve_spec` |
| Create tickets (does not run `/to-tickets`; parent each ticket to the Tickets id) | `create_plan` |
| Make Tickets in one step (spec if needed + approve + draft Tickets) | `advance_to_plan` |
| Start / deliver plan | `activate_plan`, `deliver_plan` |
| Route is clear | `clear_route` |

## MCP tools

`list_issues`, `get_issue`, `create_issue`, `update_issue`, `add_comment`, `update_comment`, `set_blocked_by`, `set_linked_maps`, `list_frontier`, `claim_issue`, `resolve_issue`, `delete_issue` (map + all children), `export_map`, `import_map`, `list_labels`, `create_label`, `add_label`, `list_projects`, `get_project`, `get_project_status`, `export_project`, `create_project`, `update_project`, `move_to_project`, `delete_project`, `list_bugs`, `create_bug`, `list_tests`, `create_test`, `run_test`, `run_all_tests`, `ready_for_spec`, `create_spec`, `advance_to_spec`, `approve_spec`, `create_plan`, `advance_to_plan`, `activate_plan`, `deliver_plan`, `clear_route`, `wipe_db` (`confirm: true`).

`get_project_status` is the big-picture read. In Cursor, “Give me the status of P-8” should call it with `project: "P-8"` (also accepts `id` or `query` / title). It returns `kind: nonlinear.project-status` — derived stage, destination, progress counts (including tests), map/spec/plan/bug/test summaries without bodies, frontier/claimed/blocked tickets, `next`, and `nextAction`. Tests are listed separately and are not mixed into `frontier` / `next` / `nextAction`. Same JSON is `GET /api/projects/{id}/status` or `GET /api/projects/status?query=P-8`. Use `get_project` when you need full artifact bodies. Use `export_project` (`project: "P-8"`) when you want a single JSON file of the whole Project — status plus every map/spec/plan/bug/test/ticket body and comment, tickets nested under their parent — to hand to a person or an AI. Same JSON is `GET /api/projects/{id}/export` or `GET /api/projects/export?project=P-8` (a `.nlproject.json` download).

When the user says “run test X” or “run all tests”, call `run_test` (`test: "T-3"`) or `run_all_tests` (`project: "P-8"`). `run_test` claims a ready test and returns its markdown body; a blocked test errors. `run_all_tests` returns the open suite in dependency order without claiming. After a run, comment the result and `resolve_issue` (or leave open if it failed).

`GET /api/health` returns `{ ok, version, data, issues, workspace }` so a later client can detect an update. The UI footer and **settings** show the same version. The footer also shows the repo in play (a Project's `repo`, or the directory NonLinear was started in). Wipe the database from settings (two clicks). Delete a map from the map view; children go with it. Delete a Project from the project view (two clicks); every issue on it goes with it. Move a Project's issues onto another Project from the project right rail. Edit on a map, spec, tickets list, ticket, or bug picks tags from a catalog dropdown. Export a map from the map view; import a `.nlmap.json` from settings. Export a Project from the project view as `.nlproject.json`.

## Views

Left nav is **home** and **projects**. A **Project** is the parent of Decision Maps → Spec → Tickets, plus bugs and a manual tests list. Maps still open at `#/map/12`. Add another map from the project view (or `create_issue` with `projectId`); sibling maps live on the Project. Optional `linkedMaps` edges do not appear on the map and do not group anything.

| View | Shows |
| --- | --- |
| `home` | Now strip (**claimed** / **frontier** / **waiting**) plus an activity log. Each list shows 5 rows with **next** to page (wraps). Today counts and labels sit in the right rail |
| `projects` | Every Project (identifier `P-{id}`, derived stage, destination). Compose creates a Project. Open `#/project/{id}` |
| `#/tag/{label}` | Every issue with that tag: maps, specs, tickets. Header search jumps here when the query is an exact catalog tag (`wayfinder:grilling` or `#wayfinder:grilling`) |
| `#/search/{q}` | Substring match on identifier, title, body, and labels. Split into maps + tickets-by-map boxes |
| `#/project/{id}` | Project destination, optional repo, derived stage, Decision Maps / Spec / Tickets rows, then **bugs** (`B-N`, no blockers) and **manual tests** (`T-N`, blocked-by visible). Compose a map, bug, or test from a centered card. **Export** downloads a `.nlproject.json` review dump. **Move to** another project lives in the right rail |
| `#/spec/{id}` | Spec body, approve / to tickets (creates this spec's Tickets list, then `/to-tickets`) |
| `#/plan/{id}` | Tickets body plus ticket list / compose / blockers. Implementation tickets are children of this list |
| `settings` | Version, data path, Cursor CLI model dropdown (`agent models`) and the default repo NonLinear was started in, import a map file, wipe the database |

Click a `#tag` in the right rail, on a row, or on an issue chip to filter (`#/tag/wayfinder:grilling`). Click it again or **clear** to drop the filter. Type that catalog tag in the header search (`/`) to land on the same view. New maps composed on the `#wayfinder:map` tag view get the tag. MCP `create_label` adds a tag to the catalog so it shows in the rail before any issue uses it; `add_label` puts a tag on an issue.

Export a map from the map view (map + tickets + comments + in-map blockers) as a `.nlmap.json` file. Import that file from **settings** — ids are remapped so it lands as a new map, even on the same tracker. Export a Project from the project view as a `.nlproject.json` file — the whole project, nested, for a reviewer or an AI. That dump is not importable.

The header search (`/`) matches identifier, title, body, and labels. An exact catalog tag (with or without `#`) opens the tag view so maps and tickets with that tag come back.

## Keyboard (UI)

`j` / `k` move, `Enter` open, `Esc` close compose or go back, `r` refresh, `/` focus search.
