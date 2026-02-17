# Reading Plan: Agentic Review OSS Repos

Goal: understand how mature open-source agents implement

- Context construction (beyond raw diffs)
- Evidence collection and orchestration ("evidence agent")
- Skill / rules / instruction routing

The plan is organized **by repo**, each with: questions to answer, concrete entrypoints, and suggested reading order.

---

## 1. PR-Agent (Qodo Merge)

Focus: PR-centric diff processing, dynamic context, token-aware compression, configurable review prompts & labels.

### Key Questions
- How does it transform raw PR diffs into token-budgeted patches?
- How are extra context lines and "dynamic context" added around hunks?
- How are review prompts, labels, and security/test requirements configured?

### Layer Mapping (for our AI review service)
- Context selection entry points: `pr_agent/algo/pr_processing.py`, `pr_agent/algo/git_patch_processing.py`
- Tool execution layer: `pr_agent/tools/*` (PRReviewer and related tools)
- State/memory layer: mostly stateless per-run; uses in-process token budgeting/selection (track where token handler and diff fitting live)
- Config/rules mechanisms: `pr_agent/settings/*.toml`, `pr_agent/config_loader.py`

### Entry Files
- Core diff processing / context building:
  - [third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py](third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py)
  - [third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py](third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py)
- PR review tool orchestration:
  - [third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py](third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py)
- Config & prompts loading:
  - [third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py](third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py)
  - [third_party/agentic-review-sources/pr-agent/pr_agent/settings/configuration.toml](third_party/agentic-review-sources/pr-agent/pr_agent/settings/configuration.toml)
  - [third_party/agentic-review-sources/pr-agent/pr_agent/settings/pr_reviewer_prompts.toml](third_party/agentic-review-sources/pr-agent/pr_agent/settings/pr_reviewer_prompts.toml)
- Documentation for algorithms:
  - [third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/dynamic_context.md](third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/dynamic_context.md)
  - [third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/compression_strategy.md](third_party/agentic-review-sources/pr-agent/docs/docs/core-abilities/compression_strategy.md)

### Suggested Reading Order
1. Skim the dynamic context and compression docs to get the high-level idea.
2. Read `pr_processing.get_pr_diff` and `pr_generate_extended_diff` to see how diffs are extended and token-budgeted.
3. Read `git_patch_processing.extend_patch` / `process_patch_lines` to understand hunk-level context extension.
4. Read `PRReviewer` to see how diffs + config + prompts are assembled into a single review request.

---

## 2. Sweep

Focus: PR diff structuring, grouping, and multi-pass review orchestration.

### Key Questions
- How does Sweep turn GitHub PRs into structured `PRChange` objects with patches and annotations?
- How are patches grouped and summarized before being sent to the model?
- How does it integrate existing review comments and metadata into the evidence?

### Layer Mapping (for our AI review service)
- Context selection entry points: `sweepai/handlers/review_pr.py`, `sweepai/core/review_utils.py`
- Tool execution layer: handlers + GitHub utilities (`sweepai/utils/github_utils.py`), plus any lint/test hooks discovered during deeper grep
- State/memory layer: per-request objects (`PRChange`, `Patch`), plus any embedding/cluster caches (verify in `review_utils.py`)
- Config/rules mechanisms: config modules under `sweepai/config/*` (and env/config patterns used in handlers)

### Entry Files
- Review entrypoint:
  - [third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py](third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py)
