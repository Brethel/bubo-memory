# Connecting Agentic Coding Harnesses to Bubo

Because **Bubo** is wire-compatible with the **Hindsight v1 client plugin protocol** (`/v1/default/banks/{bank_id}/memories`, `/memories/recall`, `/reflect`, bank CRUD, and `/health`) — enforced by Bubo's executable BDD contract suite and formally versioned by the v1.1 compatibility matrix (see [`RELEASE_1.1_PLAN.md`](RELEASE_1.1_PLAN.md), Epic E5) — existing Hindsight coding-agent plugins and extensions can use Bubo as their local `self-hosted` memory engine with zero plugin code changes.


Pointing your coding harness at Bubo gives you persistent biomimetic memory in a single static Go binary (`<15 MB` RAM) without installing Python, `uv`, Docker, PostgreSQL, or compiling `litellm` from a Rust toolchain.

---

## 1. Quick Comparison: Top 6 Agentic Coding Harnesses


| # | Coding Harness | Wiring Mechanism | Hindsight Plugin / Extension Link | Install Target |
| :- | :--- | :--- | :--- | :--- |
| **1** | **Claude Code** | Lifecycle hooks (`$HOME/.claude/settings.json`) + stdio MCP + skill | [Hindsight Coding Agents — Claude Code](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-claude-code) | `npx @vectorize-io/hindsight-coding-agents install claude-code` |
| **2** | **OpenCode** | Native plugin in `$HOME/.config/opencode/opencode.json` (no MCP required) | [Hindsight OpenCode Guide](https://hindsight.vectorize.io/guides/2026/04/16/guide-opencode-memory-with-hindsight) / [Coding Agents — opencode](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-opencode) | `npx @vectorize-io/hindsight-coding-agents install opencode` |
| **3** | **Codex CLI** | Hooks (`$HOME/.codex/hooks.json`) + `[mcp_servers]` in `$HOME/.codex/config.toml` | [Hindsight Coding Agents — Codex CLI](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-codex-cli) / [Agent Plugins](https://hindsight.vectorize.io/sdks/integrations/agent-plugin) | `npx @vectorize-io/hindsight-coding-agents install codex` |
| **4** | **Cursor** | Hook plugin (`$HOME/.cursor/hooks.json`) + MCP (`$HOME/.cursor/mcp.json`) | [Hindsight Cursor Integration](https://hindsight.vectorize.io/sdks/integrations/cursor) / [Coding Agents — Cursor CLI](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-cursor-cli) | `npx @vectorize-io/hindsight-coding-agents install cursor-cli` |
| **5** | **Cline** | Native Cline plugin (`cline plugin install`) + MCP + skill | [Hindsight Cline Integration](https://hindsight.vectorize.io/sdks/integrations/cline) / [Coding Agents — Cline CLI](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-cline-cli) | `npx @vectorize-io/hindsight-coding-agents install cline-cli` |
| **6** | **Pi (`pi.dev`)** | Native extension in `$HOME/.pi/agent/settings.json` + skill in `$HOME/.pi/agent/skills` (no MCP required) | [pi.dev](https://pi.dev) / [Hindsight Coding Agents — pi](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-pi) | `npx @vectorize-io/hindsight-coding-agents install pi` |

> **Source Repository for All First-Party Hindsight Integrations:**  
> [`https://github.com/vectorize-io/hindsight/tree/main/hindsight-integrations`](https://github.com/vectorize-io/hindsight/tree/main/hindsight-integrations)

---

## 2. Bubo's Native MCP Server (No Hindsight Plugin Required)

Harnesses without a Hindsight integration — or users who prefer protocol-level wiring — can talk to Bubo directly over MCP. Bubo embeds an MCP server (official Go MCP SDK) exposing five scoped, non-destructive tools:

| Tool | Responsibility |
| :--- | :--- |
| `retain` | Persist facts, decisions, lessons, or ambient tool events (routine read-only tools filtered; inline secrets redacted) |
| `recall` | Retrieve relevant project knowledge (hybrid BM25 + vector + graph, RRF) |
| `reflect` | Synthesize grounded answers with verifiable `based_on` citations |
| `prepare` | Assemble bounded, delimited `<bubo_memory>` context for an incoming task; trivial prompts are skipped |
| `status` | Inspect bank availability and memory counts |

### 2.1 stdio Transport (recommended for local harnesses)

```sh
# Pre-create the project bank first (one-time)
curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/my_project \
  -H "Content-Type: application/json" -d '{"name": "My Project"}'

# Run Bubo as an MCP stdio server scoped to that bank (no TCP listener needed)
./bin/bubo -mcp -mcp-bank my_project
```

Register it in your harness, e.g. Claude Code:

```sh
claude mcp add bubo -- ./bin/bubo -mcp -mcp-bank my_project
```

### 2.2 Streamable HTTP Transport

With the daemon already running (`./bin/bubo -data-dir $HOME/.bubo`), point any MCP-capable client at:

```text
http://127.0.0.1:28268/mcp?bank_id=my_project
```

or set the `X-Bubo-Bank: my_project` header. The bank scope is authorized per session: tool calls targeting another bank are rejected, and destructive operations are never exposed over MCP. Invalid scopes fail with `400 Bad Request`.

> **Hindsight plugin users don't need this section**: the Hindsight plugins in Section 1 keep using the `/v1/` HTTP surface; MCP is an alternative native path, not a replacement.

---

## 3. Prerequisites: Start Bubo Locally & Configure `$HOME/.hindsight/coding-agent.json`


Before wiring any harness, start the Bubo daemon and point the shared Hindsight coding-agent config at Bubo's local URL (`http://127.0.0.1:28268`):

```sh
# 1. Start Bubo listening on 127.0.0.1:28268
./bin/bubo -data-dir $HOME/.bubo -addr 127.0.0.1:28268

# 2. Pre-create a project bank (Bubo enforces path-safe bank IDs: ^[a-zA-Z0-9_-]+$)
curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/my_project \
  -H "Content-Type: application/json" \
  -d '{"name": "My Project"}'
```

Create or update `$HOME/.hindsight/coding-agent.json` so all Hindsight coding-agent plugins target Bubo in `self-hosted` mode and use a path-safe `bankIdTemplate` (using `_` or `-` instead of `::` so bank IDs match Bubo's `^[a-zA-Z0-9_-]+$` physical file guard):

```json
{
  "serverMode": "self-hosted",
  "apiUrl": "http://127.0.0.1:28268",
  "bankIdTemplate": "coding-agent__{gitProject}"
}
```

---

## 4. Harness Setup Guides

### 4.1 Claude Code


- **Plugin / Extension Link**: [Hindsight Coding Agents — Claude Code](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-claude-code)
- **How It Works**: Installs three lifecycle hooks (`SessionStart`, `UserPromptSubmit`, `Stop`) into `$HOME/.claude/settings.json`, registers the Hindsight MCP server in user scope via `claude mcp add`, and copies the companion skill into `$HOME/.claude/skills/`.
- **How to Connect to Bubo**:
  ```sh
  npx @vectorize-io/hindsight-coding-agents install claude-code \
    --server self-hosted \
    --api-url http://127.0.0.1:28268
  ```
  Ensure the resolved bank exists in Bubo (`PUT /v1/default/banks/coding-agent__<repo>`), or export `HINDSIGHT_API_URL="http://127.0.0.1:28268"` before launching `claude`.

---

### 4.2 OpenCode (`opencode` & `opencode2`)



- **Plugin / Extension Links**:
  - [Guide: Add OpenCode Memory with Hindsight (`@vectorize-io/opencode-hindsight`)](https://hindsight.vectorize.io/guides/2026/04/16/guide-opencode-memory-with-hindsight)
  - [Hindsight Coding Agents — opencode](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-opencode)
- **How It Works**: Registers a native plugin directly in `$HOME/.config/opencode/opencode.json` providing automatic recall on session start, periodic turn retention, and native `hindsight_*` tools without spawning an MCP server.
- **How to Connect to Bubo**:
  - **Via the unified installer**:
    ```sh
    npx @vectorize-io/hindsight-coding-agents install opencode \
      --server self-hosted \
      --api-url http://127.0.0.1:28268
    ```
  - **Or inline in `opencode.json` with `@vectorize-io/opencode-hindsight`**:
    ```json
    {
      "plugin": [
        ["@vectorize-io/opencode-hindsight", {
          "hindsightApiUrl": "http://127.0.0.1:28268",
          "bankId": "my_project",
          "autoRecall": true,
          "autoRetain": true
        }]
      ]
    }
    ```

---

### 4.3 OpenAI Codex CLI



- **Plugin / Extension Links**:
  - [Hindsight Coding Agents — Codex CLI](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-codex-cli)
  - [Hindsight Agent Plugins Standard (`codex`)](https://hindsight.vectorize.io/sdks/integrations/agent-plugin)
- **How It Works**: Installs three lifecycle hooks into `$HOME/.codex/hooks.json` and registers the Hindsight `[mcp_servers]` block in `$HOME/.codex/config.toml` (requires `codex_hooks = true`).
- **How to Connect to Bubo**:
  ```sh
  npx @vectorize-io/hindsight-coding-agents install codex \
    --server self-hosted \
    --api-url http://127.0.0.1:28268
  ```
  With `$HOME/.hindsight/coding-agent.json` pointing `apiUrl` to `http://127.0.0.1:28268`, Codex CLI automatically recalls observations from Bubo at prompt submission and retains session turns on stop.

---

### 4.4 Cursor (`Cursor IDE` & `Cursor CLI`)



- **Plugin / Extension Links**:
  - [Cursor Persistent Memory with Hindsight (`hindsight-cursor`)](https://hindsight.vectorize.io/sdks/integrations/cursor)
  - [Hindsight Coding Agents — Cursor CLI](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-cursor-cli)
- **How It Works**: Uses `$HOME/.cursor/hooks.json` for automatic session recall and transcript retention alongside `$HOME/.cursor/mcp.json` and the companion skill for on-demand `recall` and `reflect` tool calls.
- **How to Connect to Bubo**:
  ```sh
  npx @vectorize-io/hindsight-coding-agents install cursor-cli \
    --server self-hosted \
    --api-url http://127.0.0.1:28268
  ```
  If using the standalone `hindsight-cursor` package, set `HINDSIGHT_API_URL="http://127.0.0.1:28268"` and `HINDSIGHT_BANK_ID="my_project"` in your environment or Cursor MCP configuration.

---

### 4.5 Cline (`Cline CLI` & VS Code Extension)



- **Plugin / Extension Links**:
  - [Cline Persistent Memory with Hindsight](https://hindsight.vectorize.io/sdks/integrations/cline)
  - [Hindsight Coding Agents — Cline CLI](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-cline-cli)
- **How It Works**: Wires a native plugin via `cline plugin install`, registers the Hindsight MCP server, and installs the companion skill so Cline shares the same per-repository memory bank as your other CLI agents.
- **How to Connect to Bubo**:
  ```sh
  npx @vectorize-io/hindsight-coding-agents install cline-cli \
    --server self-hosted \
    --api-url http://127.0.0.1:28268
  ```

---

### 4.6 Pi (`pi.dev` / `pi-coding-agent`)



- **Harness & Extension Links**:
  - **Pi Coding Harness**: [`https://pi.dev`](https://pi.dev)
  - **Hindsight `pi` Extension**: [Hindsight Coding Agents — `pi`](https://hindsight.vectorize.io/sdks/integrations/coding-agents#-pi)
- **How It Works**: `pi` has a first-class TypeScript extension and skill architecture (`$HOME/.pi/agent/settings.json` and `$HOME/.pi/agent/skills/`). The Hindsight installer wires a native `pi` extension directly into `$HOME/.pi/agent/settings.json` plus the companion skill in `$HOME/.pi/agent/skills`—exposing native memory tools and automatic session recall/retain without needing an external MCP server.
- **How to Connect to Bubo**:
  1. Run the Hindsight installer targeting `pi` (note: use `npx @vectorize-io/hindsight-coding-agents install pi` rather than `pi install`):
     ```sh
     npx @vectorize-io/hindsight-coding-agents install pi \
       --server self-hosted \
       --api-url http://127.0.0.1:28268
     ```
  2. Verify `$HOME/.hindsight/coding-agent.json` points to your local Bubo instance with a path-safe `bankIdTemplate`:
     ```json
     {
       "serverMode": "self-hosted",
       "apiUrl": "http://127.0.0.1:28268",
       "bankIdTemplate": "coding-agent__{gitProject}",
       "harnesses": {
         "pi": {
           "enabled": true
         }
       }
     }
     ```
  3. Create your repository's bank in Bubo (`curl -X PUT http://127.0.0.1:28268/v1/default/banks/coding-agent__<repo> -d '{"name":"<repo>"}'`) and launch `pi`. Every session in that repository will recall verified observations and retain turns into `$HOME/.bubo/coding-agent__<repo>.db`.
