<p align="center">
  <b>English</b> ·
  <a href="README.ru.md">Русский</a> ·
  <a href="README.zh.md">中文</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.de.md">Deutsch</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.pt-BR.md">Português (BR)</a> ·
  <a href="README.ja.md">日本語</a>
</p>

# Flock

**Run a Claude Code AI dev team on your server and drive it from chat.** Describe a feature in Telegram, VK or LO; the team plans it, builds it on a branch, tests it, reviews it, and opens a PR — each chat in its own isolated workspace.

[![CI](https://github.com/duckbugio/flock/actions/workflows/ci.yml/badge.svg)](https://github.com/duckbugio/flock/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go 1.26](https://img.shields.io/badge/Go-1.26-00ADD8.svg)](go.mod)
[![image: ghcr.io](https://img.shields.io/badge/image-ghcr.io-2496ED.svg)](https://github.com/orgs/duckbugio/packages)

It runs on your Claude **Pro/Max subscription** (no per-token billing) or an Anthropic API key, ships as **prebuilt Docker images** (no build step), and keeps every chat in its own sandboxed workspace.

Flock is the open-source bot from the team behind [DuckBug](https://duckbug.io/en/), where errors, pull requests, servers and tasks are kept in one place.

## Quick start (Docker)

```bash
git clone https://github.com/duckbugio/flock
cd flock/adapters/telegram
cp .env.example .env        # fill in the REQUIRED block (4 values)
docker compose up -d
```

That pulls the prebuilt image `ghcr.io/duckbugio/flock-telegram` — no build, no Ansible — then message your bot. The minimum `.env`:

| Variable | What |
|---|---|
| `TELEGRAM_BOT_TOKEN` | from [@BotFather](https://t.me/botfather) |
| `TELEGRAM_BOT_USERNAME` | your bot's @username (no `@`) |
| `ALLOWED_USERS` | comma-separated Telegram user IDs allowed to use the bot |
| `CLAUDE_CODE_OAUTH_TOKEN` | `claude setup-token` (subscription) — *or* set `ANTHROPIC_API_KEY` |

Everything else in [`.env.example`](adapters/telegram/.env.example) has sensible defaults. Update later with `docker compose pull && docker compose up -d`.

### Assistant role and knowledge answers

`BOT_ROLE=assistant` selects a general assistant agreement for direct chats instead
of the developer-team workflow. The default is `developer`, preserving existing
bots. `BOT_OWNER_INSTRUCTIONS` accepts up to 8 KiB of literal text (LF and tab are
supported) for context, tone and escalation rules. It also applies to LO and
Telegram secretaries, whose transport/consent rules remain in force. Do not store
credentials in instructions. Changing the provider, role, instructions or DuckBug credential
starts a fresh agent session; prior session records and workspaces are retained.

To use DuckBug knowledge today, configure `DUCKBUG_MCP_TOKEN` with
`knowledge:read` and `DUCKBUG_MCP_URL` (cloud default: `https://duckbug.io/api/mcp`).
The bot uses its own authorized MCP scope. The owner can narrow topics/projects
through instructions, for example:

> Answer service questions from the approved DuckBug FAQ. Search before answering,
> read the relevant documents, and identify the source. If the answer is missing
> or access fails, ask me instead of guessing. Only share information intended for
> the correspondent; do not reveal internal procedures or credentials.

The `duckbug-knowledge` skill discovers the compact tool catalog, then uses
`kb_search` and `kb_get`. `knowledge_context` remains available for engineering
work; its returned files are not installed as bot rules. Existing tokens may lack
`knowledge:read`; use DuckBug's token/access flow to grant it. This MCP wiring is
currently supported on the Claude backend.

Delegated runs use the effective catalog of the current credential, including
deployment availability. If no authorized KB operations are present, ordinary
replies still work, but the agent is told that the knowledge base is unavailable
and must not promise a lookup or invent document sources. Product MCP documents
and app-admin document pickers are not substitutes for the owner's knowledge base.

Roles and prompts are behavioral preferences, not an execution sandbox. The bot
retains its configured tools. MCP capabilities enforce data access; a project
credential can also expose shared organization documents. Use an appropriate
corpus for external replies. Direct chats keep normal tools. Delegated Secretary runs instead enforce a
read-only knowledge tool policy; changing a role or prompt cannot add tools.
Approval mode reviews the outgoing reply, and the host alone sends it.

## Telegram Secretary Mode

Telegram can connect your bot to your account so it receives messages from selected
private chats and may reply on your behalf. Enable **Secretary Mode** for the bot
in [@BotFather](https://t.me/botfather), then connect it in Telegram's chat
automation settings and grant only the chats and `can_reply` permission you want.
The Telegram account owner must be listed in `ALLOWED_USERS`.

Set `SECRETARY_MODE=approval` to receive an AI draft in your private chat with
the bot and choose **Send** or **Discard**. Set `SECRETARY_MODE=auto` to send the
draft automatically. The default is `off`. Telegram settings control chat access;
for Ansible deployments set `secretary_mode` in the inventory variables.
`SECRETARY_MODE` controls reply approval, while the bot's `AI_BACKEND` and model
remain separately configured. For now, Secretary Mode is available only when
`AI_BACKEND=claude`; other providers leave the Telegram bot running without
Business message handling. Delegated messages use the selected Claude model
and rendered owner instructions with only authorized `kb_search`, `kb_get` and
`kb_list` tools. The trusted host discovers and validates these read-only
operations using this bot's existing MCP credential; the model receives only a
short-lived local proxy capability. It cannot access shell, files, coding skills,
subagents, arbitrary MCP dispatchers or send messages directly. Unsupported
providers fail closed. Explicit `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY`
is required; implicit keychain/credential-file authentication is not inherited.
The runtime pins Claude Code 2.1.294 to qualify these tool-policy flags. This is
an application tool restriction, not an OS sandbox.

Each delegated chat has separate private history and a `readonly_v2` session
namespace; ordinary coding sessions and old unrestricted secretary sessions
are never resumed. Business workspaces default to
`SECRETARY_WORKSPACE_DIR=/workspace-business` and must be mounted persistently.

Set a spending limit with your provider before enabling automatic replies. The
bot caps requests per minute and applies its configured cost cap to Business
runs. Flock resumes each Business chat's earlier conversation. Approval
draft replies and routing metadata are stored in `secretary-state.json` under
`APPROVED_DIRECTORY`; delegated runs receive no file-access tools. Edited or deleted messages
cancel unsent approval drafts; the bot does not generate a replacement reply for
an edit. Approval buttons expire after
24 hours; Telegram may reject a reply earlier if its business reply window has
closed.

> **Region:** host in an **Anthropic-supported region** (some countries, e.g. RU/CN, are geo-blocked) — otherwise Claude calls fail.

**VK** is the same pattern under [`adapters/vk/`](adapters/vk/), built on the same core and published as `ghcr.io/duckbugio/flock-vk`. It ships only an env template (no compose file): `cp .env.example .env`, then `docker run --env-file .env ghcr.io/duckbugio/flock-vk`. Claude auth and core settings match Telegram; only the three transport vars change:

| Variable | What |
|---|---|
| `VK_BOT_TOKEN` | community access token (VK community → Manage → API usage → access token) |
| `VK_GROUP_ID` | your community's numeric id (long-poll server + mention parse) |
| `VK_ALLOWED_USERS` | comma-separated VK user IDs allowed to use the bot |

**LO** has a text-first adapter with its own allow-list and workspace namespace. Its image is published as `ghcr.io/duckbugio/flock-lo`; start it using [`adapters/lo/`](adapters/lo/README.md). The LO entry point supports interrupted-run recovery, optional CI watch and Gitea PR-comment polling restricted to its own checked-out branches. Voice input uses the shared transcription providers when enabled. See the [LO / Telegram compatibility audit](docs/lo-telegram-compatibility.md) for supported commands, optional streaming, and platform gaps.

## Highlights

- **The conversation is the task source** — describe what you want in chat and review the PR that comes back; the agent's shell and editor are sandboxed inside the container.
- **A real dev-team pipeline, not a single prompt** — spec-first acceptance criteria, build/regression gates, and an arbiter that breaks loops.
- **Autonomy loops** — the bot **verifies its own "done"** by re-running the repo's check gate itself; `/goal` arms an **independent evaluator** that loops the team until your criterion actually holds; `/schedule` runs recurring jobs; an optional **CI watch** reacts to red builds (and can auto-merge green PRs) — all under a per-chat daily autonomy budget. See [Autonomy loops](#autonomy-loops).
- **Multi-transport** — **Telegram**, **VK** and a text-first **LO** adapter on the same core; a new platform is a thin adapter, not a fork.
- **PR reactions without inbound webhooks** — the bot *polls* your git host for new review comments and routes each back to the chat that opened the PR.
- **Subscription-friendly** — authenticate with a Claude Pro/Max token (no per-token cost) or an Anthropic API key.

## How it works

```
You (in a chat): "implement X across the api + web services"
  → bot's Claude (Lead) → planner → confirm scope → coder ⇄ tester → PR per repo
                                                      → reviewer (inline comments) ⇄ coder → arbiter
                                                                                        ├ APPROVE → you merge
                                                                                        └ ESCALATE → asks you
```

The five subagents — **planner → coder → tester → reviewer → arbiter** — run as native Claude Code subagents in [`core/agents/`](core/agents/). A plain question is just answered; a build request triggers the team. The **arbiter** is the risk-aware, cycle-limited loop-breaker so agents never spin forever. Branches are named `duck/<chatid>/<slug>` so PR-webhook/poll events route back to the right chat.

The team is built for a **microservices** workspace: a feature can span several services, and it coordinates branches and one cross-linked PR per repo. The full pipeline, guardrails, and role table live in [`core/README.md`](core/README.md).

## Autonomy loops

Four opt-in loops move you up the delegation ladder — from "the agent checks its own work" to "the agent runs without you" — each with a hard stop condition (env keys in [`.env.example`](adapters/telegram/.env.example)):

- **Post-run verification** (`ENABLE_POST_VERIFY`, default **on**) — after a run reports done, the bot itself re-runs the changed repos' own check gate (`task`/`make`/`npm` `check`/`test`/`lint`) and, on red, sends the team back with the real failure output — up to `POST_VERIFY_MAX_FIXES` consecutive rounds. The agent's "tests pass" is verified, not trusted.
- **`/goal` evaluator** — `/goal all list views paginate correctly` arms a goal; after every completed run an **independent, fresh-session judge** (no shared context with the working session) inspects the workspace, re-runs checks, and returns a strict verdict. Not met → the unmet points are injected back as a fix-up; met → 🎯 and the goal disarms. Bounded by `GOAL_MAX_ATTEMPTS`; `EVALUATOR_MODEL` can pick a cheaper judge; `/goal off` disarms.
- **`/schedule` cron jobs** — durable per-chat recurring prompts with per-chat timezones (see the SCHEDULER block in `.env.example`); fired as normal team runs, gated by the creator's allow-list status and cost cap at fire time.
- **CI watch** (`ENABLE_CI_WATCH`) — polls CI state on the `duck/*` branches (GitHub check-runs or Gitea commit status). A red build injects "CI is red — fix and push" into the owning chat; a green build wakes the chat too, so "I'll report when CI finishes" actually happens — each once per commit. With `ENABLE_AUTO_MERGE=true` a green PR is merged automatically — the full hands-off mode; leave it false to keep the human merge.

Runs can also legally **come back later**: writing `followup/<delay>.md` (content = the prompt) schedules a durable one-shot return — and a **promise nudge** fires one corrective run whenever a final answer says "I'll report back" without scheduling anything that actually would, so the bot stops going silent on its own promises.

Two safety rails apply across all of it: `AUTO_TASK_MAX_COST_PER_DAY` caps what autonomy-originated runs may spend per chat per day (direct messages are unaffected), and `AUTO_APPROVE_SCOPE` controls which planner complexities may skip the "confirm scope & wait" step (`off` by default).

## Repo layout (monorepo)

The platform-agnostic dev-team brain lives in [`core/`](core/); each platform is a thin adapter under `adapters/<name>/` that shares it.

| Adapter | Path | Prebuilt image |
|---|---|---|
| Telegram | [`adapters/telegram/`](adapters/telegram/) | `ghcr.io/duckbugio/flock-telegram` |
| VK | [`adapters/vk/`](adapters/vk/) | `ghcr.io/duckbugio/flock-vk` |
| LO | [`adapters/lo/`](adapters/lo/) | `ghcr.io/duckbugio/flock-lo` |

Future platforms reuse the same core — see [`docs/multi-transport-plan.md`](docs/multi-transport-plan.md).

## Connect a git host (optional but core)

Set these in `.env` to let the team clone repos and open PRs (works with **Gitea/GitHub/GitLab**):

```ini
GIT_HOST=git.example.com
GIT_USER=...
GIT_TOKEN=...                 # write-scoped PAT
GIT_AUTHOR_NAME=AI Team
GIT_AUTHOR_EMAIL=ai@example.com
# Poll the host for new PR comments (reliable; no inbound webhook needed):
GITEA_API_URL=https://git.example.com/api/v1
GITEA_POLL_INTERVAL=90
```

For **github.com**, also set `GH_TOKEN` (= your `GIT_TOKEN`) so the `gh` CLI can open PRs.

The **poller** is the recommended way to react to review comments — it reaches *out*, so it works even when your host can't reach the bot. It's active when `ENABLE_PR_REVIEW=true` and `GITEA_API_URL` is set. An inbound-webhook + Caddy TLS proxy alternative is available only through the Ansible deploy (set `webhook_domain`).

## Other options

- **OpenAI-compatible backend:** public `OPENAI_COMPAT_BASE_URL` values require HTTPS; HTTP remains available for loopback, private IPs, and local service names such as `.internal`, `.local`, `.localdomain`, and `.svc`.
- **Voice messages:** `ENABLE_VOICE_MESSAGES=true`, `VOICE_PROVIDER=mistral|openai|local`, plus `MISTRAL_API_KEY` (or `OPENAI_API_KEY`). Transcribed and run as commands.
- **dind sidecar:** `docker compose --profile dind up -d` gives the team dockerized linters/tests (set `DOCKER_HOST=tcp://dind:2375`). Ansible deploys enable dind by default and inject `DOCKER_HOST` automatically.
- **Per-chat isolation:** each chat gets `/workspace/chat_<id>` (1:1 → private; group → one shared workspace); chats are fully isolated and run in parallel, capped by `MAX_CONCURRENT_CHAT_RUNS`. In groups, set `REQUIRE_GROUP_MENTION=true` to respond only when @mentioned or replied to.
- **Ansible deploy** (Telegram): one-command VPS provision from `adapters/telegram/deploy` — copy `inventories/example` to your own `inventories/<name>/` (gitignored), fill inventory/vars/vault, then `ansible-playbook -i inventories/<name>/inventory.ini playbook.yml`. The role installs the prebuilt image on the first run and then keeps it: an ordinary re-run doesn't go looking for a newer build — it restarts the container on the image that tag already points to on that host, unless this host no longer has a copy of that tag (first install, or a `compose down` plus the weekly prune), where Compose fetches it again in order to start the stack. To update, re-run with `-e bot_image_pull=true`, which refreshes the whole stack (the bot plus the sidecars in use — dind, Caddy) and recreates the containers; set `bot_image` to pin a tag — a pinned deployment then moves by editing that value and re-running, not by the switch, since a pinned tag has nothing newer to resolve to.

## Security

Found a vulnerability? Please disclose it privately — see **[SECURITY.md](SECURITY.md)**. Hardening notes for operators:

- **Whitelist:** only `ALLOWED_USERS` (Telegram) / `VK_ALLOWED_USERS` (VK) may use the bot — never leave it empty; it grants shell/edit access to your server.
- **Per-chat isolation:** different chats get separate workspaces. The git token is shared across a deployment — scope it accordingly.
- **Secrets:** keep them in `.env` (gitignored) or, for Ansible, in a real instance's `vault.yml` (gitignored, `ansible-vault` encryptable). Only `inventories/example/` is tracked.
- **Sandbox:** the agent runs as a non-root user; its Bash/Edit are confined to the container, not your host.

## Build, lint, test

The repo uses [Task](https://taskfile.dev) as its CI runner — the same entrypoint [CI](.github/workflows/ci.yml) uses:

```bash
task lint      # format + vet + linters (in the dev-tools image)
task tests     # Go test suite
task build     # compile the binaries
```

## License

[MIT](LICENSE) © DuckBug.

## Contributing

We welcome contributions! See **[CONTRIBUTING.md](CONTRIBUTING.md)** for the full guide — development setup, the `task` lint/test/build workflow, and conventions. In short:

1. **Fork the repository**: Create your own fork of the repository on GitHub.
2. **Create a new branch**: Make a new branch for your feature or bugfix.
3. **Make your changes**: Implement your feature or fix the bug.
4. **Write tests**: Ensure that your changes are covered by tests.
5. **Submit a pull request**: Push your changes to your fork and submit a pull request to the main repository.

## Code of Conduct

This project follows the [Contributor Covenant](CODE_OF_CONDUCT.md). Please be respectful and considerate in your interactions with others; harassment and discrimination of any kind will not be tolerated. Report concerns to conduct@duckbug.io.