- PR diff extraction and structuring:
  - [third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py](third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- Review prompts & formats:
  - [third_party/agentic-review-sources/sweep/sweepai/core/review_prompts.py](third_party/agentic-review-sources/sweep/sweepai/core/review_prompts.py)
- GitHub patch / file diff utilities:
  - [third_party/agentic-review-sources/sweep/sweepai/utils/github_utils.py](third_party/agentic-review-sources/sweep/sweepai/utils/github_utils.py)
  - [third_party/agentic-review-sources/sweep/sweepai/utils/ticket_rendering_utils.py](third_party/agentic-review-sources/sweep/sweepai/utils/ticket_rendering_utils.py)

### Suggested Reading Order
1. Start from `review_pr.review_pr` to see the end-to-end review pipeline.
2. Dive into `review_utils.get_pr_changes` to understand how `PRChange` and `Patch` are built.
3. Read `cluster_patches`, `format_all_pr_changes_by_groups`, and `group_vote_review_pr` to see how evidence is grouped and summarized.
4. Finally, skim `review_prompts.py` to understand how patches and metadata are formatted into prompts.

---

## 3. Continue

Focus: IDE agent context providers, configurable context assembly, terminal command security, and skills as tools.

### Key Questions
- How does Continue define a unified interface for context providers and assemble them from config?
- How does it inject IDE/editor state, embeddings, and reranker into context providers?
- How are Markdown-based skills loaded and exposed as tools?
- How does it evaluate terminal commands for safety before execution?

### Layer Mapping (for our AI review service)
- Context selection entry points: `core/config/loadContextProviders.ts`, `core/context/providers/*`
- Tool execution layer: CLI/extension tool handlers + terminal security evaluator (`packages/terminal-security/*`)
- State/memory layer: provider caches/indexes (docs/codebase providers), embeddings/reranker integrations (extras passed into providers)
- Config/rules mechanisms: config loader (`core/config/*`), user config schema, slash command config arrays

### Entry Files
- Context providers wiring:
  - [third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts](third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts)
  - [third_party/agentic-review-sources/continue/core/context/providers](third_party/agentic-review-sources/continue/core/context/providers)
- Core types for context providers and extras:
  - [third_party/agentic-review-sources/continue/core/index.d.ts](third_party/agentic-review-sources/continue/core/index.d.ts)
- Terminal command security:
  - [third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts](third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts)
- Skills as tools in the CLI:
  - [third_party/agentic-review-sources/continue/extensions/cli/src/tools/skills.ts](third_party/agentic-review-sources/continue/extensions/cli/src/tools/skills.ts)

### Suggested Reading Order
1. Read `loadConfigContextProviders` to see how default + configured context providers are assembled.
2. Skim `core/index.d.ts` around `ContextProviderDescription` and `ContextProviderExtras` to understand what each provider receives.
3. Read `evaluateTerminalCommandSecurity` to see how a robust command classifier is built.
4. Read the CLI `skillsTool` to see how Markdown skills are discovered and exposed.

---

## 4. Cline

Focus: SKILL.md-based skills system, discovery and precedence rules, and the `use_skill` tool handler.

### Key Questions
- How are global vs project skills discovered and merged?
- How does Cline enforce frontmatter schema (name/description) and directory naming conventions?
- How is `use_skill` wired as a tool with telemetry and toggles?

### Layer Mapping (for our AI review service)
- Context selection entry points: skill discovery modules (scan paths + merge precedence)
- Tool execution layer: `use_skill` handler (`UseSkillToolHandler.ts`) and related tool plumbing
- State/memory layer: enabled/disabled toggles + discovered skills registry (persisted as user/project settings)
- Config/rules mechanisms: directory conventions (`.cline/skills`, `.agents/skills`), frontmatter validation (name/description)

### Entry Files
- Skill discovery & loading:
  - [third_party/agentic-review-sources/cline/src/core/context/instructions/user-instructions/skills.ts](third_party/agentic-review-sources/cline/src/core/context/instructions/user-instructions/skills.ts)
  - [third_party/agentic-review-sources/cline/src/shared/skills.ts](third_party/agentic-review-sources/cline/src/shared/skills.ts)
- Skill tool handler:
  - [third_party/agentic-review-sources/cline/src/core/task/tools/handlers/UseSkillToolHandler.ts](third_party/agentic-review-sources/cline/src/core/task/tools/handlers/UseSkillToolHandler.ts)
- Host / dependency wiring (optional for deeper dive):
  - [third_party/agentic-review-sources/cline/src/hosts/host-provider.ts](third_party/agentic-review-sources/cline/src/hosts/host-provider.ts)

### Suggested Reading Order
1. Start with `discoverSkills` / `getAvailableSkills` and `getSkillContent` to see the discovery + precedence model.
2. Read `UseSkillToolHandler.execute` to see how skills are toggled, activated, and logged.
3. Optionally read `host-provider.ts` to understand how tools and skills are surfaced to the UI.

---

## 5. Aider

Focus: repo map (symbol-level code map over the entire repo) and how it feeds more global context into the model.

### Key Questions
- How does Aider build and cache a language-agnostic repo map on top of tree-sitter + grep-ast?
- How are definitions/references turned into a graph and ranked (PageRank-style)?
- How does it factor chat-mentioned files and identifiers into ranking?
- How is the token budget for the repo map chosen and enforced?

### Layer Mapping (for our AI review service)
- Context selection entry points: `aider/repomap.py` (repo map build + ranking)
- Tool execution layer: CLI command routing + any shell/tool wrappers (as referenced by the repo map + linter integration)
- State/memory layer: repo map caches (e.g. tags cache directory) + incremental rebuild keyed by file mtimes
- Config/rules mechanisms: model/options flags in `aider/models.py` (e.g. repo map enablement + token budget)

### Entry Files
- Repo map core implementation:
  - [third_party/agentic-review-sources/aider/aider/repomap.py](third_party/agentic-review-sources/aider/aider/repomap.py)
- Model options and `use_repo_map` flag:
  - [third_party/agentic-review-sources/aider/aider/models.py](third_party/agentic-review-sources/aider/aider/models.py)
- Linter & tree-sitter integration (optional):
  - [third_party/agentic-review-sources/aider/aider/linter.py](third_party/agentic-review-sources/aider/aider/linter.py)

### Suggested Reading Order
1. Skim the README section on repo map for the concept.
2. Read `RepoMap.get_repo_map` to see how token budgets and chat vs non-chat files are handled.
3. Read `get_ranked_tags` to understand how tags are extracted and ranked via graph algorithms.
4. Look at `models.py` around `use_repo_map` and `get_repo_map_tokens` to see how model context windows influence map size.

---

## Cross-Repo Study Strategy

1. **Pass 1 – End-to-end pipelines**
   - For PR-Agent and Sweep, follow the review entrypoints end-to-end to see how they orchestrate evidence collection and model calls.
   - For Continue and Cline, focus on how tools and skills are discovered, validated, and injected into the agent loop.
   - For Aider, focus on how the repo map is built and consumed.

2. **Pass 2 – Compare context-building patterns**
   - Contrast PR-Agent/Sweep (diff + dynamic context + compression) with Aider (symbol graph + PageRank) and Continue (configurable context providers).

3. **Pass 3 – Extract reusable design patterns**
   - Use this repo’s docs:
     - [docs/agentic-review-context-building.md](agentic-review-context-building.md)
     - [docs/agentic-review-evidence-agent.md](agentic-review-evidence-agent.md)
     - [docs/agentic-review-skills-routing.md](agentic-review-skills-routing.md)
   - as the place to consolidate patterns into concrete design notes for your own AI review service.
