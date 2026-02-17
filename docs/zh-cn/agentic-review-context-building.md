# Agentic Review：上下文构建模式（Context Building Patterns）

> 基于对 PR-Agent、Sweep、Continue、Aider 的源码分析（锁定版本见 [oss-repos-lock.md](oss-repos-lock.md)）。

说明：本文为 `docs/agentic-review-context-building.md` 的中文版本。代码块、命令、配置键、文件路径与符号名均保持原样，仅翻译解释性文字，并尽量用更符合中文技术写作习惯的表达。

## 目录

1. [概述](#概述)
2. [上下文构建的几种思路](#上下文构建的几种思路)
3. [PR-Agent：动态上下文与 token 感知压缩](#pr-agent动态上下文与-token-感知压缩)
4. [Sweep：Patch 分组与注释](#sweeppatch-分组与注释)
5. [Aider：Repo Map 与符号排序](#aiderrepo-map-与符号排序)
6. [Continue：可配置的 Context Providers](#continue可配置的-context-providers)
7. [对比与设计模式](#对比与设计模式)
8. [对 AI Review 服务的建议](#对-ai-review-服务的建议)

---

## 概述

**上下文构建**是高质量 AI 代码审查的地基：它把“原始代码变更”转换为更丰富、结构化的证据（evidence），让模型能回答两个关键问题：

- 这次改动**为什么**发生？（意图、约束、关联模块）
- 这次改动**可能破坏什么**？（影响面、调用链、测试覆盖、兼容性）

传统做法通常只把 unified diff 直接喂给 LLM，但这样会缺失很多关键信息：

- **缺少周边代码** → 模型看不到变更所在函数/类的完整边界
- **缺少符号引用关系** → 无法判断是否影响到调用方或接口契约
- **缺少仓库结构视角** → 容易遗漏相关接口、测试、配置与约定
- **token 预算约束** → 大 PR 很容易撑爆上下文窗口

成熟的 agentic review 系统往往通过以下方式补齐：

1. **在 hunk 周围扩展上下文**（PR-Agent、Sweep）
2. **构建符号图/仓库地图**来定位 diff 之外的相关代码（Aider）
3. **用可插拔 provider**把不同来源的上下文模块化（Continue）
4. **做 token 感知压缩**，在预算内尽量保留高价值证据

本文会对上述几种模式做拆解，并提炼可复用的实现要点，服务于你自己的 AI Review 系统设计。

## 上下文构建的几种思路

综合这些项目，可以归纳出四类策略：

### 1) 以 Diff 为中心的上下文（PR-Agent、Sweep）
- **核心思路**：从 PR diff 出发，为每个 hunk 向前/向后补齐额外行数
- **关键能力**：动态上下文（dynamic context）——向上回溯定位“包围它的函数/类头部”
- **token 管理**：按优先级自适应裁剪（通常：modified > added > deleted）
- **适用场景**：PR review（变更范围已经由 diff 明确给出）

### 2) 以符号图为中心的上下文（Aider）
- **核心思路**：用 tree-sitter 抽取定义/引用，构建全仓库的“符号地图”
- **关键能力**：PageRank 风格排序——结合对话上下文，把最相关的符号定义优先放进上下文
- **token 管理**：固定预算（例如上下文窗口的 1/8），用排名靠前的 tags 填满
- **适用场景**：对话式编码（不一定有明确 diff，更多是“我要改哪里”）

### 3) 以 Provider 为中心的上下文（Continue）
- **核心思路**：上下文来源拆成可插拔 provider（File、Diff、Terminal、Problems、Rules、Docs 等）
- **关键能力**：统一接口 + IDE 集成（selectedCode、embeddingsProvider、reranker 等）
- **token 管理**：按 provider 配置预算（通常在 YAML 里可调）
- **适用场景**：IDE Agent（需要多来源上下文、并且可按场景组合）

### 4) 混合策略（Hybrid）
真实系统往往是混合的：
- PR-Agent：diff 扩展 **+** ticket/issue 上下文
- Sweep：diff 分组 **+** 历史评论线程
- Continue：diff provider **+** docs provider **+** 自定义 provider

**如何选型（按你的场景）**：

| 思路 | 何时使用 | 复杂度 | token 效率 |
|---|---|---:|---:|
| Diff-centric | 审查已知变更（PR） | 低 | 高 |
| Symbol-graph | 大仓库探索、对话式编码 | 中 | 中 |
| Provider-based | IDE 集成、多来源上下文 | 高 | 高（但依赖调参） |

## PR-Agent：动态上下文与 token 感知压缩

PR-Agent 的上下文构建可以理解为一个**两阶段流水线**：

1. **扩展每个 hunk** 的周边上下文（可配置 + 动态回溯）
2. **在 token 预算内做自适应压缩**（按优先级选择/裁剪）

### 使用动态上下文扩展 Hunk

**配置项：**

```toml
# pr_agent/settings/configuration.toml
allow_dynamic_context = true
max_extra_lines_before_dynamic_context = 10  # search up to 10 lines for function header
patch_extra_lines_before = 5                  # base context lines before hunk
patch_extra_lines_after = 1                   # base context lines after hunk
```

**算法**（见 [`git_patch_processing.py:56-160`](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py)）：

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

**关键点（为什么它有效）**：PR-Agent 会利用 unified diff 的 `@@ ... @@ function_name` 里的 `section_header`，决定向上回溯的“停止条件”。

这样做的好处是：
- 更大概率把变更放进**正确的函数/类边界**里
- 避免把不相关的上文也一起带进来（浪费 token）

**示例：**

```diff
@@ -45,3 +45,4 @@ def calculate_price(item):
     price = item.base_price
+    price *= item.quantity  # NEW LINE
     return apply_tax(price)
```

启用动态上下文后，大致会做：

1. 读到 `section_header = "def calculate_price(item)"`
2. 从第 45 行开始往上搜索
3. 在第 43 行找到函数定义
4. 把 43–45 行作为上下文（而不是只给出 44 行附近的几行）

**源码位置：**
- 实现：[`pr_agent/algo/git_patch_processing.py:56-160`](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py)
- 配置：[`pr_agent/settings/configuration.toml:38-41`](../../third_party/agentic-review-sources/pr-agent/pr_agent/settings/configuration.toml)

---

### token 预算内的 Diff 裁剪（Token-Budget Fitting）

完成 hunk 扩展后，PR-Agent 会做 **自适应压缩**，确保内容能放进模型上下文窗口。

**算法**（见 [`pr_processing.py:94-140`](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py)）：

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

**阈值（经验型配置）**：
- **Soft threshold**（1500 tokens）：尽量低于该阈值；超过就触发压缩策略
- **Hard threshold**（1000 tokens）：为模型输出预留（避免输入吃满导致输出被截断）

**优先级规则（为什么这么排）**：
1. **Modified files**：修改已有逻辑，最容易引入回归
2. **Added files**：可能有问题，但通常不会直接破坏旧逻辑
3. **Deleted files**：一般只需要列出文件名即可（低审查收益）

**源码位置：**
- 实现：[`pr_agent/algo/pr_processing.py:41-145`](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py)
- token 工具：[`pr_agent/algo/utils.py:991-1008`](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/utils.py)

---

## Sweep：Patch 分组与注释

Sweep 的上下文构建更强调两点：

1. **先把 diff 结构化成强类型对象**（便于后续分组、裁剪、摘要）
2. **把相关文件按“主题/相似度”组合起来一起审**（减少碎片化、提升跨文件理解）

### PRChange 数据结构

Sweep 会把 GitHub 的文件 diff 转换为 `PRChange` 对象，并带上更丰富的元信息：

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

和 PR-Agent 相比，一个明显差异是：Sweep 倾向于保留**整文件内容**（`old_code` / `new_code`），这样后面做“智能裁剪（smart pruning）”或“跨 hunk 汇总”更方便。

### 构建流程（从 PR 到 PRChange）

构建过程大致如下（见 [`review_utils.py:96-205`](../../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)）：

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

这里的“文件适配性过滤”也很重要：对于二进制、生成文件或过大文件，Sweep 会选择跳过，并把原因写进元数据，而不是强行塞进 prompt。

---

### 分组与摘要（Clustering & Summarization）

Sweep 会把相关文件分组后再送给模型审查，避免“单文件孤立审查”导致的上下文断裂。

**分组（clustering）**（在 `review_utils.py` 中可检索 `DBSCAN`）：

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

**面向模型的格式化**（见 `format_all_pr_changes_by_groups`）：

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

**为什么“分组”有用**：
- 把 `UserService` 与 `UserRepository` 这类强相关文件放在一起审，模型更容易抓住契约变化与影响面。
- 配合多轮策略（例如先 group vote，再做细查）时，分组可以让每一轮都更“聚焦”。
- 智能裁剪能显著节省 token，把预算留给真正可能影响正确性的区域。

**源码位置：**
- PRChange 构建：[`sweepai/core/review_utils.py:96-205`](../../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- 分组：[`sweepai/core/review_utils.py`（搜索 `DBSCAN`）](../../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- 智能裁剪：[`sweepai/core/review_utils.py`（搜索 `smart_prune_file_based_on_patches`）](../../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)

## Aider：Repo Map 与符号排序

Aider 走的是另一条路线：它不是围绕 diff 做上下文扩展，而是构建一份**全仓库的符号地图（repo map）**，再根据对话上下文选择最相关的符号定义/引用。

### 用 Tree-sitter 抽取 Tags（定义与引用）

第一步：对仓库文件逐个用 tree-sitter 解析，利用语言对应的 query 抽取 tags。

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

**Python 里抽出来的 tags 示例：**

```python
# File: api/users.py
def create_user(name):     # → Tag(name="create_user", kind="def", line=10)
    user = User(name)      # → Tag(name="User", kind="ref", line=11)
    db.save(user)          # → Tag(name="save", kind="ref", line=12)
    return user
```

**缓存策略**：tags 会缓存到 `.aider.tags.cache.v4/`，并通过 mtime 跟踪避免重复解析未变化文件。

---

### 基于 PageRank 的符号排序

第二步：Aider 会构建一个有向图，边的方向大致是“引用方文件 → 定义方文件”。然后它会通过 PageRank（带 personalization）把“与当前对话最相关”的定义推到前面。

**构图（简化版）**：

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

**权重启发式（为什么某些符号更重要）**：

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

**带 personalization 的 PageRank**（让“对话相关文件/用户提及文件”更靠前）：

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

### 在 token 预算内渲染 Repo Map

最后一步：把排名靠前的 tags 渲染成一份“repo map 文本”，并严格按预算截断。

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

**输出示例：**

```
api/users.py:10 def create_user
api/users.py:23 def update_user
models/user.py:5 class User
models/user.py:12 def save
```

**为什么这套方法有效**：
- 来自对话文件的引用更“带权重”，能把与当前任务最相关的模块推上来。
- 更长、更具语义的符号名通常信息量更大（例如 `calculate_discount_for_enterprise_customer`）。
- 常见的泛化符号（如 `name`、`get`、`set`）会被降权，减少噪声。

**源码位置：**
- Tag 抽取：[`aider/repomap.py:267-330`](../../third_party/agentic-review-sources/aider/aider/repomap.py)
- 图排序：[`aider/repomap.py:360-555`](../../third_party/agentic-review-sources/aider/aider/repomap.py)
- token 预算：[`aider/models.py:767-774`](../../third_party/agentic-review-sources/aider/aider/models.py)

## Continue：可配置的 Context Providers

Continue 的上下文构建更像“插件体系”：每一种上下文来源实现同一个接口，然后由配置把它们组装起来。

### Provider 接口与 Extras

核心接口（见 [`core/index.d.ts:191-220`](../../third_party/agentic-review-sources/continue/core/index.d.ts)）：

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

provider 的产物是 `ContextItem`：

```typescript
interface ContextItem {
    name: string;           // e.g., "src/api.ts"
    description: string;    // Brief summary
    content: string;        // The actual context
    editing?: boolean;      // Files that will be modified
}
```

这个设计的重点在于：provider 不只是“吐字符串”，它会输出带元信息的上下文条目，便于后续做排序、去重、裁剪与展示。

---

### 默认 Providers 的组装

Continue 会先准备一批“默认可用”的 providers，再把用户配置里的 providers 合并进去，最后做覆盖/过滤（见 [`loadContextProviders.ts:21-91`](../../third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts)）：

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

**配置示例：**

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

**常见内置 providers**（按“证据来源”理解会更直观）：
- **DiffContextProvider**：读取 `git diff`（staged 或全部变更）
- **TerminalContextProvider**：终端最近 N 行输出
- **ProblemsContextProvider**：IDE 的编译错误 / linter 警告
- **RulesContextProvider**：`.continuerules`（自定义指令/规则）
- **DocsContextProvider**：爬取并索引文档站点

**为什么这种架构很适合扩展**：
1. **可扩展**：加新 provider 不用大改 core
2. **可配置**：用户能为不同 provider 调参（例如 docs 的 `maxDepth`）
3. **IDE 集成**：provider 能通过 `IDE` 接口读取编辑器状态
4. **可用语义检索**：`embeddingsProvider` / `reranker` 作为 extras 注入，提升检索质量

**源码位置：**
- Provider 接口：[`continue/core/index.d.ts:191-220`](../../third_party/agentic-review-sources/continue/core/index.d.ts)
- 加载逻辑：[`continue/core/config/loadContextProviders.ts:21-91`](../../third_party/agentic-review-sources/continue/core/config/loadContextProviders.ts)
- 内置 providers：[`continue/core/context/providers/`](../../third_party/agentic-review-sources/continue/core/context/providers/)

## 对比与设计模式

### 能力对比矩阵

| 能力 | PR-Agent | Sweep | Aider | Continue |
|---|---|---|---|---|
| **Hunk 扩展** | ✅ | ❌ | ❌ | ✅（通过 DiffProvider） |
| **动态上下文（定位函数/类头部）** | ✅ | ❌ | ❌ | ❌ |
| **保存整文件内容** | ❌ | ✅ | ❌ | ❌ |
| **相关文件聚类分组** | ❌ | ✅ | ❌ | ❌ |
| **符号图排序** | ❌ | ❌ | ✅ | ❌ |
| **可插拔 providers** | ❌ | ❌ | ❌ | ✅ |
| **token 感知压缩** | ✅ | ✅ | ✅ | 按 provider 配置 |
| **IDE 集成** | ❌ | ❌ | terminal | ✅（原生） |
| **Embeddings / reranking** | ❌ | ✅ | ❌ | ✅ |

### 抽取出来的设计模式

#### 1) 分层的上下文组装流水线

```
Raw Input (diff/chat) 
    → Symbol Extraction (tree-sitter, regex)
    → Context Enrichment (extend hunks, fetch related files)
    → Token Budget Fitting (clip, prioritize, summarize)
    → Formatted Prompt
```

四个项目基本都能映射到这条流水线，差异主要集中在“Context Enrichment”的具体策略。

#### 2) 配置级联（Configuration Cascade）

```
Defaults (hardcoded)
    ← User config file (.toml, .yaml)
    ← CLI arguments / API params
    ← Per-file overrides (e.g., skip binary files)
```

- **PR-Agent**：`configuration.toml` ← pyproject.toml ← CLI `--config`
- **Continue**：defaults ← `.continue/config.yaml` ← 用户设置 UI

#### 3) 缓存策略（Caching Strategy）

- **Aider**：SQLite / tags cache（按文件路径 + mtime）
- **Sweep**：embedding 的内存缓存（文件变更时失效）
- **Continue**：docs provider 的索引缓存（落盘）

取舍点是“速度 vs 新鲜度”。常见解决方案：**基于 mtime 或 git blob 的失效策略**。

#### 4) 优雅降级（Graceful Degradation）

这些项目都不会因为某一步失败就整条链路崩掉：
- **PR-Agent**：hunk 扩展失败 → 回退原始 patch
- **Sweep**：文件不适合（binary/generated/too large）→ 跳过并记录原因
- **Aider**：缺少 parser/query → 跳过该语言的 repo map
- **Continue**：某 provider 抛错 → 记录错误，继续其他 providers

#### 5) token 估算启发式（Token Estimation Heuristics）

精确 tokenize 可能很慢，所以会用采样估算来提速：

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

## 对 AI Review 服务的建议

### Phase 1：MVP（Diff-centric）

建议先从 PR-Agent 路线起步：

1. 从 GitHub/GitLab API 抽取 raw diff
2. 以 `patch_extra_lines_before/after` 扩展 hunks（可先用 5/1）
3. 做 token 预算内裁剪：优先级 `modified > added > deleted`
4. MVP 阶段可以先不做 dynamic context（先把基础做对更重要）

**预期工作量**：1–2 周可以做出一个可用原型

**值得直接对照实现的代码：**
- [`pr_agent/algo/git_patch_processing.py:56-160`](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/git_patch_processing.py)（hunk 扩展）
- [`pr_agent/algo/pr_processing.py:94-145`](../../third_party/agentic-review-sources/pr-agent/pr_agent/algo/pr_processing.py)（token fitting）

---

### Phase 2：加入动态上下文（Dynamic Context）

当 MVP 稳定后再加：

1. 解析 hunk header 提取函数/类名（例如 regex：`@@ ... @@ (.*)`）
2. 在旧文件中向上回溯搜索匹配行
3. 扩展前先校验 old/new 的上下文行是否一致（不一致就别扩，避免错位）

**常见坑**：
- old/new 在扩展区域不一致时不要扩（行号对不齐会引入噪声）
- 给回溯加深度上限（例如 10 行），避免性能问题
- 编码处理要健壮（先 UTF-8，不行再降级 latin-1 等）

---

### Phase 3：符号级上下文（可选）

如果你需要更深的跨文件分析，再引入 Aider 风格 repo map：

1. 一次性索引：对仓库文件做 tree-sitter tags
2. 每次 review：从 PR 标题/描述抽取被提及的 symbols
3. 图排序：构建 def/ref 图，带 personalization 跑 PageRank
4. 把 top-K symbols 注入 prompt（预算可先从 ~2K tokens 起）

**何时可以不做**：如果你的 PR 通常 < 500 行，diff 扩展往往已经足够。

---

### Phase 4：模块化（面向扩展）

当系统复杂度上来后，可以向 Continue 的 provider 模式演进：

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

**收益**：
- 更容易 A/B 测试新 provider
- 支持按 repo 配置开关（例如 OSS 项目关掉 ticket provider）
- 职责清晰，便于运维与扩展

---

### 配置最佳实践

建议用 TOML/YAML 配一个“有默认值、可覆盖”的配置：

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

并支持按路径覆盖（例如 migrations 自动跳过）：

```python
# In .ai-review-config (committed to repo)
[overrides."**/migrations/*.sql"]
skip = true  # Don't review auto-generated migrations

[overrides."src/security/**"]
extra_instructions = "Pay special attention to auth bypass vulnerabilities"
```

---

### 性能优化

1. **并行**
   - 并行拉取 old/new file contents（`asyncio.gather`）
   - 并发做 tree-sitter parsing
2. **缓存**
   - tree-sitter tags 缓存（按 `(file_path, git_blob_sha)`）
   - embedding 缓存（文件不变就复用）
3. **增量更新**
   - PR 更新时只重算变化文件
   - 保存上次 review 的上下文，避免重复抓 ticket/issue
4. **token 估算**
   - 大文件用采样估算（例如每 100 行取 1 行）
   - 对常见字符串（prompts）缓存 token count

---

### 测试策略

**单测**：
- `test_hunk_extension`：验证上下文扩展正确
- `test_token_fitting`：验证按优先级裁剪
- `test_dynamic_context`：验证函数头定位

**集成测试**：
- `test_github_pr`：mock GitHub API，验证全链路
- `test_large_pr`：100+ 文件，验证预算与稳定性

**回归测试**：
- 保存 `(PR diff, extended context)` 快照
- 代码变更后对比输出，防止质量退化

---

### 监控指标

建议至少跟踪这些 KPI：

| 指标 | 目标 | 为什么 |
|---|---:|---|
| **平均上下文大小（tokens）** | 20K–80K | 太小会漏证据；太大又慢 |
| **完整纳入的文件占比** | > 80% | 过低说明预算/裁剪策略不合理 |
| **动态上下文命中率** | > 60% | 多少 hunks 能找到函数头 |
| **审查延迟（P95）** | < 30s | 直接影响用户体验 |

---

### 推荐技术栈（摘要）

| 组件 | 推荐 | 理由 |
|---|---|---|
| **基础路线** | PR-Agent（diff + dynamic context） | ROI 高、路径清晰 |
| **符号上下文** | Aider（repo map）（按需） | 适合超大仓库（>1000 files） |
| **配置格式** | TOML（类似 PR-Agent） | 可读性强，支持注释 |
| **缓存** | SQLite（类似 Aider） | 轻依赖、性能好 |
| **token 计数** | tiktoken + 采样估算 | 短文本精确，长文本快 |
| **Tree-sitter** | tree-sitter-language-pack | 多语言开箱即用 |

**尽量避免的反模式**：
- ❌ 直接喂 raw diff、不补上下文 → 模型看不到函数签名与契约
- ❌ 没有 token 预算 → 大 PR 直接溢出
- ❌ 设置硬编码 → 很难针对 repo 调参
- ❌ 忽略编码异常 → 遇到二进制/非 UTF-8 容易崩
- ❌ 没有缓存 → 每次审查重复解析，成本高
