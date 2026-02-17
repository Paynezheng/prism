# Agentic Review: Evidence Agent Patterns

> Based on source code analysis of PR-Agent, Sweep, Continue (see [oss-repos-lock.md](oss-repos-lock.md) for pinned versions).

## Table of Contents

1. [Overview](#overview)
2. [Evidence Pack Concept](#evidence-pack-concept)
3. [Terminal Command Security (Continue)](#terminal-command-security-continue)
4. [Multi-Pass Review Orchestration (Sweep)](#multi-pass-review-orchestration-sweep)
5. [PR-Agent: Prompt & Config Architecture](#pr-agent-prompt--config-architecture)
6. [Failure Recovery & Fallback](#failure-recovery--fallback)
7. [Design Patterns for Evidence Collection](#design-patterns-for-evidence-collection)
8. [Recommendations for AI Review Service](#recommendations-for-ai-review-service)

---

## Overview

**Evidence agents** orchestrate tool execution to collect facts before generating a review. Instead of blindly feeding diffs to an LLM, they:

1. **Gather evidence** from multiple sources (git, tests, linters, docs, issue trackers)
2. **Validate safety** before executing commands (especially terminal access)
3. **Summarize outputs** to avoid token overflow
4. **Handle failures gracefully** with fallback strategies

Key challenges:
- **Tool safety**: Model-suggested commands can be dangerous (`rm -rf /`, credential theft)
- **Output volume**: Running tests might produce 100K lines; must compress
- **Reliability**: Git commands fail, APIs rate-limit, parsers crash
- **Orchestration**: Which tools to run? In what order? When to stop?

This document analyzes how Continue, Sweep, and PR-Agent solve these challenges.

## Evidence Pack Concept

An **evidence pack** is a structured bundle of facts collected before review. Analogous to a lawyer's case file, it should contain:

### Core Evidence Categories

**1. Intent Evidence**
- PR title/description
- Linked tickets/issues (from Jira, Linear, GitHub Issues)
- Commit messages
- Author's comments

**2. Code Evidence**
- Diff with extended context (see [context-building doc](agentic-review-context-building.md))
- Full file contents for modified files
- Related files (callers, callees, interfaces)
- Test files covering changed code

**3. Tool Evidence**
- Linter output (ESLint, Pylint, etc.)
- Test results (passed/failed, coverage delta)
- Type checker errors (TypeScript, mypy)
- Security scanner findings (Snyk, Semgrep)

**4. Historical Evidence**
- Previous review comments on this PR
- Past bugs in modified files (git blame + issue tracker)
- Recent similar changes (embedding search on commit messages)

**5. Team Rules Evidence**
- CODEOWNERS file
- `.ai-review-rules` or similar (custom guidelines)
- Style guides (if linked in docs)

### Structured Representation

```python
@dataclass
class EvidencePack:
    # Intent
    pr_title: str
    pr_description: str
    tickets: list[TicketSummary]
    commit_messages: list[str]
    
    # Code
    diff_with_context: str
    modified_files: dict[str, FileContent]  # filename -> full content
    related_files: list[RelatedFile]        # with similarity scores
    
    # Tools
    linter_findings: list[LinterIssue]
    test_results: TestRunSummary
    security_findings: list[SecurityIssue]
    
    # Historical
    previous_comments: list[ReviewComment]
    bug_history: dict[str, list[Bug]]       # filename -> past bugs
    
    # Rules
    codeowners: dict[str, list[str]]        # path pattern -> owners
    custom_rules: list[ReviewRule]
```

**Why structure matters**:
- **Prompt engineering**: Different sections go in different parts of the prompt
- **Token budget**: Can selectively include/exclude evidence types
- **Caching**: Can cache tool outputs between review iterations
- **Auditing**: Can trace which evidence led to which findings

## Terminal Command Security (Continue)

Continue implements **defense-in-depth command classification** to prevent dangerous terminal access.

### Three-Tier Policy

```typescript
// packages/terminal-security/src/types.ts
type ToolPolicy = 
  | "disabled"                    // Never allow
  | "allowedWithPermission"      // Ask user first
  | "allowedWithoutPermission";  // Auto-execute
```

The `evaluateTerminalCommandSecurity` function takes a base policy and returns the most restrictive applicable policy.

### Risk Categories

**Implementation** ([`evaluateTerminalCommandSecurity.ts:30-260`](../third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts)):

```typescript
export function evaluateTerminalCommandSecurity(
  basePolicy: ToolPolicy,
  command: string | null | undefined,
): ToolPolicy {
  if (basePolicy === "disabled") return "disabled";
  if (!command) return basePolicy;
  
  // Parse with shell-quote (handles quotes, escapes, variables)
  const tokens = parse(command.trim());
  
  return evaluateTokensSecurity(tokens, basePolicy, command);
}

function evaluateTokens(tokens, basePolicy, originalCommand) {
  let mostRestrictive = basePolicy;
  
  for (const token of tokens) {
    const commandName = extractCommandName(token);
    
    // Category 1: Instantly disable
    if (KILL_COMMANDS.includes(commandName)) {
      return "disabled";  // rm, kill, shutdown, dd, mkfs, etc.
    }
    
    // Category 2: Require permission
    if (ELEVATED_COMMANDS.includes(commandName)) {
      mostRestrictive = getMostRestrictive(mostRestrictive, "allowedWithPermission");
      // sudo, chmod, systemctl, docker, kubectl, etc.
    }
    
    // Category 3: Check for command substitution / variable expansion
    if (hasCommandSubstitution(originalCommand)) {
      // $(dangerous_command) or `dangerous_command`
      const nestedCommands = extractSubstitutedCommands(originalCommand);
      for (const nested of nestedCommands) {
        const nestedPolicy = evaluateTerminalCommandSecurity(basePolicy, nested);
        mostRestrictive = getMostRestrictive(mostRestrictive, nestedPolicy);
      }
      // Always require permission for command substitution
      mostRestrictive = getMostRestrictive(mostRestrictive, "allowedWithPermission");
    }
  }
  
  return mostRestrictive;
}
```

### Dangerous Command Categories

**KILL_COMMANDS** (auto-reject):
```typescript
const KILL_COMMANDS = [
  "rm", "rmdir", "del", "erase",           // Deletion
  "kill", "pkill", "killall",              // Process termination
  "shutdown", "reboot", "halt",            // System control
  "dd", "mkfs", "fdisk",                   // Disk operations
  "format", "diskpart",                    // Windows disk tools
  ">", ">>",                                // Redirect (can overwrite files)
];
```

**ELEVATED_COMMANDS** (require permission):
```typescript
const ELEVATED_COMMANDS = [
  "sudo", "su", "doas",                    // Privilege escalation
  "chmod", "chown", "chgrp",               // Permission changes
  "systemctl", "service", "launchctl",     // Service management
  "docker", "podman", "kubectl",           // Container orchestration
  "npm", "yarn", "pip", "gem",             // Package managers (can run scripts)
  "curl", "wget", "git clone",             // Network access
];
```

###Variable Expansion Handling

```typescript
// Example: npm install $PACKAGE
// shell-quote returns: ["npm", "install", ""]  (empty string for undefined var)

if (hasEmptyStrings(tokens)) {
  // Evaluate both interpretations:
  // 1. With empty string (might be safe)
  const policyWithEmpty = evaluateTokens(tokens, basePolicy);
  
  // 2. Without empty string (variable could be anything)
  const policyWithoutEmpty = evaluateTokens(tokensFiltered, basePolicy);
  
  // Variable expansion always needs permission
  return getMostRestrictive(policyWithEmpty, policyWithoutEmpty, "allowedWithPermission");
}
```

### Multi-Line Commands

```typescript
// Handle "git add .\ngit commit -m 'test'\ngit push"
const commandLines = command.split(/\r?\n|\r/);

let mostRestrictivePolicy = basePolicy;
for (const line of commandLines) {
  const linePolicy = evaluateTerminalCommandSecurity(basePolicy, line);
  mostRestrictivePolicy = getMostRestrictive(mostRestrictivePolicy, linePolicy);
  if (mostRestrictivePolicy === "disabled") break;
}
```

### Why This Works

**Defense in depth**:
1. **Tokenization** via shell-quote prevents bypass via quotes/escapes
2. **Command substitution** detection catches `$(rm -rf /)`
3. **Variable expansion** detection prevents `rm -rf $DIR` (unknown DIR)
4. **Multi-line** handling prevents sneaking dangerous commands after safe ones

**User experience**:
- Safe commands (`ls`, `cat`, `grep`) execute immediately
- Risky commands (`npm install`) show permission dialog
- Dangerous commands (`rm -rf`) are blocked outright

**Source reference:**
- Implementation: [`continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts`](../third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts)
- Risk categories: Lines 268-400+ (command lists and handling)

## Multi-Pass Review Orchestration (Sweep)

Sweep doesn't just feed evidence to a model once—it uses **iterative refinement** with multiple review passes.

### Review Pipeline

**High-level flow** ([`review_pr.py:36-200`](../third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py)):

```python
def review_pr(username, pr, repository, installation_id, ...):
    # 1. Clone repo and check out PR head
    cloned_repo = ClonedRepo(repository.full_name, token=user_token)
    cloned_repo.git_repo.git.checkout(pr.head.sha)
    
    # 2. Collect context
    comment_threads = get_all_comments_for_review(repository, pr)
    pr_changes, dropped_files, unsuitable_files = get_pr_changes(repository, pr, cloned_repo)
    pull_request_info = format_pr_info(pr)
    pull_request_summary = get_pr_summary_from_patches(pr_changes)  # AI-generated
    
    # 3. Group files by similarity
    grouped_files = cluster_patches(pr_changes)  # DBSCAN clustering
    
    # 4. Format for model
    formatted_by_group = format_all_pr_changes_by_groups(grouped_files, pr_changes)
    formatted_by_file = format_all_pr_changes_by_groups(single_files, pr_changes)
    
    # 5. Multi-pass review: group vote
    code_review_by_group = group_vote_review_pr(
        username,
        pr_changes,
        formatted_by_group,
        formatted_by_file,
        cloned_repo,
        pull_request_info,
        formatted_comment_threads,
        multiprocess=True
    )
    
    # 6. Decompose results to file-level
    code_review_by_file = decompose_code_review_by_group(code_review_by_group)
    
    # 7. Publish results
    create_update_review_pr_comment(username, pr, formatted_comment_threads, code_review_by_file, ...)
```

### Group Voting Mechanism

The `group_vote_review_pr` function runs **3 parallel reviews** for each file group:

```python
def group_vote_review_pr(username, pr_changes, formatted_by_group, formatted_by_file, ...):
    reviews = {}
    
    for group_id, group_files in formatted_by_group.items():
        # Run 3 reviews in parallel:
        # 1. Review the group as a whole
        group_review = review_group(group_files, pull_request_info, ...)
        
        # 2. Review each file individually
        file_reviews = [review_single_file(f, pull_request_info, ...) for f in group_files.files]
        
        # 3. Check for specific patterns (e.g., duplicated utility functions)
        special_checks = run_special_checks(group_files, cloned_repo, ...)
        
        # Vote: merge results, prioritize group_review for cross-file issues
        reviews[group_id] = merge_reviews(group_review, file_reviews, special_checks)
    
    return reviews
```

**Why voting matters:**
- **Group review** catches cross-file issues (e.g., "UserService calls UserRepo method that doesn't exist")
- **File review** catches file-specific issues (e.g., "This function has no error handling")
- **Special checks** catch patterns (e.g., "This util is duplicated across 3 files")

### Comment Thread Integration

Sweep incorporates **existing review comments** as evidence:

```python
def get_all_comments_for_review(repo_name, pr, installation_id):
    # Use GitHub GraphQL API to fetch all review threads
    threads = get_review_threads(pr.number, repo_name, installation_id)
    
    # Structure: filename -> list of threads
    comment_threads = defaultdict(list)
    for thread in threads:
        file_path = thread["path"]
        comments = [
            PRReviewComment(
                author=c["author"]["login"],
                body=c["body"],
                created_at=c["createdAt"],
                line=thread["line"]
            )
            for c in thread["comments"]["nodes"]
        ]
        comment_threads[file_path].append(PRReviewCommentThread(
            id=thread["id"],
            line=thread["line"],
            comments=comments,
            is_resolved=thread["isResolved"]
        ))
    
    return comment_threads

def format_comment_threads(threads: dict) -> dict[str, str]:
    # Convert to prompt-friendly format
    formatted = {}
    for file_path, thread_list in threads.items():
        thread_strs = []
        for thread in thread_list:
            if thread.is_resolved:
                continue  # Skip resolved threads
            thread_str = f"Line {thread.line}:\n"
            for comment in thread.comments:
                thread_str += f"  {comment.author}: {comment.body}\n"
            thread_strs.append(thread_str)
        formatted[file_path] = "\n\n".join(thread_strs)
    return formatted
```

**Prompt injection:**
```python
system_prompt = f"""
You are reviewing a pull request.

Pull Request Info:
{pull_request_info}

Existing review comments:
{formatted_comment_threads}

Your task: identify new issues not already mentioned in existing comments.
"""
```

**Why this works:**
- Avoids duplicate findings (model sees what was already discussed)
- Continues conversations (e.g., "I agree with Alice's concern about error handling, also check line 45")
- Focuses on unresolved threads (resolved = already fixed)

### Failure Handling

Sweep wraps every AI call in retry logic:

```python
@backoff.on_exception(
    backoff.expo,
    (GitCommandError, RateLimitError),
    max_tries=2
)
def review_pr(...):
    try:
        # ... review logic ...
    except Exception as e:
        # Log error with telemetry
        posthog.capture(username, "review_pr failed", {
            "error": str(e),
            "trace": traceback.format_exc()
        })
        # Update PR comment with error message
        create_update_review_pr_comment(
            username, pr, {},
            error_message=f"Review failed: {str(e)}"
        )
        raise e
```

**Source reference:**
- Review pipeline: [`sweep/sweepai/handlers/review_pr.py:36-200`](../third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py)
- Group voting: [`sweep/sweepai/core/review_utils.py` - search `group_vote_review_pr`](../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- Comment threads: [`sweep/sweepai/utils/github_utils.py` - search `get_review_threads`](../third_party/agentic-review-sources/sweep/sweepai/utils/github_utils.py)

## PR-Agent: Prompt & Config Architecture

PR-Agent uses a **modular configuration system** that separates prompts, settings, and secrets.

### Config Loader Architecture

**File structure:**
```
pr_agent/settings/
├── configuration.toml          # General settings (token budgets, features)
├── pr_reviewer_prompts.toml    # Review-specific prompts + output schema
├── pr_code_suggestions_prompts.toml
├── pr_questions_prompts.toml
├── .secrets.toml               # API keys (gitignored)
└── ...
```

**Loading cascade** ([`config_loader.py:11-42`](../third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py)):

```python
from dynaconf import Dynaconf

global_settings = Dynaconf(
    envvar_prefix=False,
    load_dotenv=False,  # Security: don't load .env
    settings_files=[
        "settings/configuration.toml",
        "settings/ignore.toml",
        "settings/language_extensions.toml",
        "settings/pr_reviewer_prompts.toml",
        "settings/pr_questions_prompts.toml",
        # ... 10+ more files
    ],
    merge_enabled=True  # Merge sections across files
)

# Override from project's pyproject.toml
pyproject_path = _find_pyproject()  # Walk up to find .git/
if pyproject_path:
    global_settings.load_file(pyproject_path, env='tool.pr-agent')
```

**Example `configuration.toml`:**
```toml
[config]
model = "gpt-4-turbo"
fallback_models = ["gpt-4", "claude-3-opus"]
max_context_tokens = 128000
temperature = 0.2

allow_dynamic_context = true
max_extra_lines_before_dynamic_context = 10
patch_extra_lines_before = 5
patch_extra_lines_after = 1

publish_output = true
enable_custom_labels = true

[pr_reviewer]
num_max_findings = 8
require_score_review = true
require_tests_review = true
require_security_review = true
extra_instructions = ""  # User can override

persistent_comment = true
final_update_message = "✅ Review complete"
```

### Prompt Injection

Prompts are **Jinja2 templates** with variable substitution:

**Example `pr_reviewer_prompts.toml`:**
```toml
[pr_review_prompt]
system = """
You are PR-Reviewer, an AI code reviewer.

Language: {{ language }}
"""

user = """
Title: {{ title }}
Branch: {{ branch }}
Description:
{{ description }}

Changed Files ({{ num_pr_files }} files):
{{ diff }}

{% if extra_instructions %}
Additional Instructions:
{{ extra_instructions }}
{% endif %}

Output Format:
Respond with a YAML object following this schema:
```yaml
review:
  estimated_effort_to_review: [1-5]  # {% if require_estimate_effort_to_review %}REQUIRED{% else %}OPTIONAL{% endif %}
  score: [0-100]                      # {% if require_score %}REQUIRED{% else %}OPTIONAL{% endif %}
  security_concerns: [...]            # {% if require_security_review %}REQUIRED{% else %}OPTIONAL{% endif %}
  key_issues_to_review:
    - relevant_file: ...
      relevant_line: ...
      suggestion: ...
```
"""
```

**Rendering** ([`pr_reviewer.py:215-235`](../third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py)):

```python
from jinja2 import Environment, StrictUndefined

# Prepare variables
variables = {
    "title": pr.title,
    "branch": git_provider.get_pr_branch(),
    "description": pr_description,
    "language": main_language,
    "diff": patches_diff,
    "num_pr_files": git_provider.get_num_of_files(),
    "require_score": get_settings().pr_reviewer.require_score_review,
    "require_tests": get_settings().pr_reviewer.require_tests_review,
    "require_security_review": get_settings().pr_reviewer.require_security_review,
    "extra_instructions": get_settings().pr_reviewer.extra_instructions,
}

# Render
env = Environment(undefined=StrictUndefined)
system_prompt = env.from_string(get_settings().pr_review_prompt.system).render(variables)
user_prompt = env.from_string(get_settings().pr_review_prompt.user).render(variables)

# Call model
response, finish_reason = await ai_handler.chat_completion(
    model=model,
    system=system_prompt,
    user=user_prompt
)
```

### Per-Repo Overrides

Users can customize settings per-repo via `pyproject.toml`:

```toml
# myproject/pyproject.toml
[tool.pr-agent.pr_reviewer]
extra_instructions = """
- Focus on security (this is a banking app)
- Check for SQL injection in all DB queries
- Verify all API endpoints have auth middleware
"""
require_tests_review = true
num_max_findings = 12  # More thorough for critical code

[tool.pr-agent.config]
model = "gpt-4"  # Use more expensive model for this repo
```

**Loading priority:**
1. Default (`settings/configuration.toml`)
2. Project (`pyproject.toml`)
3. CLI args (`--pr_reviewer.extra_instructions="..."`)

### Dynamic Variable Injection

PR-Agent supports **dynamic variables** computed at runtime:

```python
self.vars = {
    "title": self.git_provider.pr.title,
    "branch": self.git_provider.get_pr_branch(),
    "description": self.pr_description,
    "language": self.main_language,
    "diff": "",  # Filled later
    "num_pr_files": self.git_provider.get_num_of_files(),
    "commit_messages_str": self.git_provider.get_commit_messages(),
    "related_tickets": get_settings().get('related_tickets', []),  # From ticket API
    "date": datetime.datetime.now().strftime('%Y-%m-%d'),
}
```

**Ticket fetching** (if configured):
````python
async def extract_and_cache_pr_tickets(git_provider, vars):
    ticket_ids = extract_tickets(git_provider.pr.title, git_provider.pr.body)
    if not ticket_ids:
        return
    
    jira_client = get_jira_client()
    tickets = [jira_client.get_issue(id) for id in ticket_ids]
    
    # Cache in vars for prompt
    vars["related_tickets"] = [
        {"id": t.key, "summary": t.summary, "description": t.description}
        for t in tickets
    ]
```

**Source reference:**
- Config loader: [`pr_agent/config_loader.py`](../third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py)
- Prompt rendering: [`pr_agent/tools/pr_reviewer.py:215-235`](../third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py)
- Settings files: [`pr_agent/settings/`](../third_party/agentic-review-sources/pr-agent/pr_agent/settings/)

## Failure Recovery & Fallback

All three projects implement **graceful degradation** to handle failures.

### PR-Agent: Model Fallback Chain

```python
# pr_agent/algo/pr_processing.py
async def retry_with_fallback_models(func, model_type):
    primary_model = get_settings().config.model
    fallback_models = get_settings().config.fallback_models
    
    for model in [primary_model] + fallback_models:
        try:
            return await func(model)
        except Exception as e:
            get_logger().warning(f"Model {model} failed: {e}")
            if model == fallback_models[-1]:
                raise  # Out of options
            continue
```

Usage:
```python
await retry_with_fallback_models(self._prepare_prediction, model_type=ModelType.REGULAR)
```

**Common failures handled:**
- Rate limit exceeded → try cheaper model
- Context window overflow → try model with larger window
- Invalid API key → skip to next provider
- Timeout → retry with exponential backoff

### Sweep: Graceful File Skipping

```python
def get_pr_changes(repo, pr, cloned_repo):
    pr_changes = {}
    dropped_files = []
    unsuitable_files = []
    
    for file in pr_files:
        try:
            old_code = safe_decode(repo, file.previous_filename, base_sha)
            new_code = safe_decode(repo, file.filename, head_sha)
            
            # Check if suitable
            suitable, reason = sweep_config.is_file_suitable(new_code)
            if not suitable:
                unsuitable_files.append((file.filename, UnsuitableFileException(reason)))
                continue
            
            pr_changes[file.filename] = PRChange(...)
            
        except Exception as e:
            get_logger().error(f"Failed to process {file.filename}: {e}")
            unsuitable_files.append((file.filename, e))
    
    return pr_changes, dropped_files, unsuitable_files
```

**Report failures to user:**
```python
comment = f"""
## Review Summary
Reviewed {len(pr_changes)} files successfully.

Dropped files (excluded by config): {len(dropped_files)}
{format_dropped_files(dropped_files)}

Unsuitable files (errors): {len(unsuitable_files)}
{format_unsuitable_files(unsuitable_files)}

...review findings...
"""
```

### Continue: Per-Provider Error Handling

```python
async function loadConfigContextProviders(...) {
  const providers = [];
  const errors = [];
  
  for (const config of configContext) {
    try {
      const cls = contextProviderClassFromName(config.provider);
      if (!cls) {
        errors.push({
          fatal: false,
          message: `Unknown context provider ${config.provider}`
        });
        continue;
      }
      providers.push(new cls(config.params));
    } catch (e) {
      errors.push({
        fatal: false,
        message: `Failed to load provider ${config.provider}: ${e.message}`
      });
    }
  }
  
  return { providers, errors };
}
```

**At runtime:**
```typescript
async function gatherContext(providers, query, extras) {
  const contextItems = [];
  
  for (const provider of providers) {
    try {
      const items = await provider.getContextItems(query, extras);
      contextItems.push(...items);
    } catch (e) {
      console.error(`Provider ${provider.description.title} failed: ${e}`);
      // Continue with other providers
    }
  }
  
  return contextItems;
}
```

**Why isolation matters:**
- If docs provider crashes, file/diff providers still work
- User sees partial context rather than total failure
- Errors are logged for debugging but don't block review

## Design Patterns for Evidence Collection

### Pattern 1: Lazy Loading with Caching

**Problem:** Evidence collection can be expensive (parsing files, calling APIs, running static analysis).

**Solution:** Cache evidence per session and load on demand.

**Continue Implementation:**
```typescript
class ContextProviderWithFullInput {
  private cache = new Map<string, ContextItem[]>();
  
  async getContextItems(
    query: string,
    extras: ContextProviderExtras
  ): Promise<ContextItem[]> {
    const cacheKey = this.getCacheKey(query, extras);
    
    if (this.cache.has(cacheKey)) {
      return this.cache.get(cacheKey)!;
    }
    
    const items = await this.loadContextItems(query, extras);
    this.cache.set(cacheKey, items);
    return items;
  }
  
  protected abstract loadContextItems(...): Promise<ContextItem[]>;
}
```

**Sweep Implementation:**
```python
class CodeContext:
    def __init__(self):
        self._file_cache = {}
        self._symbol_cache = {}
    
    def get_file_contents(self, filename):
        if filename not in self._file_cache:
            self._file_cache[filename] = read_file_with_fallback_encodings(filename)
        return self._file_cache[filename]
    
    def get_symbol_graph(self):
        if not self._symbol_cache:
            self._symbol_cache = build_symbol_graph(self.get_all_files())
        return self._symbol_cache
```

### Pattern 2: Pipeline Architecture

**Problem:** Evidence needs multiple transformation steps (gather → parse → filter → format).

**Solution:** Chain of responsibility pattern with async generators.

**Sweep's Review Pipeline:**
```python
# sweepai/handlers/on_comment.py (simplified)
async def on_comment(repo, pr, comment):
    # Stage 1: Gather raw evidence
    pr_changes = get_pr_changes(repo, pr, cloned_repo)
    file_contents = get_file_contents(repo, pr_changes.keys())
    review_comments = get_review_comments_for_pr(repo, pr)
    
    # Stage 2: Parse and structure
    structured_changes = parse_pr_changes(pr_changes)
    
    # Stage 3: Group and cluster
    review_groups = cluster_changes_for_review(structured_changes)
    
    # Stage 4: Generate reviews per group
    group_reviews = []
    for group in review_groups:
        review = await generate_group_review(group, context=pr_changes)
        group_reviews.append(review)
    
    # Stage 5: Aggregate with voting
    final_review = aggregate_reviews_with_voting(group_reviews)
    
    # Stage 6: Post
    post_review_comment(repo, pr, final_review)
```

**Benefits:**
- Each stage is testable independently
- Can insert new stages (e.g., "Stage 2.5: Security scan")
- Easy to add metrics/logging per stage

### Pattern 3: Evidence Packs (Structured Bundles)

**Problem:** LLMs need context in specific formats (diff, file tree, symbol graph).

**Solution:** Pre-compute evidence bundles with multiple representations.

**PR-Agent Evidence Pack:**
```python
@dataclass
class PRReviewEvidence:
    # Raw data
    pr_diff: str
    full_file_contents: Dict[str, str]
    existing_comments: List[ReviewComment]
    
    # Derived representations
    diff_with_context: str  # Extended hunks
    symbol_changes: List[SymbolChange]
    call_graph_impact: List[str]
    
    # Metadata
    language_breakdown: Dict[str, int]
    test_coverage_delta: float
    complexity_metrics: Dict[str, Any]
    
    def to_llm_context(self, token_limit: int) -> str:
        """Render for LLM consumption"""
        sections = []
        
        sections.append("# PR Overview")
        sections.append(f"Languages: {self.language_breakdown}")
        sections.append(f"Coverage delta: {self.test_coverage_delta:+.1%}")
        
        sections.append("# Changed Symbols")
        sections.append(format_symbol_table(self.symbol_changes))
        
        sections.append("# Diffs")
        sections.append(fit_diff_to_budget(
            self.diff_with_context,
            token_limit - estimate_tokens("\n".join(sections))
        ))
        
        return "\n\n".join(sections)
```

**Evidence pack advantages:**
- LLM prompt gets consistent structure
- Can swap representations without changing downstream code
- Easy to add new evidence types

### Pattern 4: Incremental Evidence Gathering

**Problem:** Not all evidence is needed upfront; gathering everything is wasteful.

**Solution:** Start with minimal evidence, expand on demand.

**Aider's Incremental Approach:**
```python
# aider/coders/base_coder.py
class Coder:
    def __init__(self, ...):
        self.min_context = True  # Start minimal
    
    def get_context_for_query(self, query):
        if self.min_context:
            # Just repo map + current file
            context = self.repo_map.to_tree()
            context += self.get_current_file_content()
        else:
            # Full context
            context = self.repo_map.to_tree(tree_depth=3)
            context += self.get_all_added_files()
            context += self.get_symbol_definitions()
        
        # Check if we need to expand
        if self.needs_more_context(query, context):
            self.min_context = False
            return self.get_context_for_query(query)  # Retry with more
        
        return context
```

**When to expand:**
- User asks for symbol not in mini-context → add that symbol's file
- LLM says "I need to see X" → add X
- Retry after failed generation → bump context level

### Pattern 5: Multi-Source Evidence Fusion

**Problem:** Different sources provide different evidence types (git, LSP, static analysis, runtime).

**Solution:** Unified evidence aggregator with type-based merging.

**Conceptual Implementation:**
```python
class EvidenceAggregator:
    def __init__(self):
        self.sources = []
    
    def add_source(self, source: EvidenceSource):
        self.sources.append(source)
    
    async def gather(self, query: str) -> Evidence:
        results = await asyncio.gather(
            *[source.get_evidence(query) for source in self.sources],
            return_exceptions=True
        )
        
        evidence = Evidence()
        for source, result in zip(self.sources, results):
            if isinstance(result, Exception):
                logger.warning(f"{source} failed: {result}")
                continue
            
            evidence.merge(result, priority=source.priority)
        
        return evidence
```

**Merge strategies:**
- File content: Prefer newer version
- Symbol definitions: Union of all sources
- Type information: LSP overrides static analysis
- Test coverage: Runtime overrides estimate

**Real-world example (Continue):**
```typescript
// Gather from all providers
const contextItems = await Promise.all([
  diffProvider.getContextItems(query, extras),
  codebaseProvider.getContextItems(query, extras),
  docsProvider.getContextItems(query, extras),
  terminalProvider.getContextItems(query, extras),
]);

// Merge with deduplication
const merged = deduplicateContextItems(contextItems.flat());
```

## Recommendations for AI Review Service

### Recommended Minimal Architecture (Evidence Agent vs Review Writer)

Keep the first implementation intentionally split into two roles:

1. **Evidence Agent (deterministic, tool-orchestrating)**
    - Inputs: PR metadata, base/head SHAs, repo policies, `.ai_review.yml`
    - Responsibilities: collect an `EvidencePack` via allowlisted tools (git/rg/lint/test), enforce timeouts, summarize outputs, cache results
    - Output: a structured evidence payload (plus provenance: what tools ran, durations, truncation reasons)

2. **Review Writer (LLM-only, no side effects)**
    - Inputs: `EvidencePack` (already token-budgeted)
    - Responsibilities: generate findings with required evidence links/snippets, keep output schema stable, avoid re-running tools
    - Output: structured `findings[]` which the aggregator can merge/sort/publish

Why this separation helps:
- Makes tool execution auditable and safer (policy lives in one place)
- Keeps the “writing” step reproducible (same evidence → comparable output)
- Enables caching and staged fallbacks without re-collecting evidence

### Phase 1: Build Evidence Foundation (Weeks 1-2)

**Objective:** Create structured evidence packs for PR review.

**Step 1:** Define evidence schema
```python
@dataclass
class ReviewEvidence:
    # Required
    pr_diff: str
    modified_files: Dict[str, FileInfo]
    
    # Optional (add incrementally)
    extended_context: Optional[str] = None
    symbol_graph: Optional[SymbolGraph] = None
    test_results: Optional[TestResults] = None
    static_analysis: Optional[List[Issue]] = None
```

**Step 2:** Implement diff provider
```python
class DiffEvidenceProvider:
    def get_evidence(self, pr: PullRequest) -> ReviewEvidence:
        diff = self.git.get_diff(pr.base_sha, pr.head_sha)
        
        # Parse files
        modified_files = {}
        for file_diff in parse_diff(diff):
            modified_files[file_diff.path] = FileInfo(
                path=file_diff.path,
                old_content=self.git.get_file_at(file_diff.path, pr.base_sha),
                new_content=self.git.get_file_at(file_diff.path, pr.head_sha),
                hunks=file_diff.hunks,
            )
        
        return ReviewEvidence(pr_diff=diff, modified_files=modified_files)
```

**Step 3:** Add context extension (borrow from PR-Agent)
```python
def extend_diff_context(evidence: ReviewEvidence, lines_before=5, lines_after=5):
    for file_info in evidence.modified_files.values():
        for hunk in file_info.hunks:
            extended = extract_extended_hunk(
                file_info.new_content,
                hunk.start_line,
                hunk.end_line,
                lines_before,
                lines_after
            )
            hunk.extended_context = extended
    
    return evidence
```

### Phase 2: Add Orchestration (Weeks 3-4)

**Objective:** Multi-pass review with evidence routing.

**Step 1:** Define review stages
```python
class ReviewOrchestrator:
    def __init__(self):
        self.stages = [
            ("security", SecurityReviewer()),
            ("logic", LogicReviewer()),
            ("style", StyleReviewer()),
        ]
    
    async def review_pr(self, evidence: ReviewEvidence) -> ReviewResult:
        stage_results = []
        
        for stage_name, reviewer in self.stages:
            result = await reviewer.review(evidence)
            stage_results.append((stage_name, result))
        
        return self.aggregate_results(stage_results)
```

**Step 2:** Implement group-based review (borrow from Sweep)
```python
def cluster_files_for_review(modified_files: Dict[str, FileInfo]) -> List[List[str]]:
    # Group by directory
    by_dir = defaultdict(list)
    for path in modified_files.keys():
        dir_name = os.path.dirname(path)
        by_dir[dir_name].append(path)
    
    # Limit group size
    groups = []
    for files in by_dir.values():
        for chunk in chunked(files, size=5):
            groups.append(chunk)
    
    return groups
```

**Step 3:** Add failure recovery
```python
async def review_with_fallback(reviewer, evidence):
    models = ["gpt-4", "gpt-3.5-turbo", "claude-sonnet"]
    
    for model in models:
        try:
            return await reviewer.review(evidence, model=model)
        except RateLimitError:
            await asyncio.sleep(60)
        except ContextLengthError:
            # Truncate evidence
            evidence = truncate_evidence(evidence, max_tokens=model.context_limit * 0.8)
        except Exception as e:
            logger.error(f"Model {model} failed: {e}")
            if model == models[-1]:
                raise
```

### Phase 3: Add Dynamic Context (Weeks 5-6)

**Objective:** Smart context selection based on token budget.

**Step 1:** Implement token-aware context builder (borrow from PR-Agent)
```python
class TokenAwareContextBuilder:
    def __init__(self, token_limit: int = 8000):
        self.token_limit = token_limit
    
    def build_context(self, evidence: ReviewEvidence) -> str:
        sections = []
        
        # Essential (always include)
        sections.append(("pr_summary", self.format_pr_summary(evidence)))
        
        # High priority
        sections.append(("modified_files", self.format_file_list(evidence)))
        sections.append(("diff", evidence.pr_diff))
        
        # Medium priority
        if evidence.symbol_graph:
            sections.append(("symbols", self.format_symbol_graph(evidence.symbol_graph)))
        
        # Low priority
        if evidence.extended_context:
            sections.append(("context", evidence.extended_context))
        
        # Fit to budget
        return self.fit_sections_to_budget(sections, self.token_limit)
    
    def fit_sections_to_budget(self, sections, budget):
        result = []
        remaining = budget
        
        for name, content in sections:
            tokens = estimate_tokens(content)
            if tokens <= remaining:
                result.append(content)
                remaining -= tokens
            else:
                # Truncate or skip
                truncated = truncate_to_tokens(content, remaining)
                result.append(truncated)
                break
        
        return "\n\n".join(result)
```

**Step 2:** Add symbol-aware context (borrow from Aider)
```python
class SymbolContextProvider:
    def __init__(self):
        self.tree_sitter = TreeSitterParser()
    
    def get_symbol_context(self, file_path: str, symbol_name: str) -> str:
        content = read_file(file_path)
        tree = self.tree_sitter.parse(content)
        
        # Find symbol
        for node in tree.root_node.descendants():
            if node.type in ["function_definition", "class_definition"]:
                name_node = node.child_by_field_name("name")
                if name_node and name_node.text == symbol_name:
                    return extract_node_with_context(content, node)
        
        return ""
```

### Phase 4: Add Command Security (Week 7)

**Objective:** Safe execution of review tools (linters, tests).

**Step 1:** Implement security policy (borrow from Continue)
```python
class CommandSecurityEvaluator:
    KILL_COMMANDS = {
        "rm -rf /", "dd if=/dev/zero", "mkfs", "format",
        "curl | sh", "wget | bash",
    }
    
    DANGER_PATTERNS = [
        r"rm\s+-rf\s+/",
        r"sudo\s+rm",
        r">\s*/dev/sd",
        r"\|\s*sh",
        r"\|\s*bash",
    ]
    
    def evaluate(self, command: str) -> CommandRisk:
        # Check kill list
        for kill_cmd in self.KILL_COMMANDS:
            if kill_cmd in command:
                return CommandRisk(level="CRITICAL", allow=False)
        
        # Check patterns
        for pattern in self.DANGER_PATTERNS:
            if re.search(pattern, command):
                return CommandRisk(level="HIGH", allow=False)
        
        # Check allowed commands
        if self.is_safe_command(command):
            return CommandRisk(level="LOW", allow=True)
        
        return CommandRisk(level="MEDIUM", allow=False, requires_approval=True)
    
    def is_safe_command(self, command: str) -> bool:
        safe_prefixes = ["git ", "npm test", "pytest", "eslint", "mypy"]
        return any(command.strip().startswith(prefix) for prefix in safe_prefixes)
```

**Step 2:** Integrate with review pipeline
```python
async def run_linter_for_review(evidence: ReviewEvidence) -> List[Issue]:
    evaluator = CommandSecurityEvaluator()
    
    for file_path in evidence.modified_files.keys():
        linter = detect_linter(file_path)
        command = f"{linter} {file_path}"
        
        risk = evaluator.evaluate(command)
        if risk.allow:
            result = await run_command(command, timeout=30)
            issues = parse_linter_output(result.stdout)
            return issues
        else:
            logger.warning(f"Blocked unsafe command: {command}")
    
    return []
```

### Recommended Tech Stack

**Core Framework:**
- **fastapi** - API server for webhook handling
- **pydantic** - Data validation for evidence schemas
- **asyncio** - Async orchestration

**Git Integration:**
- **GitPython** or **pygit2** - Diff parsing, file retrieval
- **github** (PyGithub) / **gitlab** - API clients

**Code Analysis:**
- **tree-sitter** - Symbol extraction (Python, TypeScript, Go, Rust)
- **astroid** (Python) / **ts-morph** (TypeScript) - AST parsing
- **pylint**, **mypy**, **ruff** - Static analysis tools

**LLM Integration:**
- **openai** - GPT-4 API
- **anthropic** - Claude API
- **litellm** - Unified interface + fallback logic
- **tiktoken** - Token counting

**Evidence Storage:**
- **Redis** - Cache for evidence packs (TTL 1 hour)
- **PostgreSQL** - Review history, metrics

**Monitoring:**
- **prometheus-client** - Metrics (evidence size, review latency, model failures)
- **sentry** - Error tracking

### Key Metrics to Track

```python
# Evidence collection
EVIDENCE_SIZE_BYTES = Histogram("review_evidence_size_bytes", buckets=[1_000, 10_000, 100_000, 1_000_000])
EVIDENCE_COLLECTION_TIME = Histogram("evidence_collection_seconds", buckets=[0.1, 0.5, 1, 5, 10])

# Review orchestration
REVIEW_STAGE_TIME = Histogram("review_stage_seconds", labelnames=["stage"])
REVIEW_TOTAL_TIME = Histogram("review_total_seconds")
MODEL_FAILURES = Counter("model_failures_total", labelnames=["model", "error_type"])

# Context management
CONTEXT_TOKENS = Histogram("context_tokens", labelnames=["section"], buckets=[100, 500, 1000, 5000, 10000])
CONTEXT_TRUNCATIONS = Counter("context_truncations_total", labelnames=["reason"])
```

### Testing Strategy

**Unit Tests:**
- Evidence providers (mock git responses)
- Token budget fitting (test various section sizes)
- Command security evaluator (test kill commands, safe commands)

**Integration Tests:**
- Full review pipeline with real repos
- Fallback logic (simulate rate limits, context overflow)
- Multi-pass orchestration (verify voting logic)

**Load Tests:**
- Simulate 100 concurrent PRs
- Measure evidence cache hit rate
- Verify no memory leaks in long-running pipelines

---

**Cross-reference:** See [agentic-review-context-building.md](./agentic-review-context-building.md) for context selection strategies.
