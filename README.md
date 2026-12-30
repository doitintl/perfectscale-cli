# Perfectscale CLI

`pscli` is a small Go CLI for querying Perfectscale's public API with a UI-generated service token.

It is optimized for fast terminal exploration and agent-friendly output, with:

- stored local auth profiles
- sensible production defaults
- table, JSON, and JSONL output
- workload filtering, sorting, aggregation, and CSV export
- GitHub Actions builds for macOS, Windows, and Linux
- Homebrew install via `brew install doitintl/tap/pscli`
- Scoop install on Windows via `scoop bucket add pscli ... && scoop install pscli`
- `.deb`/`.rpm` packages for direct install on Linux
- `pscli skill <agent>` to install the Perfectscale coding-agent skill

## What It Supports

This CLI is intentionally public-API only. Command groups: `auth`,
`clusters`, `namespaces`, `workloads`, `nodegroups`, `unevictable`,
`automation`, `alerts`, `realized-savings`, `open`, plus `update`, `skill`, and `commands` — see their dedicated sections
below for subcommands and flags.

## Authentication

The CLI uses Perfectscale public API service tokens from the Perfectscale UI.

To generate one:

1. Open `app.perfectscale.io`
2. Click the user circle in the bottom left
3. Open `Org Settings`
4. Open `API Tokens`
5. Click `Generate Token`
6. Assign a `Read Only` role
7. Copy the `client_id` and `client_secret`

If you run `pscli auth` without saved credentials, the CLI prints the same setup guide plus a ready-to-copy login example.

Then log in:

```bash
pscli auth login
```

Or pass the credentials directly:

```bash
pscli auth login --client-id 'YOUR_CLIENT_ID' --client-secret 'YOUR_CLIENT_SECRET'
```

The CLI validates the token by calling the public auth endpoint and saves the profile locally.

## Defaults

The CLI is designed so common usage does not require flags.

Default profile:

```text
default
```

Default output:

```text
table
```

Default public API base URL:

```text
https://api.app.perfectscale.io/public/v1
```

If you do not export any environment variables and do not pass any global flags, the CLI will talk to production.

## Environment Variables

Global flags can be set through environment variables:

- `PERFECTSCALE_PROFILE`
- `PERFECTSCALE_OUTPUT`
- `PERFECTSCALE_DEBUG`
- `PERFECTSCALE_PUBLIC_API_URL`

Examples:

```bash
export PERFECTSCALE_PROFILE='dev-public'
export PERFECTSCALE_PUBLIC_API_URL='https://api.dev.perfectscale.click/public/v1'
export PERFECTSCALE_OUTPUT='jsonl'
```

## Machine-Readable Output

`-o json`/`-o jsonl` (or `PERFECTSCALE_OUTPUT=json`/`jsonl`) are explicit,
deliberate choices — there's no auto-detection of "an agent is driving this."
Agents and humans alike get exactly what they ask for: pass `-o` (or set
`PERFECTSCALE_OUTPUT`) explicitly for machine-readable output, and leave it
unset for the default `table`.

`-o json` is a single, pretty-printed document — meant to be read.
`-o jsonl` is a compact stream, one object per line — meant to be parsed
(`jq -c` per line, `jq -s` to collect). A command whose result isn't
list-shaped falls back to a single compact JSON document under `-o jsonl`,
matching jsonl's own convention.

On failure, the error is printed as a JSON object on stderr instead of the
usual plain-text message, following the same pretty-vs-compact split:

```json
{
  "error": {
    "code": "RESOURCE_NOT_FOUND",
    "message": "cluster \"prod-a\" not found",
    "retryable": false,
    "hint": "check the name/ID, or run the resource's `list` command to see what's available.",
    "request_id": "6a993ed529ef3441362e89911d67f328"
  }
}
```

`code` is a stable machine-readable string; `retryable` says whether
retrying the same request might succeed (true for rate limits and 5xx
responses); `hint` is a short human-readable suggestion for what to do next.
`request_id` is the API's `X-Request-Id` for that call, present only for
errors that came from an actual HTTP response (a client-side "not found"
derived from a list you already have, for example, has none) — worth
including if you need to escalate to Perfectscale support. The process exit
code is also mapped to the error category — `2` for a usage/flag mistake
(including an unrecognized command or subcommand), `10`/`11` for an
authentication/authorization failure, `20` for "not found", `21` for a
conflict, `30` for a rejected request, `40`/`41`/`50` for server/network/
rate-limit failures, `1` otherwise — always, not just when output is json/
jsonl, so a shell script can branch on `$?` without parsing any output at
all. In table mode, `hint` and `request_id` (when present) print as extra
lines under the error message instead of JSON fields.

