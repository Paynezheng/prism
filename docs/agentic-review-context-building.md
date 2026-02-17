# Agentic Review: Context Building Patterns

> Based on source code analysis of PR-Agent, Sweep, Continue, and Aider (see [oss-repos-lock.md](oss-repos-lock.md) for pinned versions).

## Table of Contents

1. [Overview](#overview)
2. [Context Building Approaches](#context-building-approaches)
3. [PR-Agent: Dynamic Context & Token-Aware Compression](#pr-agent-dynamic-context--token-aware-compression)
4. [Sweep: Patch Grouping & Annotation](#sweep-patch-grouping--annotation)
5. [Aider: Repo Map & Symbol Ranking](#aider-repo-map--symbol-ranking)
6. [Continue: Configurable Context Providers](#continue-configurable-context-providers)
7. [Comparison & Design Patterns](#comparison--design-patterns)
8. [Recommendations for AI Review Service](#recommendations-for-ai-review-service)

---

## Overview

**Context building** is the foundation of effective AI code review: transforming raw code changes into rich, structured evidence that helps the model understand *why* the change happened and *what* it might break.

Traditional approaches feed pure diffs to LLMs, but this lacks crucial context:
- **No surrounding code** → model doesn't know the enclosing function/class
- **No symbol references** → can't tell if a change affects callers elsewhere
- **No repository structure** → misses relevant interfaces or tests
- **Token budget constraints** → large PRs overflow context windows

Advanced agentic review systems solve this by:
1. **Extending hunks** with surrounding context (PR-Agent, Sweep)
2. **Building symbol graphs** to find relevant code outside the diff (Aider)
3. **Modularizing context providers** for different sources (Continue)
4. **Token-aware compression** to fit within model limits

This document analyzes **four distinct approaches** to context building, extracting reusable patterns for building your own AI review service.

## Context Building Approaches

Four distinct strategies emerge from analyzing these projects:

### 1. Diff-Centric Context (PR-Agent, Sweep)
- **Core idea**: Start with the PR diff, extend each hunk with extra lines before/after
- **Key capability**: "Dynamic context" – search backwards to find enclosing function headers
- **Token management**: Adaptive fitting with priority ordering (modified > added > deleted)
- **Best for**: Pull request review where changes are already identified

### 2. Symbol-Graph Context (Aider)
- **Core idea**: Build a repo-wide map of definitions and references using tree-sitter
- **Key capability**: PageRank-style ranking to surface most-relevant symbols given chat history
- **Token management**: Fixed budget (1/8 of context window), fill with top-ranked tags
- **Best for**: Chat-based coding where changes aren't predefined

### 3. Provider-Based Context (Continue)
- **Core idea**: Pluggable context providers (File, Diff, Terminal, Problems, Rules, Docs)
- **Key capability**: Unified interface with IDE integration (selectedCode, embeddingsProvider, reranker)
- **Token management**: Per-provider budgets, configurable in YAML
- **Best for**: IDE agents that need diverse context sources

### 4. Hybrid Approaches
Real systems often combine these:
- PR-Agent uses diff extension **+** ticket context fetching
- Sweep uses diff grouping **+** existing comment threads
- Continue offers diff provider **+** docs provider **+** custom providers

**Selection criteria for your use case:**
| Approach          | When to use                                      | Complexity | Token efficiency |
|-------------------|--------------------------------------------------|------------|------------------|
| Diff-centric      | Reviewing known changes (PRs)                    | Low        | High             |
| Symbol-graph      | Exploring large repos, chat-based coding         | Medium     | Medium           |
| Provider-based    | IDE integration, multi-source context            | High       | High (if tuned)  |

## PR-Agent: Dynamic Context & Token-Aware Compression

PR-Agent's context building is a **two-phase pipeline**:
1. **Extend each hunk** with surrounding lines (configurable + dynamic)
2. **Compress to fit token budget** via adaptive prioritization

### Hunk Extension with Dynamic Context

**Configuration:**
```toml
# pr_agent/settings/configuration.toml
allow_dynamic_context = true
max_extra_lines_before_dynamic_context = 10  # search up to 10 lines for function header
patch_extra_lines_before = 5                  # base context lines before hunk
patch_extra_lines_after = 1                   # base context lines after hunk
```

**Algorithm** ([`git_patch_processing.py:56-160`](../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py)):

```python
def process_patch_lines(patch_str, original_file_str, 
                        patch_extra_lines_before, patch_extra_lines_after, 
                        new_file_str=""):
    allow_dynamic_context = get_settings().config.allow_dynamic_context
    patch_extra_lines_before_dynamic = get_settings().config.max_extra_lines_before_dynamic_context
    
    # For each hunk starting at line `start1`:
    # 1. Add base context: lines [start1 - patch_extra_lines_before : start1]
    # 2. If dynamic context enabled:
    #    - Search backwards in lines [start1 - 10 : start1] for section_header (from @@ line)
    #    - If found AND old/new match: extend context to include that header
    # 3. Verify old/new extra lines match; if not, truncate to common suffix
```

**Key insight**: The `section_header` from the `@@ ... @@ function_name` line guides where to stop searching backwards. This ensures you get the enclosing function/class definition without including unrelated code.

**Example**:
```diff
@@ -45,3 +45,4 @@ def calculate_price(item):
     price = item.base_price
+    price *= item.quantity  # NEW LINE
     return apply_tax(price)
```

Dynamic context will:
1. See `section_header = "def calculate_price(item)"`
2. Search backwards from line 45
3. Find the function def at line 43
4. Include lines 43-45 as context (instead of just line 44)

**Source reference:**
- Implementation: [`pr_agent/algo/git_patch_processing.py:56-160`](../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py)
- Config: [`pr_agent/settings/configuration.toml:38-41`](../third_party/agentic-review-sources/pr-agent/pr_agent/settings/configuration.toml)

---

### Token-Budget Fitting

After extending hunks, PR-Agent uses **adaptive compression** to fit the model's context window.

**Algorithm** ([`pr_processing.py:94-140`](../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py)):

```python
def get_pr_diff(git_provider, token_handler, model, ...):
    # 1. Extend all patches
    patches_extended, total_tokens, _ = pr_generate_extended_diff(...)
    
    # 2. If under soft threshold, return as-is
    if total_tokens + OUTPUT_BUFFER_TOKENS_SOFT_THRESHOLD < get_max_tokens(model):
        return "\n".join(patches_extended)
    
    # 3. Over limit: compress via priority ordering
    #    Priority: modified > added > deleted
    #    Within each category: sort by num_tokens DESC (largest files first)
    
    # 4. Iteratively add patches until budget exhausted
    max_tokens = get_max_tokens(model) - OUTPUT_BUFFER_TOKENS_HARD_THRESHOLD
    curr_token = prompt_tokens
    final_diff = []
    
    for patch in sorted_patches:
        if curr_token + patch_tokens <= max_tokens:
            final_diff.append(patch)
            curr_token += patch_tokens
        else:
            break  # stop adding full patches
    
    # 5. For remaining files, add just filenames to "Additional modified files:" section
    remaining_files = [f for f in all_files if f not in final_diff]
    added_list_str = "\n".join(f"- {fname}" for fname in remaining_files if is_added(fname))
    final_diff += clip_tokens(added_list_str, max_tokens - curr_token)
    
    return final_diff
```

**Token thresholds:**
- **Soft threshold** (1500 tokens): Prefer to stay under this; if exceeded, trigger compression
- **Hard threshold** (1000 tokens): Reserve for model output

**Prioritization rationale:**
1. **Modified files** are most likely to introduce bugs (existing logic changed)
2. **Added files** might have issues but don't break existing code
3. **Deleted files** rarely need review (can be listed by name only)

**Source reference:**
- Implementation: [`pr_agent/algo/pr_processing.py:41-145`](../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py)
- Token utils: [`pr_agent/algo/utils.py:991-1008`](../third_party/agentic-review-sources/pr-agent/pr_agent/algo/utils.py)

## Sweep: Patch Grouping & Annotation

Sweep's context building focuses on **structured representation** and **intelligent grouping** before feeding to the model.

### PRChange Structure

Sweep transforms GitHub file diffs into `PRChange` objects with rich metadata:

```python
# sweepai/dataclasses/codereview.py
@dataclass
class Patch:
    file_name: str
    old_start: int      # hunk starts at line X in old file
    old_count: int      # hunk spans Y lines in old file
    new_start: int
    new_count: int
    changes: str        # the actual diff text

@dataclass
class PRChange:
    file_name: str
    diff: str           # raw unified diff
    old_code: str       # full old file content
    new_code: str       # full new file content
    status: str         # "added" | "modified" | "removed" | "renamed"
    patches: list[Patch]         # split diff into hunks
    annotations: list[str]       # AI-generated summaries per patch
```

**Construction** ([`review_utils.py:96-205`](../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)):

```python
def get_pr_changes(repo, pr, cloned_repo):
    comparison = repo.compare(pr.base.sha, pr.head.sha)
    
    for file in comparison.files:
        # 1. Fetch old/new file contents from git
        old_code = safe_decode(repo, file.previous_filename, pr.base.sha)
        new_code = safe_decode(repo, file.filename, pr.head.sha)
        
        # 2. Split diff into patches (hunks)
        patches = split_diff_into_patches(file.patch, file.filename)
        
        # 3. Generate annotations (one per patch)
        annotations = get_diff_annotations(
            source_code=new_code,
            diffs=[p.changes for p in patches],
            file_name=file.filename
        )
        
        # 4. Filter unsuitable files (binary, generated, too large)
        suitable, reason = sweep_config.is_file_suitable(new_code)
        if not suitable:
            unsuitable_files.append((file.filename, reason))
            continue
        
        pr_changes[file.filename] = PRChange(...)
    
    return pr_changes, dropped_files, unsuitable_files
```

**Key difference from PR-Agent**: Sweep stores **full file contents** (not just extended hunks), enabling smarter pruning and summarization downstream.

---

### Clustering & Summarization

After building `PRChange` objects, Sweep **groups related files** to review them together.

**Clustering** ([`review_utils.py` - `cluster_patches`](../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)):

```python
def cluster_patches(pr_changes: dict[str, PRChange]) -> dict[str, list[str]]:
    # 1. Embed each file's changes using cosine similarity
    embeddings = embed_text_array([change.diff for change in pr_changes.values()])
    
    # 2. DBSCAN clustering on embedding space
    clustering = DBSCAN(eps=0.3, min_samples=1, metric='cosine').fit(embeddings)
    
    # 3. Group files by cluster ID
    grouped_files = defaultdict(list)
    for file_name, cluster_id in zip(pr_changes.keys(), clustering.labels_):
        grouped_files[f"group_{cluster_id}"].append(file_name)
    
    return grouped_files
```

**Format for model** ([`review_utils.py` - `format_all_pr_changes_by_groups`](../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)):

```python
def format_all_pr_changes_by_groups(grouped_files, pr_changes):
    formatted = {}
    for group_id, file_list in grouped_files.items():
        # For each group, build a combined view:
        group_content = []
        for file_name in file_list:
            pr_change = pr_changes[file_name]
            # Smart pruning: only include changed regions + 10 lines context
            pruned_code = smart_prune_file_based_on_patches(
                pr_change.new_code, 
                pr_change.patches, 
                context_lines=10
            )
            group_content.append({
                "file_name": file_name,
                "patches": pr_change.patches,
                "annotations": pr_change.annotations,
                "pruned_code": pruned_code
            })
        
        formatted[group_id] = GroupedFilesForReview(files=group_content)
    
    return formatted
```

**Why grouping matters:**
- Reviewing `UserService.java` + `UserRepository.java` together is more effective than in isolation
- Allows multi-pass review: group vote → detailed checks
- Reduces token usage by pruning unrelated code

**Source reference:**
- PRChange construction: [`sweepai/core/review_utils.py:96-205`](../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- Clustering: [`sweepai/core/review_utils.py` - search `DBSCAN`](../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- Smart pruning: [`sweepai/core/review_utils.py` - `smart_prune_file_based_on_patches`](../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)

## Aider: Repo Map & Symbol Ranking

Aider takes a radically different approach: instead of focusing on diffs, it builds a **repo-wide symbol graph** and surfaces the most relevant definitions based on chat context.

### Tree-Sitter Tag Extraction

**Step 1: Parse files with tree-sitter**

For each file in the repo, Aider uses **language-specific queries** to extract definitions and references:

```python
# aider/repomap.py:267-330
def get_tags_raw(self, fname, rel_fname):
    lang = filename_to_lang(fname)  # e.g., "python", "typescript"
    language = get_language(lang)
    parser = get_parser(lang)
    
    # Load tree-sitter query (e.g., queries/python/tags.scm)
    query_scm = get_scm_fname(lang).read_text()
    
    # Parse file and run query
    code = self.io.read_text(fname)
    tree = parser.parse(bytes(code, "utf-8"))
    captures = Query(language, query_scm).captures(tree.root_node)
    
    # Extract tags
    for node, tag in captures:
        if tag.startswith("name.definition."):
            kind = "def"
        elif tag.startswith("name.reference."):
            kind = "ref"
        else:
            continue
        
        yield Tag(
            rel_fname=rel_fname,
            fname=fname,
            name=node.text.decode("utf-8"),
            kind=kind,
            line=node.start_point[0]
        )
```

**Example tags extracted from Python:**
```python
# File: api/users.py
def create_user(name):     # → Tag(name="create_user", kind="def", line=10)
    user = User(name)      # → Tag(name="User", kind="ref", line=11)
    db.save(user)          # → Tag(name="save", kind="ref", line=12)
    return user
```

**Caching**: Tags are cached in `.aider.tags.cache.v4/` with mtime tracking to avoid re-parsing unchanged files.

---

### PageRank-Based Symbol Ranking

**Step 2: Build a directed graph**

```python
# aider/repomap.py:360-520
def get_ranked_tags(self, chat_fnames, other_fnames, mentioned_fnames, mentioned_idents):
    import networkx as nx
    
    defines = defaultdict(set)      # symbol → set of files defining it
    references = defaultdict(list)  # symbol → list of files referencing it
    
    # Build graph: for each symbol, add edges from referencer → definer
    G = nx.MultiDiGraph()
    
    for ident in common_symbols:
        definers = defines[ident]
        referencers = Counter(references[ident])
        
        for referencer, num_refs in referencers.items():
            for definer in definers:
                weight = calculate_weight(ident, num_refs, ...)
                G.add_edge(referencer, definer, weight=weight, ident=ident)
```

**Weight calculation heuristics:**
```python
weight = base_weight
if ident in mentioned_idents:
    weight *= 10                    # User explicitly mentioned this symbol
if is_snake_case(ident) and len(ident) >= 8:
    weight *= 10                    # Long descriptive names are important
if ident.startswith("_"):
    weight *= 0.1                   # Private symbols less important
if len(defines[ident]) > 5:
    weight *= 0.1                   # Common symbols (e.g., "name") less useful
if referencer in chat_fnames:
    weight *= 50                    # References from chat files are critical
```

**Step 3: PageRank with personalization**

```python
# Personalization vector: boost files in chat or mentioned by user
personalization = {}
for fname in chat_fnames:
    personalization[fname] = 100 / len(all_fnames)
for fname in mentioned_fnames:
    personalization[fname] = 100 / len(all_fnames)

# Run PageRank
ranked = nx.pagerank(G, weight="weight", personalization=personalization)

# Distribute rank from each node to its outgoing edges
ranked_definitions = defaultdict(float)
for src in G.nodes:
    src_rank = ranked[src]
    total_weight = sum(data["weight"] for _, _, data in G.out_edges(src, data=True))
    for _, dst, data in G.out_edges(src, data=True):
        rank = src_rank * data["weight"] / total_weight
        ranked_definitions[(dst, data["ident"])] += rank

# Sort by rank
ranked_definitions = sorted(ranked_definitions.items(), reverse=True, key=lambda x: x[1])
```

**Step 4: Render top-ranked symbols**

```python
def get_repo_map(self, chat_files, other_files, mentioned_fnames, mentioned_idents):
    ranked_tags = self.get_ranked_tags(...)
    
    # Budget: 1/8 of context window (e.g., 16K tokens for 128K model)
    max_map_tokens = min(
        self.max_context_window // 8,
        self.max_map_tokens
    )
    
    # Fill with top-ranked tags until budget exhausted
    map_content = []
    tokens_used = 0
    for tag in ranked_tags:
        tag_str = f"{tag.fname}:{tag.line} {tag.kind} {tag.name}"
        tag_tokens = self.token_count(tag_str)
        if tokens_used + tag_tokens > max_map_tokens:
            break
        map_content.append(tag_str)
        tokens_used += tag_tokens
    
    return "\n".join(map_content)
```

**Example output:**
```
api/users.py:10 def create_user
api/users.py:23 def update_user
models/user.py:5 class User
models/user.py:12 def save
```

**Why this works:**
- Symbols frequently referenced from chat files bubble to the top
- Long, descriptive names (e.g., `calculate_discount_for_enterprise_customer`) rank higher
- Common utility functions (e.g., `get`, `set`) rank lower

**Source reference:**
- Tag extraction: [`aider/repomap.py:267-330`](../third_party/agentic-review-sources/aider/aider/repomap.py)
- Graph ranking: [`aider/repomap.py:360-555`](../third_party/agentic-review-sources/aider/aider/repomap.py)
- Token budget: [`aider/models.py:767-774`](../third_party/agentic-review-sources/aider/aider/models.py)

## Continue: Configurable Context Providers

Continue uses a **plugin-style architecture** where different context sources implement a unified interface.

### Provider Interface & Extras

**Core interface** ([`core/index.d.ts:191-220`](../third_party/agentic-review-sources/continue/core/index.d.ts)):

```typescript
export interface ContextProviderDescription {
  title: ContextProviderName;          // "file", "diff", "terminal", ...
  displayTitle: string;                // Human-readable name
  description: string;
  type: "normal" | "query" | "submenu";
  dependsOnIndexing?: "chunk" | "embeddings" | "fullTextSearch" | "codeSnippets";
}

export interface ContextProviderExtras {
  config: ContinueConfig;
  fullInput: string;                   // User's prompt
  embeddingsProvider: ILLM | null;     // For semantic search
  reranker: ILLM | null;               // For ranking retrieved chunks
  llm: ILLM;                           // Main model
  ide: IDE;                            // VS Code / JetBrains API
  selectedCode: RangeInFile[];         // Currently selected code in editor
  fetch: FetchFunction;                // For HTTP requests (docs, APIs)
  isInAgentMode: boolean;
}

// Each provider implements:
interface IContextProvider {
  get description(): ContextProviderDescription;
  
  getContextItems(
    query: string,
    extras: ContextProviderExtras
  ): Promise<ContextItem[]>;
}
```

**Context items returned:**
```typescript
interface ContextItem {
  name: string;           // e.g., "src/api.ts"
  description: string;    // Brief summary
  content: string;        // The actual context
  editing?: boolean;      // Files that will be modified
}
```

---

### Default Providers Assembly

**Auto-loaded providers** ([`loadContextProviders.ts:21-91`](../third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts)):

```typescript
export function loadConfigContextProviders(
  configContext: AssistantConfig["context"],
  hasDocs: boolean,
  ideType: IdeType
): { providers: IContextProvider[]; errors: ConfigValidationError[] } {
  
  // 1. Default providers (always available)
  const defaultProviders = [
    new FileContextProvider({}),           // @file
    new CurrentFileContextProvider({}),    // @currentFile
    new DiffContextProvider({}),           // @diff
    new TerminalContextProvider({}),       // @terminal
    new ProblemsContextProvider({}),       // @problems
    new RulesContextProvider({}),          // @rules
  ];
  
  // 2. Load additional providers from config.yaml
  for (const config of configContext) {
    const cls = contextProviderClassFromName(config.provider);
    providers.push(new cls({
      name: config.name,
      ...config.params
    }));
  }
  
  // 3. Merge: user config overrides defaults
  for (const defaultProvider of defaultProviders) {
    if (!providers.find(p => p.description.title === defaultProvider.description.title)) {
      providers.push(defaultProvider);
    }
  }
  
  // 4. Add docs provider if embeddings configured
  if (hasDocs && !providers.some(cp => cp.description.title === "docs")) {
    providers.push(new DocsContextProvider({}));
  }
  
  // 5. Filter unsupported providers (JetBrains doesn't support @terminal, @problems)
  if (ideType === "jetbrains") {
    providers = providers.filter(pv => 
      pv.description.title !== "terminal" && 
      pv.description.title !== "problems"
    );
  }
  
  return { providers, errors };
}
```

**Example configuration:**

```yaml
# .continue/config.yaml
context:
  - provider: diff
    params:
      onlyPinned: true  # Only include staged files
  
  - provider: docs
    params:
      startUrl: "https://docs.python.org/"
      maxDepth: 3
  
  - provider: file
    params:
      ignore:
        - "*.test.ts"
        - "node_modules/"
```

**Built-in providers:**
- **DiffContextProvider**: Reads `git diff` (staged or all changes)
- **TerminalContextProvider**: Last N lines of terminal output
- **ProblemsContextProvider**: Compiler errors, linter warnings from IDE
- **RulesContextProvider**: `.continuerules` file (custom instructions)
- **DocsContextProvider**: Crawls & indexes documentation sites

**Why this architecture wins:**
1. **Extensibility**: Add new providers without modifying core
2. **Configurability**: Users can tune params per-provider (e.g., `maxDepth` for docs)
3. **IDE integration**: Providers receive `IDE` interface to query editor state
4. **Semantic search**: Providers can leverage `embeddingsProvider` and `reranker` from `extras`

**Source reference:**
- Provider interface: [`continue/core/index.d.ts:191-220`](../third_party/agentic-review-sources/continue/core/index.d.ts)
- Loading logic: [`continue/core/config/loadContextProviders.ts:21-91`](../third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts)
- Example providers: [`continue/core/context/providers/`](../third_party/agentic-review-sources/continue/core/context/providers/)

## Comparison & Design Patterns

### Feature Matrix

| Feature                        | PR-Agent | Sweep | Aider | Continue |
|--------------------------------|----------|-------|-------|----------|
| **Hunk extension**             | ✅       | ❌    | ❌    | ✅ (via DiffProvider) |
| **Dynamic context (find header)** | ✅    | ❌    | ❌    | ❌       |
| **Full file storage**          | ❌       | ✅    | ❌    | ❌       |
| **Clustering related files**   | ❌       | ✅    | ❌    | ❌       |
| **Symbol graph ranking**       | ❌       | ❌    | ✅    | ❌       |
| **Pluggable providers**        | ❌       | ❌    | ❌    | ✅       |
| **Token-aware compression**    | ✅       | ✅    | ✅    | per-provider |
| **IDE integration**            | ❌       | ❌    | terminal | ✅ (native) |
| **Embeddings/reranking**       | ❌       | ✅    | ❌    | ✅       |

### Extracted Design Patterns

#### 1. **Layered Context Assembly**
```
Raw Input (diff/chat) 
  → Symbol Extraction (tree-sitter, regex)
  → Context Enrichment (extend hunks, fetch related files)
  → Token Budget Fitting (clip, prioritize, summarize)
  → Formatted Prompt
```

All four projects follow this pipeline, differing only in the "enrichment" step.

#### 2. **Configuration Cascade**
```
Defaults (hardcoded)
  ← User config file (.toml, .yaml)
  ← CLI arguments / API params
  ← Per-file overrides (e.g., skip binary files)
```

- **PR-Agent**: `configuration.toml` ← pyproject.toml ← CLI `--config`
- **Continue**: defaults ← `.continue/config.yaml` ← user settings UI

#### 3. **Caching Strategy**
- **Aider**: SQLite cache for tree-sitter tags (keyed by file path + mtime)
- **Sweep**: In-memory cache for embeddings (invalidated on file change)
- **Continue**: Index cache for docs provider (persisted to disk)

**Tradeoff**: Speed vs freshness. Solution: **mtime-based invalidation**.

#### 4. **Graceful Degradation**
All projects handle failures without crashing:
- **PR-Agent**: If hunk extension fails → return original patch
- **Sweep**: If file unsuitable (binary, generated) → skip, list in metadata
- **Aider**: If tree-sitter parser missing → skip repo map for that language
- **Continue**: If provider throws → log error, continue with other providers

#### 5. **Token Estimation Heuristics**
Exact tokenization is slow; all projects use **sampling**:

```python
# Aider's approach (aider/repomap.py:95-103)
def token_count(self, text):
    if len(text) < 200:
        return self.main_model.token_count(text)  # Exact for short text
    
    # For long text: sample every Nth line
    lines = text.splitlines(keepends=True)
    step = len(lines) // 100 or 1
    sample = "".join(lines[::step])
    
    sample_tokens = self.main_model.token_count(sample)
    return sample_tokens / len(sample) * len(text)  # Extrapolate
```

## Recommendations for AI Review Service

### Phase 1: MVP (Diff-Centric)
Start with PR-Agent's approach:

1. **Extract raw diff** from GitHub/GitLab API
2. **Extend hunks** with `patch_extra_lines_before/after` (start with 5/1)
3. **Token-budget fitting**: Priority order modified > added > deleted
4. **No dynamic context yet** (simpler to implement correctly)

**Expected effort**: 1-2 weeks for a working prototype

**Code to copy**:
- [`pr_agent/algo/git_patch_processing.py:56-160`](../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py) (hunk extension)
- [`pr_agent/algo/pr_processing.py:94-145`](../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py) (token fitting)

---

### Phase 2: Add Dynamic Context
Once MVP works:

1. **Parse hunk headers** to extract function/class names (regex: `@@ ... @@ (.*)`)
2. **Search backwards** in old file for matching line
3. **Validate old/new context lines match** before extending

**Pitfalls to avoid**:
- Don't extend if old/new files differ in extra context (line numbers won't align)
- Cap search depth (10 lines max) to avoid performance issues
- Handle encoding gracefully (try UTF-8, fall back to latin-1)

---

### Phase 3: Add Symbol Context (Optional)
For deeper analysis, add Aider-style repo map:

1. **One-time setup**: Index all repo files with tree-sitter
2. **Per-review**: Extract mentioned symbols from PR title/description
3. **Graph ranking**: Build def/ref graph, run PageRank with personalization
4. **Inject top-K symbols** into prompt (budget: ~2K tokens)

**When to skip**: If your PRs are < 500 lines, diff context is usually sufficient.

---

### Phase 4: Modularize (Scale)
As the system grows, refactor to Continue-style providers:

```python
class ContextProvider(ABC):
    @abstractmethod
    def get_context(self, pr: PullRequest, extras: dict) -> list[ContextItem]:
        pass

class DiffContextProvider(ContextProvider):
    def get_context(self, pr, extras):
        return [ContextItem(content=extended_diff, ...)]

class TicketContextProvider(ContextProvider):
    def get_context(self, pr, extras):
        ticket_id = extract_ticket_id(pr.title)
        ticket = jira_api.get(ticket_id)
        return [ContextItem(content=ticket.description, ...)]

class TestCoverageProvider(ContextProvider):
    def get_context(self, pr, extras):
        coverage = run_coverage_tool(pr.changed_files)
        return [ContextItem(content=format_coverage(coverage), ...)]
```

**Benefits**:
- Easy to A/B test new providers
- Users can configure per-repo (e.g., disable ticket provider for OSS projects)
- Clean separation of concerns

---

### Configuration Best Practices

**Use a config file** (TOML/YAML) with sensible defaults:

```toml
[context]
patch_extra_lines_before = 5
patch_extra_lines_after = 1
allow_dynamic_context = true
max_dynamic_search_lines = 10

[token_budget]
max_context_tokens = 100000        # For GPT-4 (128K context)
output_buffer_tokens = 2000        # Reserve for model output
soft_threshold_tokens = 1500       # Start compression if over this

[filtering]
skip_extensions = [".lock", ".min.js", ".svg"]
skip_generated = true              # Auto-detect generated files
max_file_size_kb = 500
```

**Allow per-file overrides**:
```python
# In .ai-review-config (committed to repo)
[overrides."**/migrations/*.sql"]
skip = true  # Don't review auto-generated migrations

[overrides."src/security/**"]
extra_instructions = "Pay special attention to auth bypass vulnerabilities"
```

---

### Performance Optimization

1. **Parallel processing**
   - Fetch old/new file contents in parallel (use `asyncio.gather`)
   - Run tree-sitter parsing on multiple files concurrently
   
2. **Caching**
   - Cache tree-sitter tags keyed by `(file_path, git_blob_sha)`
   - Cache embeddings for unchanged files
   
3. **Incremental updates**
   - If PR updated: only re-process changed files
   - Store previous review context to avoid re-fetching tickets/issues

4. **Token estimation**
   - Use sampling (every 100th line) for files > 1000 lines
   - Cache token counts for common strings (e.g., prompts)

---

### Testing Strategy

**Unit tests**:
- `test_hunk_extension`: Verify context lines added correctly
- `test_token_fitting`: Verify largest files prioritized
- `test_dynamic_context`: Verify function header detection

**Integration tests**:
- `test_github_pr`: Mock GitHub API, verify full pipeline
- `test_large_pr`: 100+ files, verify token budget respected

**Regression tests**:
- Save snapshots of `(PR diff, extended context)` pairs
- On code changes, verify output hasn't degraded

---

### Monitoring & Metrics

Track these KPIs:

| Metric                          | Target       | Why                                      |
|---------------------------------|--------------|------------------------------------------|
| **Avg context size (tokens)**  | 20K-80K      | Too small = miss context; too large = slow |
| **% files fully included**     | > 80%        | If <80%, token budget too tight           |
| **Dynamic context hit rate**   | > 60%        | % hunks where function header found       |
| **Review latency (P95)**       | < 30s        | User experience threshold                 |

---

### Summary: Recommended Stack

**For a production AI review service**:

| Component              | Recommended Choice              | Rationale                                  |
|------------------------|----------------------------------|-------------------------------------------|
| **Base approach**      | PR-Agent (diff + dynamic context) | Battle-tested, high ROI                   |
| **Symbol context**     | Aider (repo map) if needed       | Only for large repos (>1000 files)        |
| **Config format**      | TOML (like PR-Agent)             | More readable than JSON, supports comments |
| **Caching**            | SQLite (like Aider)              | Fast, zero dependencies, handles corruption |
| **Token counting**     | tiktoken + sampling              | Exact for prompts, fast estimate for code |
| **Tree-sitter**        | tree-sitter-language-pack        | 40+ languages out-of-the-box              |

**Anti-patterns to avoid**:
- ❌ Feeding raw diffs without context → model can't see function signatures
- ❌ No token budget → large PRs overflow context window
- ❌ Hardcoded settings → can't tune per-repo
- ❌ Ignoring encoding errors → crashes on binary files
- ❌ No caching → re-parse same files on every review

