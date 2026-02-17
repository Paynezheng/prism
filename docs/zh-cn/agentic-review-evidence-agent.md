# Agentic Review：证据 Agent 模式（Evidence Agent Patterns）

> 基于对 PR-Agent、Sweep、Continue 的源码分析（锁定版本见 [oss-repos-lock.md](oss-repos-lock.md)）。

说明：本文为 `docs/agentic-review-evidence-agent.md` 的中文版本。代码块、命令、配置键、文件路径与符号名均保持原样，仅翻译解释性文字，并尽量用更符合中文技术写作习惯的表达。

## 目录

1. [概述](#概述)
2. [Evidence Pack 概念](#evidence-pack-概念)
3. [终端命令安全（Continue）](#终端命令安全continue)
4. [多轮审查编排（Sweep）](#多轮审查编排sweep)
5. [PR-Agent：提示词与配置架构](#pr-agent提示词与配置架构)
6. [故障恢复与降级](#故障恢复与降级)
7. [取证收集的设计模式](#取证收集的设计模式)
8. [对 AI Review 服务的建议](#对-ai-review-服务的建议)

---

## 概述

**证据 agent（evidence agent）**负责在“生成 review 文本”之前，编排一系列工具调用，先把事实收集齐再写结论。它与“直接把 diff 喂给 LLM”相比，核心区别在于：

1. **多源取证**：从 git、测试、lint、文档、Issue/工单、历史评论等多个来源收集证据
2. **执行安全**：特别是涉及终端命令时，需要对模型建议的命令做安全评估与权限控制
3. **输出压缩**：把工具输出（可能是 10 万行）摘要成 token 友好的结构化内容
4. **可靠性/韧性**：面对 git 失败、API 限流、解析异常等情况，能够优雅降级而不是全盘崩溃

关键挑战包括：

- **工具安全**：模型建议的命令可能极其危险（例如 `rm -rf /`、窃取凭据等）
- **输出体量**：跑一次测试/构建可能产生 100K 行输出，必须做裁剪与摘要
- **可靠性**：git 命令失败、API 限流、解析器崩溃、编码问题等都很常见
- **编排策略**：到底该跑哪些工具？顺序如何？何时停止？何时重试？

本文会分析 Continue、Sweep、PR-Agent 如何应对这些问题，并提炼成可复用的设计模式。

## Evidence Pack 概念

**evidence pack** 是在生成 review 之前收集到的一组“结构化事实包”。你可以把它类比为律师的案卷：包含与结论相关的证据、来源与上下文。

### 证据的核心类别

**1) 意图证据（Intent Evidence）**
- PR 标题/描述
- 关联工单/Issue（例如 Jira、Linear、GitHub Issues）
- commit messages
- 作者在 PR 下的补充说明/评论

**2) 代码证据（Code Evidence）**
- 带扩展上下文的 diff（见 [context-building 文档](agentic-review-context-building.md)）
- 被修改文件的完整内容
- 相关文件（调用方、被调用方、接口/协议文件等）
- 覆盖变更的测试文件

**3) 工具证据（Tool Evidence）**
- linter 输出（ESLint、Pylint 等）
- 测试结果（通过/失败、覆盖率变化）
- 类型检查结果（TypeScript、mypy）
- 安全扫描结果（Snyk、Semgrep）

**4) 历史证据（Historical Evidence）**
- 此 PR 之前的 review 评论线程（含已解决/未解决）
- 被修改文件的历史问题（`git blame` + issue tracker）
- 最近的相似改动（对 commit message 做 embedding 检索）

**5) 团队规则证据（Team Rules Evidence）**
- CODEOWNERS
- `.ai-review-rules` 或类似的自定义规范
- 风格指南（如果在 docs 中有链接）

### 结构化表示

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

**结构化的价值**：
- **Prompt 组装**：不同证据类型进入提示词的不同位置
- **Token 预算**：可以按需包含/排除证据类型，并对每类做独立预算
- **缓存**：同一 PR 的证据可缓存复用（尤其是工具输出）
- **可审计**：可以追溯“哪个证据导致了哪个发现”，以及证据是否过期/是否被裁剪

## 终端命令安全（Continue）

Continue 实现了一套“**纵深防御（defense-in-depth）的命令分类**”，用于限制 agent 访问终端时可能造成的破坏。

### 三层策略（Three-Tier Policy）

```typescript
// packages/terminal-security/src/types.ts
type ToolPolicy = 
  | "disabled"                    // Never allow
  | "allowedWithPermission"      // Ask user first
  | "allowedWithoutPermission";  // Auto-execute
```

`evaluateTerminalCommandSecurity` 会根据基础策略和命令内容返回“最严格的”适用策略。

### 风险类别（Risk Categories）

**实现**（[`evaluateTerminalCommandSecurity.ts:30-260`](../../third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts)）：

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

### 危险命令类别（Dangerous Command Categories）

**KILL_COMMANDS**（直接拒绝执行）：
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

**ELEVATED_COMMANDS**（需要用户授权）：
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

这段逻辑的直觉是：**变量替换的真实值不可知**，因此要以最保守的策略处理，避免 “`rm -rf $DIR`” 这类潜在灾难。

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

这防止“第一行看起来安全，后面偷偷塞危险命令”的绕过方式。

### 为什么有效

这是一套典型的“纵深防御”：

1. **可靠 tokenization**：用 `shell-quote` 解析，降低引号/转义绕过风险
2. **命令替换检测**：抓 `$(...)` 或反引号调用，把嵌套命令也递归评估
3. **变量替换检测**：变量值未知 → 默认需要授权
4. **多行命令处理**：逐行评估、取最严格结果

对用户体验也友好：
- `ls` / `cat` / `grep` 等安全命令可以直接执行
- `npm install` 等具备副作用的命令需要弹框授权
- `rm -rf` 等明显危险命令直接阻断

**来源参考：**
- Implementation: [`continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts`](../../third_party/agentic-review-sources/continue/packages/terminal-security/src/evaluateTerminalCommandSecurity.ts)
- Risk categories: Lines 268-400+（命令列表与特殊处理）

## 多轮审查编排（Sweep）

Sweep 的关键点在于：它并不是“取证一次 → 生成一次 review”，而是通过**多轮迭代**与**多视角投票（voting）**来提升覆盖率与一致性。

### Review Pipeline

**高层流程**（[`review_pr.py:36-200`](../../third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py)）：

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

可以把它理解为一个“**结构化上下文 → 聚类分组 → 分组审查 → 聚合拆分 → 发布**”的流水线。

### Group Voting Mechanism

`group_vote_review_pr` 会对每个文件组运行 **3 类并行审查**：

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

**为什么投票/多视角有价值：**
- **组审查（group review）**擅长抓跨文件问题（例如“UserService 调了一个不存在的方法”）
- **单文件审查（file review）**擅长抓局部问题（例如“这里缺少错误处理/边界条件”）
- **专项检查（special checks）**擅长抓特定模式（例如“重复实现了相同 util”）

### 评论线程整合（Comment Thread Integration）

Sweep 会把已有 review comment 作为证据：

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

并把它塞进系统提示词，要求模型“不要重复已讨论的问题”：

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

**为什么好用：**
- 避免重复（模型能看到哪些点已被提过）
- 让模型更像“接力审查”（例如“我同意 Alice 的担忧，另外还要检查 X”）
- 只保留未解决线程（resolved 的默认已处理）

### Failure Handling

Sweep 会对 AI 调用加上重试/退避：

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

**来源参考：**
- Review pipeline: [`sweep/sweepai/handlers/review_pr.py:36-200`](../../third_party/agentic-review-sources/sweep/sweepai/handlers/review_pr.py)
- Group voting: [`sweep/sweepai/core/review_utils.py` - search `group_vote_review_pr`](../../third_party/agentic-review-sources/sweep/sweepai/core/review_utils.py)
- Comment threads: [`sweep/sweepai/utils/github_utils.py` - search `get_review_threads`](../../third_party/agentic-review-sources/sweep/sweepai/utils/github_utils.py)

## PR-Agent：提示词与配置架构

PR-Agent 的一个亮点是：它把 prompts、设置、秘密信息（secrets）拆开，并使用分层配置加载机制来支持“全局默认 + 仓库覆盖 + CLI 覆盖”。

### Config Loader Architecture

**文件结构：**
```
pr_agent/settings/
├── configuration.toml          # General settings (token budgets, features)
├── pr_reviewer_prompts.toml    # Review-specific prompts + output schema
├── pr_code_suggestions_prompts.toml
├── pr_questions_prompts.toml
├── .secrets.toml               # API keys (gitignored)
└── ...
```

**加载级联（cascade）**（[`config_loader.py:11-42`](../../third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py)）：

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

**示例 `configuration.toml`：**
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

PR-Agent 的 prompts 是 **Jinja2 模板**：通过变量注入把 PR 元信息、diff、设置项等渲染成最终提示词。

**示例 `pr_reviewer_prompts.toml`：**
````toml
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
````

**渲染**（[`pr_reviewer.py:215-235`](../../third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py)）：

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

用户可以在仓库内通过 `pyproject.toml` 覆盖 PR-Agent 行为：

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

**加载优先级：**
1. 默认值（`settings/configuration.toml`）
2. 项目内覆盖（`pyproject.toml`）
3. CLI 参数覆盖（`--pr_reviewer.extra_instructions="..."`）

### Dynamic Variable Injection

PR-Agent 还支持运行时计算动态变量：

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

如果配置了工单系统，还会做 ticket 抓取并缓存到变量里：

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
````

**来源参考：**
- Config loader: [`pr_agent/config_loader.py`](../../third_party/agentic-review-sources/pr-agent/pr_agent/config_loader.py)
- Prompt rendering: [`pr_agent/tools/pr_reviewer.py:215-235`](../../third_party/agentic-review-sources/pr-agent/pr_agent/tools/pr_reviewer.py)
- Settings files: [`pr_agent/settings/`](../../third_party/agentic-review-sources/pr-agent/pr_agent/settings/)

## 故障恢复与降级

三者都实现了不同形式的“**优雅降级（graceful degradation）**”：即使某个工具/模型/阶段失败，也尽量产出部分结果，而不是整个 review 流程失败。

### PR-Agent：模型回退链（Fallback Chain）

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

使用方式：
```python
await retry_with_fallback_models(self._prepare_prediction, model_type=ModelType.REGULAR)
```

常见可恢复故障包括：
- 超出 rate limit → 切换更便宜或不同提供方的模型
- 上下文溢出 → 切换更大窗口或更强裁剪策略
- API key 无效 → 跳到下一个 provider
- 超时 → 指数退避重试

### Sweep：对文件的优雅跳过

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

并把失败原因回报给用户：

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

这类“按文件隔离”的策略在现实中非常关键：PR 里经常会混入二进制文件、生成文件、编码异常文件等。

### Continue：按 Provider 隔离错误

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

运行时逐个 provider 获取上下文，即便某个 provider 崩了也不影响其它 provider：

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

**隔离的价值：**
- docs provider 崩了，file/diff provider 仍然可用
- 用户看到部分上下文而不是完全失败
- 错误可记录用于调试，但不阻塞整体流程

## 取证收集的设计模式

### 模式 1：惰性加载 + 缓存（Lazy Loading with Caching）

**问题：**取证可能很昂贵（解析文件、调 API、跑静态分析）。

**方案：**对证据做按会话缓存，按需加载。

**Continue 实现：**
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

**Sweep 实现：**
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

### 模式 2：流水线架构（Pipeline Architecture）

**问题：**证据往往需要多个变换步骤（收集 → 解析 → 过滤 → 格式化）。

**方案：**用 pipeline 把每个阶段拆开，便于插拔与测试。

**Sweep 的 review pipeline：**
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

**收益：**
- 每个 stage 都可单独测试
- 容易插入新 stage（例如“安全扫描 stage”）
- 方便对每个 stage 做 metrics/logging

### 模式 3：Evidence Pack（结构化证据包）

**问题：**LLM 需要特定格式的上下文（diff、文件树、符号图）。

**方案：**提前计算“多表示形式”的证据包，下游只消费结构化对象。

**PR-Agent 的 Evidence Pack：**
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

**优势：**
- prompt 结构稳定、可复用
- 更容易做 token 预算
- 可缓存、可审计
- 以后新增证据类型，不必改动下游编排逻辑

### 模式 4：增量取证（Incremental Evidence Gathering）

**问题：**不是所有证据都需要一开始就收集齐；一口气全量取证成本高。

**方案：**先最小集证据，必要时按需扩展。

**Aider 的增量思路：**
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

典型的“扩展时机”包括：
- 用户/模型提到了 mini-context 里不存在的符号
- 模型明确说 “I need to see X”
- 第一次生成失败，需要提升上下文等级重试

### 模式 5：多源证据融合（Multi-Source Evidence Fusion）

**问题：**不同来源提供不同类型的证据（git、LSP、静态分析、运行时）。

**方案：**统一聚合器按类型合并，并制定冲突解决策略。

**概念实现：**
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

**合并策略示例：**
- 文件内容：优先更新版本
- 符号定义：做并集
- 类型信息：LSP 覆盖静态分析
- 测试覆盖率：运行时覆盖估算

**真实例子（Continue）：**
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

## 对 AI Review 服务的建议

### 推荐的最小架构（Evidence Agent vs Review Writer）

建议第一版就**明确拆成两个角色**：

1. **Evidence Agent（确定性、负责编排工具）**
    - 输入：PR 元信息、base/head SHAs、仓库策略、`.ai_review.yml`
    - 职责：通过 allowlist 工具（git/rg/lint/test）收集 `EvidencePack`，强制超时，摘要输出，缓存结果
    - 输出：结构化证据 payload（并携带 provenance：执行了哪些工具、耗时、裁剪原因）

2. **Review Writer（纯 LLM、无副作用）**
    - 输入：已做过 token 预算的 `EvidencePack`
    - 职责：按稳定 schema 生成 findings；每条 findings 必须附证据片段/链接；不重复跑工具
    - 输出：结构化 `findings[]`，后续由 aggregator 合并/排序/发布

拆分的好处：
- 工具执行更可审计、更安全（策略集中在 Evidence Agent）
- 写作步骤可复现（同证据 → 可对比输出）
- 支持缓存与分阶段 fallback，而不必反复“重新取证”

### Phase 1：证据基础（Weeks 1-2）

**目标：**先把“结构化证据包”跑通。

**Step 1：**定义证据 schema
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

**Step 2：**实现 diff provider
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

**Step 3：**增加 diff 上下文扩展（借鉴 PR-Agent）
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

### Phase 2：加入编排（Weeks 3-4）

**目标：**把多轮审查与路由编排做出来。

**Step 1：**定义 review stages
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

**Step 2：**实现按组审查（借鉴 Sweep）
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

**Step 3：**加入 failure recovery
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

### Phase 3：动态上下文（Weeks 5-6）

**目标：**基于 token 预算做智能上下文选择。

**Step 1：**token-aware context builder（借鉴 PR-Agent）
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

**Step 2：**symbol-aware context（借鉴 Aider）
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

### Phase 4：命令安全（Week 7）

**目标：**安全执行 review 工具（lint、test 等）。

**Step 1：**安全策略评估（借鉴 Continue）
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

**Step 2：**接入 review pipeline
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

### 推荐技术栈（Recommended Tech Stack）

**核心框架：**
- **fastapi** - Webhook/API server
- **pydantic** - 证据 schema 校验
- **asyncio** - 异步编排

**Git 集成：**
- **GitPython** 或 **pygit2** - diff 解析与文件抓取
- **github**（PyGithub）/ **gitlab** - API client

**代码分析：**
- **tree-sitter** - 符号抽取（Python/TS/Go/Rust 等）
- **astroid**（Python）/ **ts-morph**（TS） - AST 解析
- **pylint**、**mypy**、**ruff** - 静态分析

**LLM 接入：**
- **openai** - GPT-4 API
- **anthropic** - Claude API
- **litellm** - 统一接口 + fallback
- **tiktoken** - token 计数

**证据存储：**
- **Redis** - EvidencePack 缓存（例如 TTL 1 小时）
- **PostgreSQL** - review 历史与指标

**监控：**
- **prometheus-client** - 指标（证据大小、延迟、模型失败）
- **sentry** - 错误追踪

### 关键指标（Key Metrics to Track）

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

### 测试策略（Testing Strategy）

**Unit Tests：**
- Evidence providers（mock git 响应）
- token 预算 fitting（覆盖多种 section 大小与优先级）
- 命令安全评估器（覆盖 kill commands 与 safe commands）

**Integration Tests：**
- 用真实仓库跑通完整 pipeline
- fallback 逻辑（模拟 rate limit、context overflow）
- 多轮编排（验证 voting 合并策略）

**Load Tests：**
- 模拟 100 个并发 PR
- 衡量 evidence cache 命中率
- 验证长跑进程无内存泄露

---

**交叉参考：**上下文选择策略见 [agentic-review-context-building.md](./agentic-review-context-building.md)。