## Local Credential Storage

Profiles are stored under the OS config directory.

On macOS, the default profile path is usually:

```text
~/Library/Application Support/perfectscale-cli/profiles/default.json
```

Storage behavior:

- profile directory permissions: `0700`
- profile file permissions: `0600`
- `auth logout` deletes the selected local profile

## Installation

### Homebrew (macOS and Linux)

```bash
brew install doitintl/tap/pscli
```

To upgrade to the latest release:

```bash
brew upgrade pscli
```

### Scoop (Windows)

```powershell
scoop bucket add pscli https://github.com/doitintl/perfectscale-cli
scoop install pscli
```

To upgrade to the latest release:

```powershell
scoop update pscli
```

### deb/rpm (Linux)

Download the package for your architecture from
[Releases](https://github.com/doitintl/perfectscale-cli/releases/latest) and
install it directly:

```bash
sudo dpkg -i pscli_<version>_linux_amd64.deb   # Debian/Ubuntu
sudo rpm -Uvh pscli_<version>_linux_amd64.rpm  # Fedora/RHEL
```

> This is a direct package install, not a hosted apt/yum repository — there's
> no `apt install pscli` or `add-apt-repository` step.

### From a release archive

Download the archive for your platform from
[Releases](https://github.com/doitintl/perfectscale-cli/releases/latest) and
extract the `pscli` binary onto your `PATH`.

## Build And Run

Requirements:

- Go 1.24+

Run directly:

```bash
go run . clusters list
```

Build locally:

```bash
make build
./dist/pscli clusters list
```

Or build the binary directly:

```bash
go build -o pscli .
./pscli clusters list
```

Regenerate the local public API client:

```bash
make openapi
```

Run tests:

```bash
go test ./...
```

## Global Options And Short Flags

`--profile`/`-p`, `--output`/`-o`, `--debug`/`-d`, and `--public-api-url`/`-u`
work at the top level and on leaf commands. Output modes: `table` (default,
human-friendly), `json` (one document), `jsonl` (one object per line, for
list commands and automation):

```bash
pscli -o jsonl workloads list -c prod-a -s waste -r desc -T 10
```

Short options are consistent across commands:

- `-p` profile, `-o` output, `-u` public API URL, `-d` debug
- `-c` cluster, `-w` period window, `-n` namespace
- `-m` workload name, `-t` workload type
- `-s` sort, `-r` order, `-T` top, `-B` bottom
- `-C` min-cost, `-W` min-waste, `-V` workload view
- `-i` id or client-id, `-k` client-secret or label key (depends on command)
- `-f` export format, `-F` export file
- `-S` min-severity, `-v` label value, `-g` node group name

## Quick Start

```bash
pscli auth login
pscli auth status
pscli clusters list
```

See the dedicated sections below for each command group's full flags and
examples.

## Workload Filtering

`workloads list` supports client-side filtering and ranking with:

- `--cluster`, `-c`
- `--period`, `-w`
- `--namespace`, `-n`
- `--name`, `-m`
- `--type`, `-t`
- `--min-cost`, `-C`
- `--min-waste`, `-W`
- `--sort`, `-s`
- `--order`, `-r`
- `--top`, `-T`
- `--bottom`, `-B`
- `--view`, `-V`

Important:

- the public workloads API is fixed to `30d` today
- the CLI enforces `--period 30d`
- non-cluster filters are applied client-side after the workload list is fetched

Examples:

```bash
pscli workloads list -c prod-a -n kube-system -s waste -r desc
pscli workloads list -c prod-a -m api -t Deployment -C 25 -W 10
pscli workloads list -c prod-a -s cost -r desc -T 20
```

## Workload Views

`workloads list` supports view presets through `--view` or `-V`.

Available views:

- `default`
  - cost, waste, namespace, type, and max-indicator overview
- `capacity`
  - replica counts and current vs recommended request totals
- `usage`
  - summed container usage percentiles
- `policy`
  - optimization policy, resilience, mute, and automation state
- `risk`
  - risk severity, risk counts, and waste counts
- `all`
  - the broadest enriched workload view

Special behavior:

- if `--view all` is used without explicitly setting `--output`, the CLI switches to `jsonl`
- this makes the full enriched workload objects easier to consume in pipelines and by agents

Examples:

```bash
pscli workloads list -c prod-a -V default
pscli workloads list -c prod-a -V capacity
pscli workloads list -c prod-a -V usage
pscli workloads list -c prod-a -V policy
pscli workloads list -c prod-a -V risk
pscli workloads list -c prod-a -V all
pscli -o json workloads list -c prod-a -V all
```

## Workload Aggregations

Cluster summary:

```bash
pscli workloads summary -c prod-a
```

Group by namespace:

```bash
pscli workloads group-by namespace -c prod-a -s waste -r desc -T 10
```

Group by workload type:

```bash
pscli workloads group-by type -c prod-a -s workloads -r desc
```

Group by optimization policy:

```bash
pscli workloads group-by optimization-policy -c prod-a -s waste -r desc
```

Group by risk severity:

```bash
pscli workloads group-by risk-severity -c prod-a -s workloads -r desc
```

Group by label value:

```bash
pscli workloads group-by label -c prod-a -k team -s waste -r desc
```

## Detailed Workload Commands

Show one workload:

```bash
pscli workloads show -c prod-a -i workload-123
pscli workloads show -c prod-a -m api -n backend
```

Export CSV:

```bash
pscli workloads export -c prod-a -F workloads.csv
pscli workloads export -c prod-a -n kube-system -s waste -r desc -T 25
```

List risky workloads:

```bash
pscli workloads risky -c prod-a -S 2 -s severity -r desc -T 10
```

Explore workload labels:

```bash
pscli workloads labels -c prod-a
pscli workloads labels -c prod-a -k app -s waste -r desc -T 20
pscli workloads labels -c prod-a -v production
```

List muted workloads:

```bash
pscli workloads muted -c prod-a -s expires -r asc
```

## Cluster Commands

List clusters:

```bash
pscli clusters list
```

Get cluster details:

```bash
pscli clusters get -c prod-a
```

Show carbon emission metrics:

```bash
pscli clusters emission -c prod-a -s value -r desc
```

## Namespace Commands

Namespaces are derived from workloads.

Examples:

```bash
pscli namespaces list -c prod-a
pscli namespaces list -c prod-a -s workloads -r desc
pscli namespaces list -c prod-a -n kube -T 5
```

## Node Group Commands

`nodegroups list` and `nodegroups get` wrap the public InfraFit node-groups
endpoint: node count/pod count, cost and idle breakdown, CPU/memory/GPU
utilization percentiles, and instance-type or Karpenter recommendations per
node group.

Examples:

```bash
pscli nodegroups list -c prod-a
pscli nodegroups list -c prod-a --autoscaler-type karpenter --has-recommendations
pscli nodegroups list -c prod-a --all -o jsonl
pscli nodegroups list -c prod-a -V gpu
pscli nodegroups get -c prod-a -g clickhouse
```

Notes:

- `-V`/`--view`: `default` (cost, CPU/memory, recommendation summary) or
  `gpu` (GPU architecture/utilization; `-` in GPU columns for non-GPU
  groups). `-o json`/`-o jsonl` always include the full payload regardless
  of view.
- `--autoscaler-type`, `--has-recommendations`, `--include-muted` are
  server-side filters.
- `recommendations` is a discriminated union (`standard` or `karpenter`).
  `nodegroups list` table output shows a summary (type, count, top instance
  type — the latter only populated for `standard`); `nodegroups get` table
  output additionally lists each recommended change (Karpenter: recommended
  value + rationale; standard: instance type + cost/savings). Use
  `-o json`/`-o jsonl` for the full payload, including the current value and
  Karpenter's raw `current_config`/`recommended_config` diff.
- `-o json` wraps the list as `{"node_groups": [...], "pagination": {...}}`;
  `-o jsonl` emits one node group per line with no cursor.
- `--page-size` is 1–500 (default 50). `--page-token` consumes the cursor
  from `pagination.next` (wire field: `meta.pagination.next`).
- `--all` auto-paginates until no next cursor remains, capped by
  `--page-cap` (default 50), always requesting page size 500 regardless of
  `--page-size` since the backend recomputes the full set each request.

## Unevictable Pod Commands

`unevictable list`, `report`, `show`, and `muted` wrap the public
unevictable-pods endpoints: pods that autoscalers can't evict, why, and what
it's costing. All four are served from the latest pre-computed snapshot for
the cluster — there's no request-time recompute.

Examples:

```bash
pscli unevictable list -c prod-a
pscli unevictable list -c prod-a -n payments --reason pod_disruption_budget
pscli unevictable list -c prod-a --ex-namespace kube-system --ex-reason pod_disruption_budget
pscli unevictable report -c prod-a -C 5 -s blockedCostHourly -r desc
pscli unevictable show -c prod-a -i a1b2c3d4
pscli unevictable muted -c prod-a
```

Notes:

- `list`/`report` show one row per pod with reason codes concatenated (e.g.
  `pod_disruption_budget,node_selector`); `report` also carries `node` and
  `priority`. `show` returns full single-pod detail — remediation (fix
  summary, risk, confidence, current/recommended spec, unified diff) and
  sibling pod names — not populated by `list`/`report`.
- `-n`, `--reason`, `-g`, `-C`/`--min-blocked-cost` are server-side filters
  (AND-combined). `--reason` only works on `list` — `report`'s filter schema
  doesn't accept it.
- `--ex-namespace`, `--ex-reason`, `--ex-node-group` are client-side excludes
  (repeatable or comma-separated, exact match) on both `list` and `report`.
  `--reason` and `--ex-reason` are validated against the known reason codes.
  Excludes run after the fetch, so a page can come back shorter than
  `--page-size` and `summary` stays unfiltered; use `--all` for complete
  results.
- `--mute` controls muted-finding visibility: `exclude` (default), `include`,
  or `only`.
- `-s`/`--sort` only accepts `blockedCostHourly`, the only server-side sort
  key today.
- `muted` is read-only — mute/dismissal rules can only be managed via the
  web app or the user API. Rules created before namespace/workload name
  were recorded have one or both fields blank; every output mode resolves
  them by matching against the cluster's current workloads, filling each
  missing field independently. Still-unresolved fields (e.g. the workload
  was since deleted, or the id now matches more than one current workload)
  leave `namespace`/`workload_name` blank in json/jsonl. In table mode the
  WORKLOAD column shows the raw id, and the NAMESPACE column shows the
  real namespace if it's known or, only when it isn't, a "(workload
  deleted)" or "(ambiguous match)" note.
- A 202 (snapshot processing) or 422 (processing failed) response surfaces
  as a distinct error, not a generic HTTP failure.
- Pagination flags (`--page-size`, `--page-token`, `--all`, `--page-cap`)
  match `nodegroups list`. Snapshot metadata (time, algorithm version,
  summary counts) appears in the table footer and top-level `-o json`
  fields, but not in `--all` mode (it spans multiple snapshot reads).

## Automation Commands

`automation audit-logs` lists the actions Perfectscale's pod automation took in your
clusters. The endpoint is cursor-paginated and returns events from the last 30
days.

Examples:

```bash
pscli automation audit-logs
pscli automation audit-logs -c prod-a -c prod-b
pscli automation audit-logs -c prod-a -n kube-system -n default
pscli automation audit-logs --from 2026-04-01T00:00:00Z --to 2026-04-15T00:00:00Z
pscli automation audit-logs --since 24h
pscli automation audit-logs --all -o jsonl
pscli automation audit-logs --page-size 200 --after BASE64CURSOR
```

Notes:

- `--cluster` (`-c`) and `--namespace` (`-n`) are repeatable. Cluster values
  may be UID or name.
- `--from` and `--to` accept RFC3339 (UTC). `--since` accepts a relative
  duration (`24h`, `7d`, `30m`) and is shorthand for `--from now-since`.
- `--page-size` is 1–5000 (default 1000).
- `--after` / `--before` consume cursor tokens from a previous response's
  `pagination.next` / `pagination.prev`.
- `--all` auto-paginates forward until the server reports `has_next=false`,
  capped by `--page-cap` (default 50) as a safety net.
- `--execution` filters client-side to one of `regular-eviction`,
  `inplace-resize`, or `cleanup`.

HPA, Karpenter and bin packing automation each have their own audit log, also
covering the last 30 days, newest first:

- `automation hpa-audit-logs` — changes applied to HorizontalPodAutoscalers and
  KEDA ScaledObjects (min replicas, CPU and memory triggers). Failed attempts are
  not returned.
- `automation karpenter-audit-logs` — Karpenter node group changes, successful
  and failed.
- `automation binpacking-audit-logs` — finished node drains, successful and
  failed. Drains still running are not returned.

```bash
pscli automation hpa-audit-logs -c prod-a -n payments
pscli automation karpenter-audit-logs -c prod-a -g default -o json
pscli automation binpacking-audit-logs --since 24h --all -o jsonl
```

Notes:

- `--cluster` (`-c`, name or UID) is a repeatable server-side filter on all
  three. `hpa-audit-logs` also takes `--namespace` (`-n`); the other two take
  `--node-group` (`-g`). Each filter accepts up to 50 values.
- `--from`, `--to` and `--since` work as in `audit-logs`.
- `--page-size` is 1–5000 (default 1000) for HPA, 1–100 (default 100) for
  Karpenter and 1–1000 (default 1000) for bin packing.
- `--page-token` consumes `pagination.next` from a previous response; there is no
  `--after`/`--before`. `--all` follows cursors, capped by `--page-cap` (default
  50); when the cap is hit, the entries fetched so far are printed and the
  command fails.
- The Karpenter table shows only the number of changed fields and removed nodes;
  use `-o json` for the before/after values and node prices.
- In the bin packing log `price` and `idle_cost` are USD per hour, while
  `realized_savings` is USD per month.

## Alerts Commands

`alerts list|summary|facets|rules list|rules show` read Perfectscale alerts and
alert rules (read-only; acknowledging and rule changes are not available through
the public API).

Examples:

```bash
pscli alerts summary
pscli alerts list
pscli alerts list --status active --severity high
pscli alerts list -c prod-a -n payments --alert-type resilience
pscli alerts list --unacknowledged -s last_seen -r desc
pscli alerts list --ex-namespace kube-system --all -o jsonl
pscli alerts facets -c prod-a
pscli alerts rules list
pscli alerts rules show 3f0c2d1e-8a4b-4c6e-9d57-0a1b2c3d4e5f
```

`alerts list` prints a table with the cluster name, alert type, status, severity,
indicator, workload, who acknowledged it, and when it was last seen. `alerts
summary` prints the active count per alert type. `alerts facets` lists the values
available for each filter. `alerts rules list` and `alerts rules show <rule-id>`
cover the alert (budget) rules.

Notes:

- Filters are repeatable and server-side: `--cluster` (`-c`, name or UID),
  `--namespace` (`-n`), `--workload` (`-m`), `--type` (`-t`), `--status`
  (`active|inactive|resolved`), `--severity` (`high|medium|low`), `--alert-type`
  (`resilience|cost|waste`), `--indicator`, `--acknowledged` / `--unacknowledged`.
- `--ex-namespace`, `--ex-status`, `--ex-severity`, `--ex-alert-type` exclude
  values. A field cannot be both filtered and excluded.
- `--sort` (`-s`) takes a server field such as `created_at`, `last_seen`,
  `alert_severity_level` or `status`; `--order` (`-r`) is `asc` or `desc` and
  requires `--sort`. The server default is `created_at` descending.
- `--page-size` is 1–1000 (default 100). `--page-token` consumes
  `pagination.next` from a previous response. `--all` follows cursors, capped by
  `--page-cap` (default 50).
- Resilience alerts are limited to those last seen in the past 30 days; cost and
  waste alerts are not time-bounded. `alerts summary` counts active alerts only.
- `-o jsonl` prints one alert per line and drops the pagination cursor; pair it
  with `--all`.
- `alerts rules show` takes the rule id as its argument; put flags such as
  `-o json` before the id. Cost and waste alerts carry their rule id as
  `alert_config_id`; resilience alerts have no rule (an all-zero id).
- `alerts rules show -o table` prints the target count only; use `-o json` to see
  the targets and notification profiles. Both outputs include the profile ids
  (`notification_profile_ids` in the table, `notification_profiles_with_id` in JSON)
  and the rule's `correlation_id`. Every alert carries its `workload_id`.

## Realized Savings Commands

`realized-savings summary|clusters|namespaces|workloads` show how much
Perfectscale's automation saved over a date range: the same numbers as the
Realized Savings pages in the UI. Only automated savings are counted.

Examples:

```bash
pscli realized-savings summary
pscli realized-savings summary --from 2026-10-01 --to 2026-11-01
pscli realized-savings summary -c prod-a -o json
pscli realized-savings clusters -s totalCost -r desc
pscli realized-savings clusters --all -o jsonl
pscli realized-savings namespaces -c prod-a
pscli realized-savings workloads -c prod-a -n payments
pscli realized-savings summary -c prod-a -n payments
pscli realized-savings summary -c prod-a -n payments -i payments-deployment-api
```

Notes:

- `--from` is inclusive and `--to` is exclusive, both `YYYY-MM-DD` in UTC, so
  October is `--from 2026-10-01 --to 2026-11-01`. Without them the range is
  the last 30 days, today included.
- `--from` can go back to the 1st of the month 13 months ago. Data older than
  6 months is kept per calendar month, so such a range must start on a 1st and
  end on a 1st or in the current month; otherwise the API answers 422
  `partial_month_range` and its detail names the range to send instead.
- `summary` scope: no flags is the whole tenant, deleted clusters included;
  `-c` a cluster; `-c -n` a namespace; `-c -n -i` one workload, where `-i` is
  the `id` column of `workloads`. `-n` needs `-c`, and `-i` needs both.
- `clusters` lists deleted clusters too, named by their UID. `namespaces`
  needs `-c`; `workloads` needs `-c` and `-n`.
- The tables sort server-side with `-s`, default `realizedSavings`, and `-r`
  `asc` or `desc` (default). Keys: `clusters` takes `name`, `totalCost`,
  `realizedSavings`, `realizedSavingsPct`, `pricingSource`,
  `cpuCoreHoursSaved`, `memoryGbHoursSaved`; `namespaces` takes `namespace`
  instead of `name` and has no `pricingSource`; `workloads` takes `name` and
  `type` instead of `pricingSource`.
- `--page-size` is 1–500 (default 50); `--page-token` takes `pagination.next`
  from a previous response; `--all` auto-paginates, capped by `--page-cap`.
- Money fields are USD. `memory_gb_hours_saved` uses GB = 10^9 bytes.
- `-o json` echoes the range as `from`/`to` (`to` exclusive); `-o jsonl` rows don't carry it.

## Open Command

`open cluster|workload|nodegroup|alerts|automation` opens the matching page
on app.perfectscale.io in your default browser — a terminal shortcut to the
same pages you'd reach by clicking around the UI.

Examples:

```bash
pscli open cluster -c prod-a
pscli open workload -c prod-a -i workload-123
pscli open workload -c prod-a -m my-deployment -n my-namespace
pscli open nodegroup -c prod-a -g clickhouse
pscli open alerts -c prod-a
pscli open automation
pscli open automation -c prod-a -n my-namespace -m my-deployment -t Deployment --container exporter
```

Notes:

- `cluster`, `workload`, `nodegroup`, and `alerts` resolve `--cluster` (`-c`)
  by name or UID via the public API, same as the other command groups.
  `workload` additionally resolves the workload by `--id`/`-i` or
  `--name`/`-m` (+ `--namespace`/`-n` to disambiguate), same rules as
  `workloads show`.
- `automation`'s filters (`-c`, `-n`, `-m`, `-t`, `--container`) are **not**
  resolved via the API — they're passed straight through as the audit log
  page's own filter query params, and all are optional.
- `--period` (`-w`, default `30d`) only sets the UI time window shown on the
  opened page. For `workload`, the lookup itself always uses the public
  API's fixed 30-day window regardless of `--period`.
- `-o json`/`-o jsonl` print `{"url": "..."}` instead of opening a browser —
  useful for scripts/agents that have no browser to open.

## Command Catalog

```bash
pscli commands -o json
pscli commands -o jsonl
pscli commands
```

Walks the live command tree (no API call) and prints every visible command
with its flags and short-flag aliases. `-o json` emits one document
`{version, cli_version, commands}`; `-o jsonl` emits one command object per
line; table (default) prints `PATH` and `USAGE`.

Each command has `path` (for example `["workloads","list"]`), `usage`,
`description`, `runnable`, and `flags`. Each flag has `name`, `aliases`,
`type`, `usage`, `default`, `env_vars`, `required`, and `runtime` (`true`
for the global profile/output/debug/public-api-url flags copied onto every
command).

## Update Command

```bash
pscli update
```

Checks the latest GitHub release against the running version and prints how
to update, based on the detected install method: `brew upgrade pscli`,
`scoop update pscli`, a download+install one-liner for dpkg/rpm, or a link to
the releases page otherwise. Doesn't install anything itself.

`-o json`/`-o jsonl` print `{"current", "latest", "update_available",
"instruction"}` instead of the plain-text message.

`pscli --version`/`-v` prints the same plain-text status too (always plain
text, regardless of `-o`), skipped silently on a lookup failure.

## Skill Command

```bash
pscli skill cursor
pscli skill --all
```

Copies the skill compiled into the binary into that agent's user-level
skills directory (`claude`/`cursor`/`gemini`/`kiro` →
`~/.<agent>/skills/perfectscale/`, `opencode` →
`~/.config/opencode/skills/perfectscale/`, `codex` →
`~/.agents/skills/perfectscale/`). `--all` covers every agent whose config
dir already exists; `--force` overwrites local edits after backing them up.

## Shell Completion

```bash
pscli completion bash
pscli completion zsh
pscli completion fish
pscli completion powershell
```

Prints a completion script for the given shell to stdout. `bash`/`zsh`/
`powershell` complete dynamically by shelling back into `pscli`; `fish` is
generated from the full command tree.

Install:

```bash
# bash
echo 'eval "$(pscli completion bash)"' >> ~/.bashrc

# zsh
echo 'eval "$(pscli completion zsh)"' >> ~/.zshrc

# fish
pscli completion fish > ~/.config/fish/completions/pscli.fish
```

```powershell
# powershell — add to $PROFILE
Invoke-Expression (& pscli completion powershell | Out-String)
```

## Release Workflow

CI ([build.yml](./.github/workflows/build.yml)) runs tests on every
`push`/`pull_request` — it never creates releases.

Releases are manual: Actions tab → "Release" → "Run workflow", with a `bump`
input (`patch`/`minor`/`major`, default `patch`).
[release.yml](./.github/workflows/release.yml) cuts the version tag, then
[goreleaser](https://goreleaser.com) ([.goreleaser.yaml](./.goreleaser.yaml))
cross-builds macOS/Windows/Linux (`amd64`/`arm64`) and publishes:

- GitHub Release assets: archives, checksums, `.deb`/`.rpm` packages
- Homebrew formula → `doitintl/homebrew-tap` (needs the
  `HOMEBREW_TAP_APP_CLIENT_ID`/`HOMEBREW_TAP_APP_PRIVATE_KEY` secrets;
  skipped gracefully until they're set)
- Scoop manifest → this repo's own `bucket/`

Current asset names:

- `pscli-darwin-arm64.tar.gz`
- `pscli-darwin-amd64.tar.gz`
- `pscli-windows-amd64.zip`
- `pscli-windows-arm64.zip`
- `pscli-linux-amd64.tar.gz`
- `pscli-linux-arm64.tar.gz`
- `pscli_<version>_linux_amd64.deb` / `.rpm`
- `pscli_<version>_linux_arm64.deb` / `.rpm`

Each release archive contains a `pscli` binary, or `pscli.exe` on Windows.
`checksums.txt` is published alongside them. The goreleaser config lives in
[.goreleaser.yaml](./.goreleaser.yaml). The Perfectscale coding-agent skill
is compiled into the binary; install it with `pscli skill <agent>`.

## OpenAPI Generation

The local spec is [public-api.yaml](./public-api.yaml); it generates
[internal/publicapi/client.gen.go](./internal/publicapi/client.gen.go) via
`make openapi`. Don't hand-edit the generated client — update the spec and
regenerate. [internal/api/client.go](./internal/api/client.go) is the
handwritten adapter on top: auth headers, response validation, and mapping
into CLI types.

## Known Limits

- only service-token auth is supported
- only the public API is supported
- workloads are fixed to a `30d` period because the public endpoint is fixed-window
- namespace and many workload filters are client-side
- CSV is the only export format in v1
- alerts are read-only: acknowledging alerts and creating or changing alert rules are not part of the public API

