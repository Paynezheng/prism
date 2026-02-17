## 1. Workspace setup (third-party sources)

- [x] 1.1 Create `third_party/agentic-review-sources/` directory (no deletion policy)
- [x] 1.2 Add/update `.gitignore` to exclude `third_party/agentic-review-sources/` from version control
- [x] 1.3 Create `docs/oss-repos-lock.md` to track repo URL, local path, pinned revision, and notes date

## 2. Pull target repositories (pinned + reproducible)

- [x] 2.1 Clone PR-Agent into `third_party/agentic-review-sources/pr-agent/` (shallow by default)
- [x] 2.2 Clone Sweep into `third_party/agentic-review-sources/sweep/` (shallow by default)
- [x] 2.3 Clone Cline into `third_party/agentic-review-sources/cline/` (shallow by default)
- [x] 2.4 Clone Continue into `third_party/agentic-review-sources/continue/` (shallow by default)
- [x] 2.5 Clone Aider into `third_party/agentic-review-sources/aider/` (shallow by default)
- [x] 2.6 Record the pinned commit SHA for each cloned repo in `docs/oss-repos-lock.md`

## 3. Build a consistent reading plan (context / evidence / skills)

- [x] 3.1 Create `docs/reading-plan-agentic-review.md` with objectives + per-project checklist template
- [x] 3.2 For each repo, identify: context selection entry points, tool execution layer, state/memory layer, and configuration/rules mechanisms
- [x] 3.3 For each repo, capture the top 5 “questions to answer” that map to implementing our AI review service

## 4. Source deep-dive (agentic evidence collection)

- [x] 4.1 In each repo, locate how it builds context beyond diff (symbols/call sites/token budgeting)
- [x] 4.2 In each repo, locate how it runs tools/commands and handles failures (timeouts, retries, output truncation)
- [x] 4.3 In each repo, locate how it models task state / memory (working memory, caching, summaries)

## 5. Skills / rules routing research

- [x] 5.1 Identify whether each repo supports skill-like extensibility (plugins, commands, providers, workflows)
- [x] 5.2 Extract a reusable “Router → Skills → Aggregator” pattern and document conflict resolution rules
- [x] 5.3 Draft a minimal `.ai_review.yml` schema proposal aligned with the extracted pattern

## 6. Produce key implementation docs (docs/)

- [x] 6.1 Write `docs/agentic-review-context-building.md` (Evidence Pack design + source code references)
- [x] 6.2 Write `docs/agentic-review-evidence-agent.md` (tool whitelist/sandbox/observability + source code references)
- [x] 6.3 Write `docs/agentic-review-skills-routing.md` (routing/config/conflict handling + source code references)
- [x] 6.4 Add a short “recommended minimal architecture” section (Evidence Agent vs Review Writer separation)
