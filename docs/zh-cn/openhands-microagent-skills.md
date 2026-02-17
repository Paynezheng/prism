# OpenHands Microagent 与 Skills 系统分析（Microagent & Skills System Analysis）

*来源：OpenHands @ 5f958ab（2026-02-12）*  
*仓库：../../third_party/agentic-review-sources/openhands*

## 目录

1. [概述](#概述)
2. [Microagent 架构](#microagent-架构)
3. [技能发现与加载（Skill Discovery & Loading）](#技能发现与加载skill-discovery--loading)
4. [Agent 委派系统](#agent-委派系统)
5. [知识集成](#知识集成)
6. [Prompt 构建与上下文](#prompt-构建与上下文)
7. [与其他项目的对比](#与其他项目的对比)
8. [对 AI Review 服务的建议](#对-ai-review-服务的建议)

---

## 概述

OpenHands 实现了一套 **microagent 系统**，为 agent 提供模块化、可复用的知识与任务自动化能力。与单体式（monolithic）的 prompt 工程不同，microagent 强调把能力拆成**小而专注的专业单元**，并能根据当前上下文动态加载与组合。

### 关键概念

**什么是 Microagent？**

Microagent 本质上是一个带 frontmatter 的 **Markdown 文件**，用来封装：

1. **专项知识（Specialized Knowledge）**：某个语言 / 框架 / 工具的最佳实践
2. **任务自动化（Task Automation）**：可通过用户命令触发的预定义工作流
3. **仓库上下文（Repository Context）**：项目特有的规范、约定、流程
4. **触发条件（Trigger Conditions）**：用来激活 microagent 内容的关键字/规则

一个 microagent 的结构示例：

```markdown
---
name: python_testing
type: knowledge
version: 1.0.0
agent: CodeActAgent
triggers:
  - pytest
  - unittest
  - testing
  - test coverage
---

# Python Testing Best Practices

When writing tests in Python, follow these guidelines:

1. Use pytest for modern test suites
2. Structure tests with AAA pattern (Arrange, Act, Assert)
3. Use fixtures for test data setup
4. Mock external dependencies with `pytest-mock`
5. Aim for 80%+ code coverage

Example test structure:
\`\`\`python
def test_user_creation(db_session):
    # Arrange
    user_data = {"email": "test@example.com", "name": "Test User"}
    
    # Act
    user = create_user(db_session, user_data)
    
    # Assert
    assert user.email == "test@example.com"
    assert user.id is not None
\`\`\`
```

### Microagent 类型

**来源：**`openhands/microagent/types.py:11-15`

```python
class MicroagentType(str, Enum):
    KNOWLEDGE = 'knowledge'       # Triggered by keywords in conversation
    REPO_KNOWLEDGE = 'repo'       # Always active (project-specific)
    TASK = 'task'                 # Requires user input, triggered by /command
```

**1. 知识型 Microagent（`type: knowledge`）**
- **目的**：在用户对话命中相关关键字时，提供领域知识
- **激活方式**：对用户消息进行关键字匹配后自动触发
- **例子**：语言最佳实践（Python/JavaScript）、框架指南（React/Django）、工具使用（Git/Docker）
- **典型场景**：用户提到 “react hooks” → 将 React 相关 microagent 内容加入 prompt

**2. 仓库型 Microagent（`type: repo`）**
- **目的**：表达项目特有的知识与约定
- **激活方式**：在该仓库工作时始终启用（always active）
- **位置**：`.openhands/microagents/repo.md`，或兼容 `.cursorrules` / `AGENTS.md`
- **例子**：代码审查标准、发布流程、架构决策
- **典型场景**：每次 prompt 都会包含仓库的编码规范

**3. 任务型 Microagent（`type: task`）**
- **目的**：自动化需要用户输入参数的复杂工作流
- **激活方式**：通过显式的 `/` 命令调用（如 `/deploy`、`/refactor`）
- **输入变量**：在 frontmatter 中声明，并从 `${variable_name}` 占位符提取
- **例子**：`/deploy ${environment} ${version}`、`/create_pr ${title}`
- **典型场景**：用户输入 `/deploy production v1.2.3` → 执行部署任务并注入变量

### 为什么这对 AI Code Review 很重要

OpenHands 的 microagent 架构为构建“专项审查能力”提供了很多可复用模式：

1. **模块化专业能力**：把安全审查、风格审查、逻辑审查、测试建议拆成不同 microagent
2. **上下文感知激活**：只在发现安全相关修改时才加载更昂贵/更长的安全知识
3. **仓库可定制**：每个代码库都可以定义自己的 review 规则与约定
4. **任务自动化**：将 `/review_security`、`/suggest_tests` 作为预定义的审查工作流
5. **知识复用**：在团队/项目之间共享 microagents（甚至作为公共 registry）

**源码参考：**
- Microagent 定义：`openhands/microagent/microagent.py`
- 类型系统：`openhands/microagent/types.py`
- 加载与集成：`openhands/memory/memory.py`
- 公共 microagents：`openhands/microagents/`（全局 registry）

---

## Microagent 架构

OpenHands 的 microagent 系统可拆成四层：**存储（Markdown 文件）**、**加载（frontmatter 解析）**、**匹配（trigger 评估）**、**集成（通过 Memory 组件注入 prompt）**。

### 类层级

**来源：**`openhands/microagent/microagent.py:16-340`

```
BaseMicroagent (abstract base with common loading logic)
├── KnowledgeMicroagent (triggered by keywords)
│   └── TaskMicroagent (requires user input via /commands)
└── RepoMicroagent (always active project context)
```

**BaseMicroagent：**`openhands/microagent/microagent.py:16-186`

```python
class BaseMicroagent(BaseModel):
    name: str  # Unique identifier (derived from file path or metadata)
    content: str  # Markdown content (instructions, guidelines, examples)
    metadata: MicroagentMetadata  # Frontmatter data (type, triggers, inputs, etc.)
    source: str  # File path for debugging/reloading
    type: MicroagentType  # KNOWLEDGE, REPO_KNOWLEDGE, or TASK
    
    @classmethod
    def load(cls, path: Path, microagent_dir: Path | None, file_content: str | None) -> 'BaseMicroagent':
        """Load microagent from markdown file with frontmatter."""
        # Parse frontmatter using python-frontmatter library
        loaded = frontmatter.load(file_io)
        content = loaded.content
        metadata = MicroagentMetadata(**loaded.metadata)
        
        # Infer type based on metadata:
        # 1. If inputs exist → TASK
        # 2. If triggers exist → KNOWLEDGE  
        # 3. Else → REPO_KNOWLEDGE
        
        # Return appropriate subclass (KnowledgeMicroagent, TaskMicroagent, RepoMicroagent)
        return subclass_map[inferred_type](...)
```

**关键设计点：**

1. **类型推断（Type Inference）**：根据 metadata 的存在性推断类型（inputs → TASK；triggers → KNOWLEDGE；两者都没有 → REPO）
2. **名称派生（Name Derivation）**：从相对路径派生 name（例如 `python/testing.md` → `python/testing`）
3. **第三方兼容**：对 `.cursorrules`、`AGENTS.md` 等文件做特殊处理
4. **Schema 校验**：用 Pydantic model 校验 frontmatter schema

### Metadata Schema

**来源：**`openhands/microagent/types.py:23-33`

```python
class MicroagentMetadata(BaseModel):
    name: str = 'default'
    type: MicroagentType = Field(default=MicroagentType.REPO_KNOWLEDGE)
    version: str = Field(default='1.0.0')
    agent: str = Field(default='CodeActAgent')  # Which agent class should use this
    triggers: list[str] = []  # Keywords for KNOWLEDGE type
    inputs: list[InputMetadata] = []  # Variables for TASK type
    mcp_tools: MCPConfig | None = None  # Optional MCP tool servers
```

Metadata 示例：

```yaml
---
name: react_hooks
type: knowledge
version: 1.2.0
agent: CodeActAgent
triggers:
  - react hook
  - useState
  - useEffect
  - useContext
---
```

### 加载架构

**三层加载层级：**

```
┌───────────────────────────────────────────────────────────────┐
│                        Memory Component                        │
│             (Manages microagent lifecycle)                     │
└───────────────────────────────┬───────────────────────────────┘
                                │
                ┌───────────────┴───────────────┐
                │                               │
                ▼                               ▼
┌───────────────────────────┐   ┌───────────────────────────┐
│  Global Microagents       │   │  User Microagents         │
│                           │   │                           │
│  Location:                │   │  Location:                │
│  openhands/microagents/   │   │  ~/.openhands/microagents/│
│                          │   │                           │
│  Scope: Public/shared     │   │  Scope: User-specific     │
│  Examples:                │   │  Examples:                │
│  - Python best practices  │   │  - Custom workflows       │
│  - React patterns         │   │  - Team conventions       │
│  - Git workflows          │   │  - Personal shortcuts     │
└───────────────────────────┘   └───────────────────────────┘
                │                               │
                └───────────────┬───────────────┘
                                │
                                ▼
                ┌───────────────────────────────┐
                │  Workspace Microagents        │
                │                               │
                │  Location:                    │
                │  .openhands/microagents/      │
                │  .cursorrules                 │
                │  AGENTS.md                    │
                │                               │
                │  Scope: Project-specific      │
                │  Examples:                    │
                │  - Code review standards      │
                │  - Architecture decisions     │
                │  - Deployment procedures      │
                └───────────────────────────────┘
```

**加载顺序：**`openhands/memory/memory.py:78-85, 295-332`

```python
class Memory:
    def __init__(self, event_stream, sid):
        # 1. Load global microagents (shipped with OpenHands)
        self._load_global_microagents()
        
        # 2. Load user microagents (from ~/.openhands/microagents/)
        self._load_user_microagents()
        
        # 3. Workspace microagents loaded later via load_user_workspace_microagents()
        #    (called after repository clone)

    def _load_global_microagents(self):
        """Load from openhands/microagents/"""
        repo_agents, knowledge_agents = load_microagents_from_dir(GLOBAL_MICROAGENTS_DIR)
        self.knowledge_microagents.update(knowledge_agents)
        self.repo_microagents.update(repo_agents)
    
    def _load_user_microagents(self):
        """Load from ~/.openhands/microagents/"""
        if USER_MICROAGENTS_DIR.exists():
            repo_agents, knowledge_agents = load_microagents_from_dir(USER_MICROAGENTS_DIR)
            self.knowledge_microagents.update(knowledge_agents)
            self.repo_microagents.update(repo_agents)
    
    def load_user_workspace_microagents(self, user_microagents: list[BaseMicroagent]):
        """Load workspace-specific microagents after repository clone."""
        for microagent in user_microagents:
            if isinstance(microagent, KnowledgeMicroagent):
                self.knowledge_microagents[microagent.name] = microagent
            elif isinstance(microagent, RepoMicroagent):
                self.repo_microagents[microagent.name] = microagent
```

**名称冲突的处理（Name Collision Resolution）：**  
后加载的 microagent 会覆盖先加载的同名 microagent：

- Global < User < Workspace

这个规则让用户或项目可以在不改动 OpenHands 内置 microagents 的前提下，按需定制（override）或替换内置的知识/规则。

### 目录扫描（Directory Scanning）

**来源：**`openhands/microagent/microagent.py:276-340`

```python
def load_microagents_from_dir(microagent_dir: Path) -> tuple[dict, dict]:
    """Recursively load all .md files from microagent_dir."""
    repo_agents = {}
    knowledge_agents = {}
    
    # Find special files in repo root (.cursorrules, AGENTS.md)
    special_files = []
    repo_root = microagent_dir.parent.parent
    if (repo_root / '.cursorrules').exists():
        special_files.append(repo_root / '.cursorrules')
    for agents_filename in ['AGENTS.md', 'agents.md', 'AGENT.md', 'agent.md']:
        if (repo_root / agents_filename).exists():
            special_files.append(repo_root / agents_filename)
            break
    
    # Recursively find all .md files (except README.md)
    md_files = [f for f in microagent_dir.rglob('*.md') if f.name != 'README.md']
    
    # Load all files
    for file in chain(special_files, md_files):
        agent = BaseMicroagent.load(file, microagent_dir)
        if isinstance(agent, RepoMicroagent):
            repo_agents[agent.name] = agent
        elif isinstance(agent, KnowledgeMicroagent):
            knowledge_agents[agent.name] = agent
    
    return repo_agents, knowledge_agents
```

**支持的文件模式：**

- `.openhands/microagents/**/*.md`（任意深度；路径结构会映射为层级化 name）
- `.cursorrules`（兼容 Cursor AI）
- `AGENTS.md` / `agents.md`（兼容 GitHub Spark）
- `.openhands_instructions`（legacy 格式）

### 与 Memory 系统的集成

microagent 的内容最终会通过 Memory 组件注入 prompt；在 OpenHands 的事件体系里，这通常体现为由 `RecallObservation` 承载的一段“回忆/召回”上下文。

**工作区上下文召回（Workspace Context Recall）：**`openhands/memory/memory.py:108-223`

在用户第一条消息到来时，Memory 会构造一个 `RecallObservation`，其中包含：

1. **仓库信息**：名称、目录、分支等
2. **运行时信息**：可用 hosts、自定义 secrets、工作目录等
3. **Repo microagents**：所有 repo 类型 microagents 的内容（always active）
4. **命中的知识**：与用户消息触发匹配的 knowledge microagents

```python
def _on_workspace_context_recall(self, event: RecallAction) -> RecallObservation | None:
    # Collect repo instructions from ALL repo microagents
    repo_instructions = ''
    for microagent in self.repo_microagents.values():
        if repo_instructions:
            repo_instructions += '\n\n'
        repo_instructions += microagent.content
    
    # Find knowledge microagents triggered by query
    microagent_knowledge = self._find_microagent_knowledge(event.query)
    
    # Return observation with all context
    return RecallObservation(
        recall_type=RecallType.WORKSPACE_CONTEXT,
        repo_instructions=repo_instructions,
        microagent_knowledge=microagent_knowledge,
        ...
    )
```

**知识召回（Knowledge Recall）：**`openhands/memory/memory.py:225-244`

在后续消息中，Memory 会继续检查是否有 knowledge microagent 被触发：

```python
def _find_microagent_knowledge(self, query: str) -> list[MicroagentKnowledge]:
    """Find microagent knowledge based on trigger matching."""
    recalled_content = []
    
    for name, microagent in self.knowledge_microagents.items():
        trigger = microagent.match_trigger(query)
        if trigger:
            logger.info(f"Microagent '{name}' triggered by keyword '{trigger}'")
            recalled_content.append(
                MicroagentKnowledge(
                    name=microagent.name,
                    trigger=trigger,
                    content=microagent.content
                )
            )
    
    return recalled_content
```

**触发匹配（Trigger Matching）：**`openhands/microagent/microagent.py:203-212`

```python
class KnowledgeMicroagent(BaseMicroagent):
    def match_trigger(self, message: str) -> str | None:
        """Case-insensitive substring match."""
        message = message.lower()
        for trigger in self.triggers:
            if trigger.lower() in message:
                return trigger  # Return first match
        return None
```

这种“大小写不敏感的子串匹配”实现非常简单，保证了低门槛的可用性；但代价是可能出现误触发（false positives）。更复杂的系统可以进一步引入：语义匹配、负向触发词、正则/分词边界、或基于 embedding 的检索。

---

## 技能发现与加载（Skill Discovery & Loading）

OpenHands 的 microagent 技能发现机制会从多个位置自动加载 microagents，并通过优先级规则处理覆盖/冲突。

### 发现位置（Discovery Locations）

**1）全局 Microagents 目录（Global Microagents Directory）**

**位置：**`openhands/microagents/`  
**作用域：**随 OpenHands 一起发布，所有用户可用  
**内容类型：**通用编程知识、常见框架与工具

```
openhands/microagents/
├── python/
│   ├── testing.md          # → microagent name: "python/testing"
│   ├── async.md            # → microagent name: "python/async"
│   └── typing.md           # → microagent name: "python/typing"
├── javascript/
│   ├── react-hooks.md      # → microagent name: "javascript/react-hooks"
│   └── nodejs-streams.md   # → microagent name: "javascript/nodejs-streams"
├── git/
│   └── workflows.md        # → microagent name: "git/workflows"
└── docker/
    └── best-practices.md   # → microagent name: "docker/best-practices"
```

**名称派生规则（Name Derivation）：**以 `microagents/` 为根的相对路径作为 name，并去掉 `.md` 扩展名。

**2）用户 Microagents 目录（User Microagents Directory）**

**位置：**`~/.openhands/microagents/`  
**作用域：**用户自定义（个人工作流、团队约定等）  
**优先级：**同名情况下覆盖全局 microagents

```bash
# Setup user microagents
mkdir -p ~/.openhands/microagents/custom
cat > ~/.openhands/microagents/custom/myworkflow.md <<'EOF'
---
name: deploy_workflow
type: task
triggers:
  - /deploy
inputs:
  - name: environment
    description: Target environment (staging/production)
  - name: version
    description: Version tag to deploy
---

# Deployment Workflow

Deploy application to ${environment} with version ${version}.

Steps:
1. Run tests: `npm test`
2. Build: `npm run build`
3. Deploy: `./deploy.sh ${environment} ${version}`
4. Verify: `curl https://${environment}.example.com/health`
EOF
```

**3）工作区 Microagents（Workspace Microagents）**

**位置：**项目仓库中的 `.openhands/microagents/`  
**作用域：**项目特定规则（review 标准、架构决策、发布流程等）  
**优先级：**最高（覆盖全局与用户 microagents）

```
my-project/
├── .openhands/
│   └── microagents/
│       ├── repo.md              # Always active repository context
│       ├── code-review.md       # Code review standards
│       └── architecture.md      # Architecture decisions
├── .cursorrules                 # Cursor AI compatibility
├── AGENTS.md                    # GitHub Spark compatibility
└── .openhands_instructions      # Legacy format (deprecated)
```

### 加载过程（Loading Process）

Memory 初始化时会加载全局与用户 microagents；工作区 microagents 通常在仓库 clone 完成后再加载。

**Phase 2：用户加载（User Loading）**（`openhands/memory/memory.py:305-332`）

```python
def _load_user_microagents(self) -> None:
    """Load from ~/.openhands/microagents/ (user-specific)."""
    # Create directory if doesn't exist
    if not USER_MICROAGENTS_DIR.exists():
        USER_MICROAGENTS_DIR.mkdir(parents=True, exist_ok=True)
        return
    
    # Load and merge with globals (user microagents override)
    repo_agents, knowledge_agents = load_microagents_from_dir(USER_MICROAGENTS_DIR)
    
    for name, agent in knowledge_agents.items():
        if name in self.knowledge_microagents:
            logger.info(f"User microagent '{name}' overrides global microagent")
        self.knowledge_microagents[name] = agent
    
    for name, agent in repo_agents.items():
        if name in self.repo_microagents:
            logger.info(f"User repo microagent '{name}' overrides global")
        self.repo_microagents[name] = agent
```

**Phase 3：工作区加载（Workspace Loading）**（`openhands/memory/memory.py:273-293`）

```python
def load_user_workspace_microagents(self, user_microagents: list[BaseMicroagent]) -> None:
    """Load workspace microagents from cloned repository.
    
    This is called by agent_session after repository clone completes.
    Workspace microagents have highest priority and override both global and user.
    """
    logger.info(f'Loading workspace microagents: {[m.name for m in user_microagents]}')
    
    for microagent in user_microagents:
        if isinstance(microagent, KnowledgeMicroagent):
            if microagent.name in self.knowledge_microagents:
                logger.info(f"Workspace microagent '{microagent.name}' overrides previous")
            self.knowledge_microagents[microagent.name] = microagent
        
        elif isinstance(microagent, RepoMicroagent):
            if microagent.name in self.repo_microagents:
                logger.info(f"Workspace repo microagent '{microagent.name}' overrides previous")
            self.repo_microagents[microagent.name] = microagent
```

### 优先级规则（Precedence Resolution）

当多个 microagent 同名时，后加载者覆盖先加载者：

```
Global (Lowest)
  ↓ (override)
User
  ↓ (override)
Workspace (Highest)
```

**示例场景：**

1. 全局 microagent：`openhands/microagents/python/testing.md`（triggers：`["pytest", "unittest"]`）
2. 用户 microagent：`~/.openhands/microagents/python/testing.md`（triggers：`["pytest", "pytest-bdd"]`）
3. 实际生效：用户版本（triggers：`["pytest", "pytest-bdd"]`）

**典型用途：**用户更偏好 `pytest-bdd` 而不是原生 `pytest` 风格，于是覆盖全局 testing microagent。

### 文件格式校验（File Format Validation）

**Frontmatter 解析：**`openhands/microagent/microagent.py:87-122`

```python
def load(cls, path: Path, ...) -> 'BaseMicroagent':
    # Parse frontmatter with python-frontmatter
    file_io = io.StringIO(file_content)
    loaded = frontmatter.load(file_io)
    content = loaded.content
    metadata_dict = loaded.metadata or {}
    
    # Validate with Pydantic
    try:
        metadata = MicroagentMetadata(**metadata_dict)
        
        # Special validation for MCP tools
        if metadata.mcp_tools:
            if not metadata.mcp_tools.stdio_servers:
                raise MicroagentValidationError(
                    f'Microagent {metadata.name} has MCP tools but no stdio servers'
                )
    except Exception as e:
        # Provide helpful error messages
        if 'type' in metadata_dict and metadata_dict['type'] not in valid_types:
            raise MicroagentValidationError(
                f'Invalid type: "{metadata_dict["type"]}". '
                f'Valid types: {valid_types}'
            )
        raise MicroagentValidationError(f'Validation error in {path.name}: {e}')
```

**常见校验错误：**

1. **非法类型**：`type: knowledg`（拼写错误）→ 必须是 `knowledge` / `repo` / `task`
2. **缺少 name**：在不使用“从路径派生 name”的情况下，没有 `name` 字段
3. **MCP 配置不完整**：声明了 MCP tools 但缺少 stdio servers
4. **Frontmatter 损坏**：YAML 语法错误

### 第三方工具兼容（Third-Party Integration）

OpenHands 支持从其他 AI 编程工具导入/复用类似“规则文件”的配置。

**Cursor Rules：**`.cursorrules`

```python
# .cursorrules file is treated as RepoMicroagent named "cursorrules"
if path.name == '.cursorrules':
    return RepoMicroagent(
        name='cursorrules',
        content=file_content,
        metadata=MicroagentMetadata(name='cursorrules'),
        source=str(path),
        type=MicroagentType.REPO_KNOWLEDGE
    )
```

**GitHub Spark Agents：**`AGENTS.md` / `agents.md`

```python
# AGENTS.md is treated as RepoMicroagent named "agents"
if path.name.lower() in ['agents.md', 'agent.md']:
    return RepoMicroagent(
        name='agents',
        content=file_content,
        metadata=MicroagentMetadata(name='agents'),
        source=str(path),
        type=MicroagentType.REPO_KNOWLEDGE
    )
```

这让已经在使用 Cursor 或 GitHub Spark 的团队可以更平滑地迁移到 OpenHands，而不必从头改写自己的 agent 配置文件。

---

## Agent 委派系统

microagents 主要解决的是**知识注入（knowledge injection）**；而在复杂、多步骤的工作流里，OpenHands 还支持通过 **agent delegation（委派）**把子任务交给“专职子 agent”，并让子 agent 拥有独立的执行上下文。

### 委派 vs Microagents

| 特性 | Microagents | Agent 委派 |
|---|---|---|
| **目的** | 注入领域知识 | 独立执行子任务 |
| **执行方式** | 被动（内容加入 prompt） | 主动（运行自己的 `step()` 循环） |
| **状态** | 无状态（仅内容） | 有状态（独立 `State`） |
| **事件流** | 共享父事件流 | 事件范围隔离（range isolate） |
| **使用场景** | 语言最佳实践、规范提醒 | 安全审计、生成测试、运行工具链 |

**示例：安全审查工作流**

使用 **microagents**：

```markdown
---
name: security_review
type: knowledge
triggers:
    - security
    - vulnerability
    - authentication
---

# Security Review Guidelines

When reviewing code for security:
1. Check for SQL injection (use parameterized queries)
2. Validate all user input
3. Use bcrypt for password hashing
...
```

使用 **delegation**：

```python
# Parent agent delegates to SecurityAgent
delegate_action = AgentDelegateAction(
        agent='SecurityAgent',
        inputs={'task': 'Audit authentication code in src/auth.py'}
)
event_stream.add_event(delegate_action, EventSource.AGENT)

# SecurityAgent runs independently, returns results via delegate
```

**何时用哪个：**

- **Microagents**：快速注入专项经验（Python 习惯用法、React hooks 约定）
- **Delegation**：需要工具执行的复杂流程（运行扫描器、生成完整测试套件、输出审计报告）

### Microagent 辅助的委派

OpenHands 会把两种模式结合起来：**被委派的子 agent 也可以加载自己的 microagents**，让“专职 agent + 专职知识库”成为可能。

**来源：**`openhands/controller/agent_controller.py:742-788`

```python
async def start_delegate(self, action: AgentDelegateAction):
        """Start specialist agent for subtask."""
        agent_cls = Agent.get_cls(action.agent)
        agent_config = self.agent_configs.get(action.agent, self.agent.config)
    
        # Create delegate agent (e.g., SecurityAgent, TestAgent)
        delegate_agent = agent_cls(config=agent_config, llm_registry=self.agent.llm_registry)
    
        # Create isolated state for delegate
        state = State(
                session_id=self.id + '-delegate',
                inputs=action.inputs,
                delegate_level=self.state.delegate_level + 1,  # Increment depth
                start_id=self.event_stream.get_latest_event_id() + 1,  # Isolate events
                metrics=self.state.metrics,  # Share metrics for cost tracking
        )
    
        # Delegate controller subscribes to same event stream but different range
        self.delegate = AgentController(
                agent=delegate_agent,
                event_stream=self.event_stream,
                initial_state=state,
                is_delegate=True,  # Don't subscribe to all events
        )
```

**委派事件隔离（Delegate Event Isolation）：**

```
Event Stream (shared):
├── [0-99]    Parent agent events
├── [100]     AgentDelegateAction (parent → security audit)
├── [101-199] Delegate agent events (SecurityAgent)
│   ├── [101] MessageAction (task: "Audit auth code")
│   ├── [102] FileReadAction (src/auth.py)
│   ├── [103] FileReadObservation (auth code content)
│   ├── [104] CmdRunAction (run semgrep)
│   ├── [105] CmdOutputObservation (vuln findings)
│   └── [106] AgentFinishAction (security report)
├── [200]     AgentDelegateObservation (delegate results)
└── [201+]    Parent agent resumes
```

一个实用的隔离直觉是：delegate 在自己的事件区间内推理与执行；父 agent 通过委派观察事件拿到结果后再继续主流程。

### 基于 agent 类型的 microagent 专业化

不同 agent 类可以基于 frontmatter 的 `metadata.agent` 字段加载不同 microagents，从而实现“按 agent 专业化的知识库”。

```yaml
---
name: react_security
type: knowledge
agent: SecurityAgent  # Only loaded by SecurityAgent
triggers:
    - react
    - xss
    - dangerouslySetInnerHTML
---

# React Security Patterns

When auditing React code:
1. Flag `dangerouslySetInnerHTML` usage
2. Check for XSS in user-generated content rendering
3. Validate sanitization libraries (DOMPurify, etc.)
...
```

---

## 知识集成

OpenHands 会通过 **ConversationMemory** 组件，把 microagents 的内容（以及 `RecallObservation` 事件）转换为 LLM 能理解的消息格式，从而完成“把仓库规则 + 触发知识”注入到下一轮推理的过程。

### Prompt 构建流程（Prompt Construction Flow）

```
┌────────────────────────────────────────────────────────────────┐
│  User Message: "Fix the authentication bug in src/auth.py"    │
└─────────────────────┬──────────────────────────────────────────┘
                                            │
                                            ▼
┌────────────────────────────────────────────────────────────────┐
│              Memory.on_event(MessageAction)                     │
│                                                                  │
│  1. Detect first user message → RecallType.WORKSPACE_CONTEXT   │
│  2. Create RecallAction(query="Fix authentication bug...")     │
│  3. Find triggered microagents:                                │
│     - Match "authentication" → security/auth.md                │
│     - Match "bug" → debugging/common-bugs.md                   │
│  4. Emit RecallObservation with microagent content             │
└─────────────────────┬──────────────────────────────────────────┘
                                            │
                                            ▼
┌────────────────────────────────────────────────────────────────┐
│         ConversationMemory.get_messages(state.view)            │
│                                                                  │
│  Converts events → OpenAI message format:                       │
│                                                                  │
│  [                                                              │
│    {                                                            │
│      "role": "system",                                          │
│      "content": "You are CodeActAgent..."                      │
│    },                                                           │
│    {                                                            │
│      "role": "user",                                            │
│      "content": "Fix the authentication bug in src/auth.py"    │
│    },                                                           │
│    {                                                            │
│      "role": "assistant",                                       │
│      "content": "<workspace_context>                           │
│                   Repository: myapp                             │
│                   Branch: main                                  │
│                                                                  │
│                   === Repository Guidelines ===                 │
│                   [Content from repo.md]                        │
│                                                                  │
│                   === Triggered Knowledge ===                   │
│                   Microagent: security/auth                     │
│                   Trigger: authentication                       │
│                   [Authentication best practices...]            │
│                                                                  │
│                   Microagent: debugging/common-bugs             │
│                   Trigger: bug                                  │
│                   [Common debugging patterns...]                │
│                  </workspace_context>"                          │
│    }                                                            │
│  ]                                                              │
└─────────────────────┬──────────────────────────────────────────┘
                                            │
                                            ▼
┌────────────────────────────────────────────────────────────────┐
│                 LLM Completion Call                             │
│  Agent sees full context including microagent knowledge        │
└────────────────────────────────────────────────────────────────┘
```

### RecallObservation 结构

**来源：**`openhands/memory/types.py`（由调用点推断）

```python
@dataclass
class RecallObservation(Observation):
        """Observation containing workspace context and triggered microagents."""
        recall_type: RecallType  # WORKSPACE_CONTEXT or KNOWLEDGE
    
        # Repository metadata
        repo_name: str = ''
        repo_directory: str = ''
        repo_branch: str = ''
    
        # Repository instructions (from RepoMicroagents)
        repo_instructions: str = ''
    
        # Triggered microagent knowledge
        microagent_knowledge: list[MicroagentKnowledge] = field(default_factory=list)
    
        # Runtime context
        runtime_hosts: dict[str, str] = field(default_factory=dict)
        working_dir: str = ''
        date: str = ''
    
        # Other context
        conversation_instructions: str = ''
        additional_agent_instructions: str = ''
```

**MicroagentKnowledge 结构：**

```python
@dataclass
class MicroagentKnowledge:
        name: str         # Microagent name (e.g., "security/auth")
        trigger: str      # Which trigger matched (e.g., "authentication")
        content: str      # Microagent markdown content
```

### Prompt 模板渲染（Template Rendering）

`ConversationMemory` 使用 Jinja2 模板把 `RecallObservation` 格式化为更可读的上下文块。

**模板示例（假设）：**

```jinja2
<workspace_context>
{% if repo_name %}
Repository: {{ repo_name }}
Branch: {{ repo_branch }}
Working Directory: {{ repo_directory }}
{% endif %}

{% if repo_instructions %}
=== Repository Guidelines ===
{{ repo_instructions }}
{% endif %}

{% if microagent_knowledge %}
=== Relevant Knowledge ===
{% for knowledge in microagent_knowledge %}

## {{ knowledge.name }} (triggered by: "{{ knowledge.trigger }}")
{{ knowledge.content }}

{% endfor %}
{% endif %}

{% if additional_agent_instructions %}
=== Additional Instructions ===
{{ additional_agent_instructions }}
{% endif %}
</workspace_context>
```

**渲染后的示意输出：**

```
<workspace_context>
Repository: myapp
Branch: main
Working Directory: /workspace/myapp

=== Repository Guidelines ===
This is a Django REST API project.
Follow PEP 8 style guidelines.
All API endpoints must have tests.

=== Relevant Knowledge ===

## security/auth (triggered by: "authentication")
# Authentication Best Practices

1. Always use Django's built-in authentication
2. Never store passwords in plaintext
3. Use JWT tokens for API authentication
...

## debugging/common-bugs (triggered by: "bug")
# Common Debugging Patterns

When fixing bugs:
1. Write failing test first
2. Reproduce locally
3. Use debugger (pdb) to inspect state
...

</workspace_context>
```

### token 预算考量（Token Budget Considerations）

microagent 内容可能消耗显著 token。OpenHands 主要通过以下策略缓解：

**1）选择性激活（Selective Activation）：**
- 只有 KNOWLEDGE microagents 会按触发条件注入（不会把所有知识都塞进 prompt）
- REPO microagents 通常始终注入（但一般较短）

**2）与压缩机制集成（Condensation Integration）：**
- `RecallObservation` 可由 `LLMSummarizingCondenser` 参与压缩
- 当上下文窗口接近上限时，可对较长 microagent 内容做摘要/凝缩

**3）惰性注入（Lazy Loading）：**
- microagents 启动时加载（便于管理与匹配）
- 但内容只在触发/需要时注入

**成本示例：**

```
Repository with:
- 3 repo microagents (500 tokens each) → 1,500 tokens (always included)
- 50 knowledge microagents (1,000 tokens each) → 50,000 tokens total
- User message triggers 2 knowledge microagents → 2,000 tokens

Total overhead per request: 3,500 tokens
Without selective triggering: 51,500 tokens (15x more!)
```

### MCP 工具集成（MCP Tools Integration）

microagent 可以通过 frontmatter 声明 MCP（Model Context Protocol）工具服务器配置：

```yaml
---
name: github_integration
type: knowledge
triggers:
    - github
    - pull request
    - issues
mcp_tools:
    stdio_servers:
        - command: npx
            args: ["-y", "@modelcontextprotocol/server-github"]
            env:
                GITHUB_TOKEN: ${GITHUB_TOKEN}
---

# GitHub Integration

Use the github_* tools to interact with GitHub:
- github_create_pr: Create pull requests
- github_list_issues: List repository issues
- github_comment: Add comments
...
```

**MCP Server 生命周期（概念性流程）：**

1. microagent 被触发 → Memory 发现 `mcp_tools` 配置
2. 启动 MCP server 进程（stdio 通信）
3. agent 获取 MCP server 提供的额外工具定义
4. agent 将 MCP 工具与内置工具一起使用
5. microagent 不再需要时关闭 MCP server

这种方式使得“工具集”也可以跟随上下文动态加载：只有在 GitHub 相关任务出现时，才注入/启用 GitHub 工具。

### Prompt 拼接与上下文块

**来源：**`openhands/memory/memory.py:146-223`

repo instructions 与触发的 microagent knowledge 会被拼接到同一个上下文块中：

```python
def _on_workspace_context_recall(self, event: RecallAction) -> RecallObservation | None:
        # Collect repo instructions from ALL repo microagents
        repo_instructions = ''
        for microagent in self.repo_microagents.values():
                if repo_instructions:
                        repo_instructions += '\n\n'  # Separate microagents
                repo_instructions += microagent.content
    
        # Find triggered knowledge microagents
        microagent_knowledge = self._find_microagent_knowledge(event.query)
    
        # Build observation
        obs = RecallObservation(
                recall_type=RecallType.WORKSPACE_CONTEXT,
                repo_name=self.repository_info.repo_name if self.repository_info else '',
                repo_instructions=repo_instructions,
                microagent_knowledge=microagent_knowledge,
                content='Added workspace context',
                ...
        )
        return obs
```

**分隔策略（Separation Strategy）：**

- **Repo Instructions**：始终注入；使用 `\n\n` 分隔不同 repo microagents
- **Knowledge**：只注入被触发的 microagents；每条 knowledge 还会带上 name 与 trigger 以便解释“为什么被召回”

对 LLM 的好处是：

1. 始终遵循项目规范（repo microagents）
2. 只在需要时获取专项经验（knowledge microagents）
3. 能理解召回原因（trigger 字段）

---

## Prompt 构建与上下文

*待补充（与英文原文保持一致：To be filled）*

---

## 与其他项目的对比

在本仓库分析的项目里，OpenHands 的 microagent 体系属于相对**独特**的路线：很多系统要么偏向单体 system prompt，要么是简单的 RAG，而 OpenHands 直接提供了可组合、可覆盖、可分层的知识单元。

### 特性对比矩阵（Feature Comparison Matrix）

| 特性 | OpenHands | Aider | PR-Agent | Continue | Sweep |
|---|---|---|---|---|---|
| **模块化知识** | ✅ microagents | ❌ 单体 prompt | ⚠️ 自定义 prompts | ❌ 单一 system prompt | ❌ 硬编码 prompts |
| **关键字触发** | ✅ 每个 microagent 独立触发 | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **仓库上下文** | ✅ RepoMicroagents | ⚠️ `.aider.conf` | ⚠️ `.pr_agent.toml` | ⚠️ `.continuerc` | ❌ 无 |
| **用户自定义** | ✅ `~/.openhands/microagents/` | ⚠️ 配置能力有限 | ⚠️ YAML 配置 | ⚠️ JSON 配置 | ❌ 无 |
| **第三方兼容** | ✅ `.cursorrules`、`AGENTS.md` | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **任务自动化** | ✅ TaskMicroagents | ❌ 无 | ⚠️ 工具配置驱动 | ❌ 无 | ❌ 无 |
| **动态工具加载** | ✅ MCP 集成 | ❌ 无 | ❌ 无 | ⚠️ context providers | ❌ 无 |
| **多层加载** | ✅ Global/User/Workspace | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **覆盖优先级** | ✅ Workspace > User > Global | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **按 agent 专业化** | ✅ per-agent microagents | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |
| **公共 registry** | ✅ `openhands/microagents/` | ❌ 无 | ❌ 无 | ❌ 无 | ❌ 无 |

### 独特差异点（Unique Differentiators）

**1）可组合的知识架构（Composable Knowledge Architecture）**

OpenHands：

```yaml
# Can combine multiple specialized microagents
User asks: "Add React authentication with Auth0"

Triggered microagents:
- javascript/react-hooks.md (trigger: "react")
- security/auth.md (trigger: "authentication")
- integrations/auth0.md (trigger: "auth0")

LLM sees: React patterns + Auth best practices + Auth0 specifics
```

其他系统的典型形态：

- **Aider**：一段相对固定的 system prompt（例如 ~2K tokens），对所有任务基本一致
- **PR-Agent**：按工具（review/improve/describe）分 prompt，但每个 prompt 内仍是单体
- **Continue**：一个从配置加载的单一 system prompt
- **Sweep**：把 prompts 以字符串硬编码在源码里

**2）三层覆盖系统（Three-Tier Override System）**

OpenHands：

```
Global (openhands/microagents/python/testing.md):
    "Use pytest for all tests"

User (~/.openhands/microagents/python/testing.md):
    "Use pytest-bdd for behavior-driven testing"

Workspace (.openhands/microagents/python/testing.md):
    "Use unittest (legacy codebase requirement)"

Active: "Use unittest" ← Workspace wins
```

对比：

- **Aider**：单个 `.aider.conf`，没有“全局/用户/工作区”的明确分层覆盖
- **PR-Agent**：仓库根 `.pr_agent.toml`，没有 global/user 层
- **Continue**：用户家目录或工作区的 `.continuerc`，但覆盖语义不同、也不以 microagent 为核心
- **Sweep**：基本无定制机制

**3）关键字驱动激活（Keyword-Driven Activation）**

OpenHands：

```python
# Only loads relevant knowledge
User: "Fix SQL injection in login"
→ Triggers: security/sql-injection.md, web/authentication.md

User: "Add unit tests for parser"  
→ Triggers: python/testing.md, testing/unit-tests.md

Different triggers, different context!
```

对比：

- 许多系统对所有任务都塞同一份 system prompt
- 没有动态知识激活 → 会把大量无关上下文消耗掉 token

**4）第三方兼容（Third-Party Compatibility）**

OpenHands 会自动导入：

- `.cursorrules`（Cursor AI）
- `AGENTS.md`（GitHub Spark）
- `.openhands_instructions`（legacy 格式）

其他系统通常要求使用各自的专用配置格式，跨工具复用困难。

**5）MCP 工具集成（MCP Tool Integration）**

OpenHands：

```yaml
# Microagent can spawn external tool servers
---
name: database_tools
mcp_tools:
    stdio_servers:
        - command: npx
            args: ["-y", "@modelcontextprotocol/server-postgres"]
            env:
                DATABASE_URL: ${DATABASE_URL}
---
```

Continue 虽然有 context providers 的概念，但它不是围绕“microagent + 触发 + 工具”联动设计的；而 OpenHands 把“知识 + 工具”都纳入了可模块化、可按需加载的范式。

### 架构哲学对比（Architecture Philosophy Comparison）

OpenHands（模块化）：

```
Prompt = System + User Message + Repo Context + Triggered Microagents
                 ───┬───   ────┬────      ─────┬─────   ──────────┬──────────
    Hard-coded  Dynamic    Always on      Context-aware (0-N)
```

Aider/Continue（单体）：

```
Prompt = System + User Message
                 ───┬───   ────┬────
        Everything  Dynamic
     in one file
```

PR-Agent（按工具拆分）：

```
Prompt_Review = ReviewSystemPrompt + PR Diff
Prompt_Improve = ImproveSystemPrompt + PR Diff
Prompt_Describe = DescribeSystemPrompt + PR Diff
                                    ─────────┬──────────
                                        Hard-coded per tool
```

Sweep（嵌入式字符串）：

```
Prompt = planner_prompt_str + User Issue
                 ───────┬───────     ──────┬──────
                 Python string     Dynamic
```

### 各路线的启示（Learnings from Each Approach）

**来自 Aider（简单 prompts）：**
- **优点**：容易理解，没有隐藏复杂性
- **缺点**：复杂领域不可扩展（把所有知识塞进一个 prompt 会爆炸）
- **OpenHands 的改进点**：microagents 保持“简单”同时把知识拆开

**来自 PR-Agent（工具拆分）：**
- **优点**：不同任务用不同 prompt（review vs improve vs describe）
- **缺点**：每个 prompt 内仍然是单体
- **OpenHands 的改进点**：按 agent 专业化 microagents（SecurityAgent ≠ CodeActAgent）

**来自 Continue（Context Providers）：**
- **优点**：上下文来源可扩展（代码库、文档、git 历史）
- **缺点**：不把“最佳实践/规范知识”作为一等公民
- **OpenHands 的改进点**：microagents 把“上下文 + 专项经验”合在一起

**来自 Sweep（GitHub 集成）：**
- **优点**：按任务拆分（计划、写代码、跑测试）
- **缺点**：prompts 常以 Python 字符串硬编码，不易用户化定制
- **OpenHands 的改进点**：TaskMicroagents 让自动化由用户可控的 Markdown 文件定义

### 何时选择哪种架构

**适合使用 OpenHands microagents 的场景：**
- 大型代码库、技术栈多样（需要同时覆盖 React + Python + Docker 等）
- 团队内有专项专家（安全团队维护安全 microagents、测试团队维护测试 microagents）
- 开源生态（公共 microagent registry）
- 多 agent 系统（不同 agent 需要不同知识）

**适合 Aider 式简单 prompts 的场景：**
- 项目小、技术栈单一
- 个人使用（不需要团队级定制）
- 快速原型（不想维护 microagents）

**适合 PR-Agent 式工具 prompts 的场景：**
- 用例窄（只做 PR review）
- 希望所有 PR 的 review 风格一致
- 不需要动态知识加载

**适合 Continue 式 context providers 的场景：**
- IDE 集成优先
- 更重视对文档/代码库的检索（RAG）而不是最佳实践注入
- 希望语义化查询 codebase

---

## 对 AI Review 服务的建议

基于 OpenHands 的 microagent 架构，这里给出一组可落地的建议，用来构建“模块化、可定制”的 AI 代码审查系统。

### 建议 1：用审查 microagents 承载专项分析能力

**对应模式（来自 OpenHands）：**把知识拆成可组合单元，并用触发条件激活。

**应用到 PR Review：**

为不同关注点建立专门的 review microagents，例如：

```yaml
# .review/microagents/security/sql-injection.md
---
name: security/sql-injection
type: knowledge
agent: SecurityReviewAgent
triggers:
  - sql
  - database
  - query
  - orm
version: 1.0.0
---

# SQL Injection Detection

When reviewing database code, check for:

## Red Flags
1. String concatenation in SQL queries
2. Unparameterized user input
3. Dynamic table/column names from user input

## Good Patterns
```python
# ✅ Good: Parameterized query
cursor.execute("SELECT * FROM users WHERE id = ?", (user_id,))

# ❌ Bad: String concatenation
cursor.execute(f"SELECT * FROM users WHERE id = {user_id}")
```

## Tools to Suggest
- semgrep with `sql-injection` rules
- Bandit security linter
- SQLMap for testing
```

**microagent 分类示例：**

| 类别 | microagent 示例 | triggers 示例 |
|---|---|---|
| **安全** | `sql-injection.md`, `xss.md`, `auth-bypass.md` | `sql`, `xss`, `authentication` |
| **性能** | `n-plus-one.md`, `caching.md`, `indexing.md` | `performance`, `slow`, `cache` |
| **测试** | `test-coverage.md`, `unittest-patterns.md` | `test`, `coverage`, `mock` |
| **风格** | `pep8.md`, `naming-conventions.md` | `style`, `naming`, `format` |
| **架构** | `solid-principles.md`, `dependency-injection.md` | `architecture`, `design`, `pattern` |

**收益：**

- **token 效率**：只在需要审数据库相关变更时才加载 SQL 知识
- **团队所有权**：安全团队维护安全 microagents，测试团队维护测试 microagents
- **易于更新**：修复误报/漏报 → 改一份 microagent 文件即可
- **可复用**：在多个项目/产品线的 review 系统之间共享 microagents

### 建议 2：引入“三层配置”以获得足够灵活性

**对应模式（来自 OpenHands）：**Global / User / Workspace 的分层覆盖。

**应用到 PR Review：**

```
Global Review Microagents (shared across organization)
├── .agentic-review/microagents/
│   ├── security/
│   │   ├── sql-injection.md
│   │   ├── xss.md
│   │   └── secrets-detection.md
│   ├── performance/
│   │   ├── n-plus-one.md
│   │   └── caching.md
│   └── testing/
│       └── coverage-standards.md

Team Review Microagents (team-specific standards)
├── ~/.agentic-review/microagents/
│   └── team-python/
│       ├── django-patterns.md      # Team uses Django
│       └── celery-best-practices.md

Project Review Microagents (project overrides)
├── .review/microagents/
│   ├── repo.md                     # Always active project context
│   └── legacy-exceptions.md        # Override org standards for legacy code
```

**优先级示例：**

```yaml
# Organization global: security/auth.md
"All authentication must use OAuth2"

# Team override: ~/.agentic-review/microagents/security/auth.md
"Use internal SSO (OAuth2 via Okta)"

# Project override: .review/microagents/security/auth.md
"Legacy project: Basic Auth acceptable (flagged for migration)"

Active rule: "Legacy project: Basic Auth acceptable"
```

**实现示例：**

```python
class ReviewMicroagentLoader:
    def __init__(self, pr_repo_path: str):
        self.microagents: dict[str, BaseMicroagent] = {}
        
        # Load in precedence order (later overrides earlier)
        self._load_global()       # Organization standards
        self._load_team()         # Team customizations
        self._load_project(pr_repo_path)  # Project exceptions
    
    def _load_global(self):
        """Load from /opt/agentic-review/microagents/"""
        global_agents = load_microagents_from_dir(GLOBAL_REVIEW_MICROAGENTS_DIR)
        self.microagents.update(global_agents)
    
    def _load_team(self):
        """Load from ~/.agentic-review/microagents/{team_name}/"""
        team = get_user_team()  # From LDAP, GitHub org, etc.
        team_dir = USER_MICROAGENTS_DIR / team
        if team_dir.exists():
            team_agents = load_microagents_from_dir(team_dir)
            for name, agent in team_agents.items():
                if name in self.microagents:
                    logger.info(f"Team microagent '{name}' overrides global")
                self.microagents[name] = agent
    
    def _load_project(self, repo_path: str):
        """Load from {repo}/.review/microagents/"""
        project_dir = Path(repo_path) / '.review' / 'microagents'
        if project_dir.exists():
            project_agents = load_microagents_from_dir(project_dir)
            for name, agent in project_agents.items():
                if name in self.microagents:
                    logger.info(f"Project microagent '{name}' overrides previous")
                self.microagents[name] = agent
```

### 建议 3：用 Task microagents 组织“可复用审查工作流”

**对应模式（来自 OpenHands）：**TaskMicroagents + 变量注入。

**应用到 PR Review：**

```yaml
# .review/microagents/workflows/security-audit.md
---
name: security_audit
type: task
triggers:
  - /security-audit
inputs:
  - name: scope
    description: "Audit scope: all, auth, api, data"
  - name: severity_threshold
    description: "Minimum severity to report: low, medium, high, critical"
version: 1.0.0
---

# Security Audit Workflow

Perform comprehensive security audit on ${scope} with ${severity_threshold}+ findings.

## Steps

1. **Static Analysis**
   - Run semgrep with security ruleset
   - Run Bandit (Python) or ESLint security plugin (JS)
   - Check for hard-coded secrets with truffleHog

2. **Dependency Audit**
   - Run `npm audit` or `pip-audit`
   - Check for known CVEs in dependencies
   - Flag outdated packages with security patches

3. **Code Pattern Analysis**
   - SQL injection patterns
   - XSS vulnerabilities
   - Authentication bypass risks
   - CSRF token validation

4. **Report Generation**
   - Group findings by severity
   - Link to remediation guides
   - Suggest code fixes

Only report findings with severity >= ${severity_threshold}.
```

**PR Review 中的使用示例：**

```
Comment on PR: /security-audit scope=auth severity_threshold=high

→ ReviewAgent sees:
  "Perform comprehensive security audit on auth with high+ findings.
   Steps: [full workflow]..."

→ Agent executes:
  1. Runs semgrep on authentication files
  2. Checks dependencies
  3. Analyzes auth code patterns
  4. Posts findings as PR comments
```

**其他 task microagent 的例子：**

- `/suggest-tests` → 为变更代码生成测试用例
- `/check-migrations` → 校验数据库 migration 的安全性
- `/review-performance` → 分析性能影响
- `/generate-docs` → 生成/更新文档
- `/security-audit` → 执行完整安全审查

### 建议 4：为仓库引入“始终生效”的 Repo Context microagent

**对应模式（来自 OpenHands）：**RepoMicroagent always active。

**应用到 PR Review：**

```yaml
# {repo}/.review/microagents/repo.md
---
name: repo_context
type: repo
version: 1.0.0
---

# MyApp Code Review Guidelines

## Project Overview
- **Type:** Django REST API + React frontend
- **Language:** Python 3.11, TypeScript 4.9
- **Architecture:** Microservices with PostgreSQL + Redis

## Review Priorities (in order)
1. Security vulnerabilities
2. Breaking API changes
3. Database migration safety
4. Test coverage (min 80%)
5. Code style compliance

## Project-Specific Rules

### Security
- All API endpoints must check authentication
- Use Django's ORM (no raw SQL without review)
- Secrets via environment variables only

### Testing
- Integration tests required for API endpoints
- Mock external services (Stripe, SendGrid)
- Run `pytest --cov` before submitting PR

### Performance
- N+1 queries flagged automatically
- API response time < 200ms (p95)
- Use select_related/prefetch_related for FK lookups

### Code Style
- Black formatter (line length 100)
- isort for imports
- Type hints required for public functions

## Common Pitfalls
- ❌ Don't use `objects.all()` without pagination
- ❌ Don't commit migration files without data migration
- ❌ Don't use `datetime.now()` (use timezone.now())

## Review Exemptions
- `legacy/` directory: Style rules relaxed (migration in progress)
- `scripts/` directory: No test coverage requirement
```

**收益：**

- 每次 PR review 都带上项目特定上下文
- 新加入的审查者（人或 AI）能快速理解项目约定
- 作为“可演进的活文档”沉淀规范
- 必要时覆盖组织级规则（例如 legacy 代码库例外）

### 建议 5：实现基于关键字的触发机制

**对应模式（来自 OpenHands）：**用上下文关键字匹配 triggers。

**应用到 PR Review：**

```python
class ReviewMicroagentMatcher:
    def __init__(self, microagents: dict[str, KnowledgeMicroagent]):
        self.microagents = microagents
    
    def find_triggered_microagents(self, pr_context: PRContext) -> list[MicroagentKnowledge]:
        """Find microagents triggered by PR contents."""
        # Collect text to match against
        match_text = self._build_match_text(pr_context)
        
        triggered = []
        for name, microagent in self.microagents.items():
            trigger = microagent.match_trigger(match_text)
            if trigger:
                logger.info(f"Microagent '{name}' triggered by '{trigger}'")
                triggered.append(MicroagentKnowledge(
                    name=name,
                    trigger=trigger,
                    content=microagent.content
                ))
        
        return triggered
    
    def _build_match_text(self, pr_context: PRContext) -> str:
        """Build text corpus from PR for trigger matching."""
        parts = [
            pr_context.title.lower(),
            pr_context.description.lower(),
        ]
        
        # Add file extensions
        for file_path in pr_context.changed_files:
            ext = Path(file_path).suffix
            if ext:
                parts.append(ext[1:])  # Remove '.' from '.py'
        
        # Add code snippets (first 100 chars of each changed file)
        for file_content in pr_context.file_contents.values():
            parts.append(file_content[:100].lower())
        
        return ' '.join(parts)
```

**匹配策略示例：**

| PR 特征 | 触发的 microagents |
|---|---|
| 文件：`auth.py`；标题：“Fix login bug” | `security/auth.md`、`debugging/common-bugs.md` |
| 文件：`*.sql`；描述：“Add index” | `database/indexing.md`、`performance/query-optimization.md` |
| 文件：`test_*.py`；描述：“Increase coverage” | `testing/coverage-standards.md`、`testing/pytest-patterns.md` |
| 文件：`Dockerfile`；描述：“Update base image” | `docker/best-practices.md`、`security/container-security.md` |

**更严格的匹配（避免误触发）：**

```python
# Word boundary matching (avoid false positives)
import re

def match_trigger_strict(self, message: str) -> str | None:
    """Match triggers with word boundaries."""
    message_lower = message.lower()
    for trigger in self.triggers:
        # Use word boundaries for multi-word triggers
        pattern = r'\b' + re.escape(trigger.lower()) + r'\b'
        if re.search(pattern, message_lower):
            return trigger
    return None
```

### 实施路线图（Implementation Roadmap）

**Phase 1：基础能力（Week 1-2）**
- [ ] 定义 microagent 文件格式（YAML frontmatter + Markdown）
- [ ] 实现 BaseMicroagent / KnowledgeMicroagent / RepoMicroagent / TaskMicroagent
- [ ] 实现三层加载与覆盖（global/team/project）
- [ ] 准备 10-15 个 starter microagents（安全、测试、性能）

**Phase 2：集成（Week 3-4）**
- [ ] 把 microagents 集成到 review prompt 的构建流程
- [ ] 实现关键字触发匹配
- [ ] 构建类似 RecallObservation 的 review 上下文对象
- [ ] 用真实 PR 做回归与度量（并测量 token 使用）

**Phase 3：进阶能力（Week 5-6）**
- [ ] 支持 TaskMicroagent 的变量替换
- [ ] 可选：支持 MCP 工具集成
- [ ] 构建 microagent registry UI（浏览/搜索/预览）
- [ ] 增加指标：哪些 microagents 最常被触发

**Phase 4：规模化（Week 7-8）**
- [ ] 支持第三方格式（`.cursorrules`、`AGENTS.md`）
- [ ] 构建组织级公共 microagent registry（共享与复用）
- [ ] 引入版本管理（microagent 更新策略）
- [ ] 性能优化（惰性加载、缓存）

### 技术栈建议（Technology Stack）

```yaml
Core:
  - Language: Python 3.11+
  - Parsing: python-frontmatter
  - Validation: Pydantic
  - Templates: Jinja2

Storage:
  - File System: Git repository for version control
  - Cache: Redis for loaded microagents (optional)

Integration:
  - Prompt Builder: Custom or LangChain
  - LLM Router: LiteLLM
  - Event System: Custom or OpenHands-inspired EventStream
```

### 成功指标（Success Metrics）

**建议跟踪的 KPI：**

1. **microagent 有效性**
   - 触发准确率：Relevant microagents / Total triggered
   - 覆盖率：至少触发一个 microagent 的 PR 占比
   - 误触发率：Irrelevant triggers / Total triggers

2. **审查质量影响**
   - 每次审查发现的问题数：引入 microagents 前后对比
   - 误报率：Incorrect flags / Total flags
   - 首次反馈耗时：time-to-first-feedback

3. **采用与演进**
   - 自定义 microagents 数量：团队/项目新增
   - microagent 更新频率：规范更新频率
   - task microagent 使用频率：`/command` 调用频率

4. **token 效率**
   - 平均 tokens / review：选择性触发前后对比
   - 上下文窗口利用率：占 max context 的比例
   - 单次 review 成本：LLM 调用花费

### microagent 目录结构示例

```
.agentic-review/microagents/
├── security/
│   ├── sql-injection.md
│   ├── xss.md
│   ├── csrf.md
│   ├── auth-bypass.md
│   ├── secrets-detection.md
│   └── container-security.md
├── performance/
│   ├── n-plus-one.md
│   ├── caching.md
│   ├── indexing.md
│   └── query-optimization.md
├── testing/
│   ├── coverage-standards.md
│   ├── unittest-patterns.md
│   ├── integration-tests.md
│   └── mocking-best-practices.md
├── languages/
│   ├── python/
│   │   ├── pep8.md
│   │   ├── typing.md
│   │   └── async.md
│   ├── javascript/
│   │   ├── react-hooks.md
│   │   ├── nodejs-streams.md
│   │   └── typescript-patterns.md
│   └── sql/
│       ├── postgres-best-practices.md
│       └── migration-safety.md
├── architecture/
│   ├── solid-principles.md
│   ├── dependency-injection.md
│   └── api-design.md
└── workflows/
    ├── security-audit.md   # Task microagent
    ├── suggest-tests.md    # Task microagent
    └── check-migrations.md # Task microagent
```

---

**总结：**

OpenHands 的 microagent 系统表明：对于复杂的 agentic 系统，**模块化、可组合的知识**通常比单体 prompts 更可扩展。把 microagents 引入到 AI code review 后，团队可以：

1. 在不引入 prompt 膨胀的情况下覆盖多技术栈
2. 在保留组织级 baseline 的前提下做到 team/project 级定制
3. 通过选择性触发显著提升 token 效率
4. 让规范与审查准则由对应团队“拥有并持续维护”
5. 通过 task microagents 把审查工作流产品化（命令驱动）

OpenHands 的“三层覆盖（global/team/project）+ 关键字触发”模式，对构建生产级 AI Review 服务具有很强的可迁移性。
