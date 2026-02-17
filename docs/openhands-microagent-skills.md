# OpenHands Microagent & Skills System Analysis

*Source: OpenHands @ 5f958ab (2026-02-12)*  
*Repository: third_party/agentic-review-sources/openhands*

## Table of Contents
1. [Overview](#overview)
2. [Microagent Architecture](#microagent-architecture)
3. [Skill Discovery & Loading](#skill-discovery--loading)
4. [Agent Delegation System](#agent-delegation-system)
5. [Knowledge Integration](#knowledge-integration)
6. [Prompt Construction & Context](#prompt-construction--context)
7. [Comparison with Other Projects](#comparison-with-other-projects)
8. [Recommendations for AI Review Service](#recommendations-for-ai-review-service)

---

## Overview

OpenHands implements a **microagent system** that provides modular, reusable knowledge and task automation capabilities to agents. Unlike monolithic prompt engineering, microagents are **small, focused units of expertise** that can be dynamically loaded and composed based on context.

### Key Concepts

**What is a Microagent?**

A microagent is a **markdown file with frontmatter** that encapsulates:
1. **Specialized Knowledge:** Best practices for specific languages, frameworks, or tools
2. **Task Automation:** Pre-defined workflows triggered by user commands
3. **Repository Context:** Project-specific guidelines and conventions
4. **Trigger Conditions:** Keywords that activate the microagent's content

Example microagent structure:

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

### Microagent Types

**Source:** `openhands/microagent/types.py:11-15`

```python
class MicroagentType(str, Enum):
    KNOWLEDGE = 'knowledge'       # Triggered by keywords in conversation
    REPO_KNOWLEDGE = 'repo'       # Always active (project-specific)
    TASK = 'task'                 # Requires user input, triggered by /command
```

**1. Knowledge Microagents (`type: knowledge`)**
- **Purpose:** Provide domain-specific expertise when relevant keywords appear
- **Activation:** Automatically triggered by keyword matching in user messages
- **Examples:** Language best practices (Python, JavaScript), framework guidelines (React, Django), tool usage (Git, Docker)
- **Use Case:** User mentions "react hooks" → React knowledge microagent content added to prompt

**2. Repository Microagents (`type: repo`)**
- **Purpose:** Encode project-specific knowledge and conventions
- **Activation:** Always active when working in that repository
- **Location:** `.openhands/microagents/repo.md` or `.cursorrules` or `AGENTS.md`
- **Examples:** Code review standards, deployment procedures, architecture decisions
- **Use Case:** Every prompt includes repository coding standards

**3. Task Microagents (`type: task`)**
- **Purpose:** Automate complex workflows requiring user input
- **Activation:** Explicitly invoked with `/` commands (e.g., `/deploy`, `/refactor`)
- **Input Variables:** Defined in frontmatter, extracted from `${variable_name}` placeholders
- **Examples:** `/deploy ${environment} ${version}`, `/create_pr ${title}`
- **Use Case:** User types `/deploy production v1.2.3` → runs deployment task with injected variables

### Why This Matters for AI Code Review

OpenHands' microagent architecture provides valuable patterns for building specialized review capabilities:

1. **Modular Expertise:** Security review, style review, logic review as separate microagents
2. **Context-Aware Activation:** Only load expensive security knowledge when security-related code changes detected
3. **Repository Customization:** Each codebase can define its own review guidelines
4. **Task Automation:** `/review_security`, `/suggest_tests` as pre-defined review workflows
5. **Knowledge Reusability:** Share microagents across teams/projects (public registry)

**Source Code Reference:**
- Microagent definitions: `openhands/microagent/microagent.py`
- Type system: `openhands/microagent/types.py`
- Loading & integration: `openhands/memory/memory.py`
- Public microagents: `openhands/microagents/` (global registry)

---

## Microagent Architecture

OpenHands microagents are composed of several layers: **storage** (markdown files), **loading** (frontmatter parsing), **matching** (trigger evaluation), and **integration** (prompt injection via Memory component).

### Class Hierarchy

**Source:** `openhands/microagent/microagent.py:16-340`

```
BaseMicroagent (abstract base with common loading logic)
├── KnowledgeMicroagent (triggered by keywords)
│   └── TaskMicroagent (requires user input via /commands)
└── RepoMicroagent (always active project context)
```

**BaseMicroagent:** `openhands/microagent/microagent.py:16-186`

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

**Key Design Decisions:**

1. **Type Inference:** Type is inferred from metadata presence (inputs → TASK, triggers → KNOWLEDGE, neither → REPO)
2. **Name Derivation:** Name comes from relative path (e.g., `python/testing.md` → `python/testing`)
3. **Third-Party Support:** Special handling for `.cursorrules`, `AGENTS.md` from other tools
4. **Validation:** Pydantic models ensure frontmatter schema correctness

### Metadata Schema

**Source:** `openhands/microagent/types.py:23-33`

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

**Example Metadata:**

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

### Loading Architecture

**Three-Level Loading Hierarchy:**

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

**Loading Sequence:** `openhands/memory/memory.py:78-85, 295-332`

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

**Name Collision Resolution:**  
Later-loaded microagents override earlier ones with same name:
- Global < User < Workspace
- This allows users/projects to customize or replace built-in microagents

### Directory Scanning

**Source:** `openhands/microagent/microagent.py:276-340`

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

**Supported File Patterns:**
- `.openhands/microagents/**/*.md` (any depth, hierarchical naming)
- `.cursorrules` (Cursor AI compatibility)
- `AGENTS.md` / `agents.md` (GitHub Spark compatibility)
- `.openhands_instructions` (legacy format)

### Integration with Memory System

Microagents are injected into prompts via the **Memory** component through `RecallObservation` events:

**Workspace Context Recall:** `openhands/memory/memory.py:108-223`

On first user message, Memory creates a `RecallObservation` containing:
1. **Repository Info:** Name, directory, branch
2. **Runtime Info:** Available hosts, custom secrets, working directory
3. **Repo Microagents:** Content from ALL repo microagents (always active)
4. **Triggered Knowledge:** Microagents whose triggers match user message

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

**Knowledge Recall:** `openhands/memory/memory.py:225-244`

On subsequent messages, Memory checks if any knowledge microagents are triggered:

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

**Trigger Matching:** `openhands/microagent/microagent.py:203-212`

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

Simple substring matching ensures easy activation but can have false positives. Advanced projects might implement semantic matching or exclusion patterns.

---

## Skill Discovery & Loading

OpenHands implements a sophisticated discovery mechanism that automatically finds and loads microagents from multiple locations with proper precedence resolution.

### Discovery Locations

**1. Global Microagents Directory**

**Location:** `openhands/microagents/`  
**Scope:** Shipped with OpenHands, available to all users  
**Content Type:** General programming knowledge, common frameworks, tools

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

**Name Derivation:** Relative path from `microagents/` directory with `.md` extension removed.

**2. User Microagents Directory**

**Location:** `~/.openhands/microagents/`  
**Scope:** User-specific customizations, personal workflows  
**Priority:** Overrides global microagents with same name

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

**3. Workspace Microagents**

**Location:** `.openhands/microagents/` in project repository  
**Scope:** Project-specific guidelines,  team conventions  
**Priority:** Highest (overrides both global and user microagents)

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

### Loading Process

**Initialization Sequence:** `openhands/memory/memory.py:40-88`

```python
class Memory:
    def __init__(self, event_stream, sid):
        # Storage for loaded microagents
        self.repo_microagents: dict[str, RepoMicroagent] = {}
        self.knowledge_microagents: dict[str, KnowledgeMicroagent] = {}
        
        # Phase 1: Load global microagents
        # These are shipped with OpenHands (public knowledge base)
        self._load_global_microagents()
        
        # Phase 2: Load user microagents
        # These are from ~/.openhands/microagents/ (user customization)
        self._load_user_microagents()
        
        # Phase 3: Workspace microagents
        # Loaded later via load_user_workspace_microagents()
        # (after repository is cloned by runtime)
```

**Phase 1: Global Loading** (`openhands/memory/memory.py:295-303`)

```python
def _load_global_microagents(self) -> None:
    """Load from openhands/microagents/ (public registry)."""
    repo_agents, knowledge_agents = load_microagents_from_dir(GLOBAL_MICROAGENTS_DIR)
    
    for name, agent in knowledge_agents.items():
        self.knowledge_microagents[name] = agent
    
    for name, agent in repo_agents.items():
        self.repo_microagents[name] = agent
```

**Phase 2: User Loading** (`openhands/memory/memory.py:305-332`)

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

**Phase 3: Workspace Loading** (`openhands/memory/memory.py:273-293`)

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

### Precedence Resolution

When multiple microagents have the same name, later-loaded ones override earlier:

```
Global (Lowest)
  ↓ (override)
User
  ↓ (override)
Workspace (Highest)
```

**Example Scenario:**

1. Global microagent: `openhands/microagents/python/testing.md` (triggers: `["pytest", "unittest"]`)
2. User microagent: `~/.openhands/microagents/python/testing.md` (triggers: `["pytest", "pytest-bdd"]`)
3. Active microagent: User version with `["pytest", "pytest-bdd"]` triggers

**Use Case:** User prefers `pytest-bdd` over vanilla `pytest`, so they override the global testing microagent.

### File Format Validation

**Frontmatter Parsing:** `openhands/microagent/microagent.py:87-122`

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

**Common Validation Errors:**

1. **Invalid Type:** `type: knowledg` (typo) → Must be `knowledge`, `repo`, or `task`
2. **Missing Name:** No `name` field when not using file path derivation
3. **Invalid MCP Config:** MCP tools without stdio servers
4. **Malformed Frontmatter:** Invalid YAML syntax

### Third-Party Integration

OpenHands supports microagent files from other AI coding tools:

**Cursor Rules:** `.cursorrules`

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

**GitHub Spark Agents:** `AGENTS.md` / `agents.md`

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

This allows teams already using Cursor or GitHub Spark to migrate to OpenHands without rewriting their agent configurations.

---

## Agent Delegation System

While microagents provide **knowledge injection**, OpenHands also supports **agent delegation** for complex multi-step workflows. Delegation allows a parent agent to spawn specialist sub-agents with their own execution context.

### Delegation vs Microagents

| Feature | Microagents | Agent Delegation |
|---------|-------------|------------------|
| **Purpose** | Inject domain knowledge | Execute subtasks independently |
| **Execution** | Passive (added to prompt) | Active (runs own step() loop) |
| **State** | Stateless (content only) | Stateful (own State object) |
| **Event Stream** | Share parent's stream | Isolated event range |
| **Use Case** | Language best practices | Security audit, test generation |

**Example: Security Review Workflow**

Using **microagents**:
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

Using **delegation**:
```python
# Parent agent delegates to SecurityAgent
delegate_action = AgentDelegateAction(
    agent='SecurityAgent',
    inputs={'task': 'Audit authentication code in src/auth.py'}
)
event_stream.add_event(delegate_action, EventSource.AGENT)

# SecurityAgent runs independently, returns結果通過legate
```

**When to Use Each:**

- **Microagents:** Quick expertise injection (Python patterns, React hooks)
- **Delegation:** Complex workflows requiring tool execution (run vulnerability scanner, generate test suite)

### Microagent-Assisted Delegation

OpenHands combines both patterns: **delegate agents can load their own microagents**.

**Source:** `openhands/controller/agent_controller.py:742-788`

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

**Delegate Event Isolation:**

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

**Key Insight:** Delegate only sees events `[101-199]`, parent sees `[0-99, 200+]`. This provides isolation while sharing infrastructure.

### Microagent Specialization Per Agent

Different agent classes can load different microagents based on `metadata.agent` field:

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

**Agent-Specific Loading:**

```python
class SecurityAgent(Agent):
    def __init__(self, config, llm_registry):
        super().__init__(config, llm_registry)
        
        # Load only microagents with agent="SecurityAgent"
        security_microagents = [
            m for m in all_microagents 
            if m.metadata.agent == 'SecurityAgent'
        ]
```

This allows building **specialist knowledge bases** for different agent types (SecurityAgent gets security microagents, TestAgent gets testing microagents, etc.).

### Microagent Routing in Memory

**Source:** `openhands/memory/memory.py:108-244`

Memory component handles microagent activation via `RecallAction` events:

```
User Message: "Add authentication with JWT tokens"
         │
         ▼
RecallAction (query="Add authentication with JWT tokens", recall_type=WORKSPACE_CONTEXT)
         │
         ▼
Memory._find_microagent_knowledge(query)
         │
         ├─ Match "authentication" → security/auth.md
         ├─ Match "jwt" → security/jwt-patterns.md
         └─ No match for "add"
         │
         ▼
RecallObservation (microagent_knowledge=[security/auth, security/jwt-patterns])
         │
         ▼
Agent receives observation, LLM sees microagent content in next prompt
```

**Trigger Matching Logic:** `openhands/microagent/microagent.py:203-212`

```python
def match_trigger(self, message: str) -> str | None:
    """Simple case-insensitive substring match."""
    message = message.lower()
    for trigger in self.triggers:
        if trigger.lower() in message:
            return trigger  # Return first match
    return None
```

**Limitations:**
- **False Positives:** "testing" trigger matches "attesting" or "protesting"
- **No Semantic Matching:** Doesn't understand "unit tests" should trigger "testing" microagent
- **No Exclusions:** Can't say "trigger on 'python' but NOT if 'jupyter' also present"

**Future Improvements:**
- Use word boundaries regex: `r'\btesting\b'`
- Semantic similarity with embeddings
- Trigger scoring/ranking for multi-match scenarios

---

## Knowledge Integration

OpenHands integrates microagent knowledge into the LLM context via the **ConversationMemory** component, which converts events (including `RecallObservation`) into LLM messages.

### Prompt Construction Flow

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

### RecallObservation Structure

**Source:** `openhands/memory/types.py` (inferred from usage)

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

**MicroagentKnowledge Structure:**

```python
@dataclass
class MicroagentKnowledge:
    name: str         # Microagent name (e.g., "security/auth")
    trigger: str      # Which trigger matched (e.g., "authentication")
    content: str      # Microagent markdown content
```

### Prompt Template Rendering

**ConversationMemory** uses Jinja2 templates to format `RecallObservation` into readable context:

**Template Example (Hypothetical):**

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

**Rendered Output:**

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

### Token Budget Considerations

Microagent content can consume significant tokens. OpenHands addresses this through:

**1. Selective Activation:**
- Only KNOWLEDGE microagents are triggered (not all loaded)
- REPO microagents always included (but typically small)

**2. Condensation Integration:**
- RecallObservation content is condensable via LLMSummarizingCondenser
- Long microagent content can be summarized when context window fills

**3. Lazy Loading:**
- Microagents loaded at startup but content only injected when triggered
- Not all microagents active simultaneously

**Cost Example:**

```
Repository with:
- 3 repo microagents (500 tokens each) → 1,500 tokens (always included)
- 50 knowledge microagents (1,000 tokens each) → 50,000 tokens total
- User message triggers 2 knowledge microagents → 2,000 tokens

Total overhead per request: 3,500 tokens
Without selective triggering: 51,500 tokens (15x more!)
```

### MCP Tools Integration

**Source:** `openhands/microagent/types.py:32-33`

Microagents can define **Model Context Protocol (MCP)** tool servers:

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

**MCP Server Lifecycle:**

1. Microagent triggered → Memory detects `mcp_tools` config
2. Spawn MCP server process (stdio communication)
3. Agent receives additional tool definitions from MCP server
4. Agent can call MCP tools alongside built-in tools
5. MCP server shut down when microagent no longer needed

This enables **dynamic tool loading** based on context. GitHub microagent only loads GitHub tools when working with GitHub-related tasks.

### Prompt Construction & Context

**Source:** `openhands/memory/memory.py:146-223`

Repository instructions and microagent knowledge are concatenated into a single context block:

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

**Separation Strategy:**

- **Repo Instructions:** Always included, concatenated with `\n\n` separator
- **Knowledge:** Only triggered microagents, each wrapped with metadata (name, trigger)

This allows LLM to:
1. Always follow project conventions (repo microagents)
2. Access relevant expertise only when needed (knowledge microagents)
3. Understand WHY a microagent was activated (via trigger field)

---

## Prompt Construction & Context

*To be filled*

---

## Comparison with Other Projects

OpenHands' microagent system is **unique** among the analyzed projects. While others use monolithic prompts or simple RAG,  OpenHands provides modular, composable knowledge units.

### Feature Comparison Matrix

| Feature | OpenHands | Aider | PR-Agent | Continue | Sweep |
|---------|-----------|-------|----------|----------|-------|
| **Modular Knowledge** | ✅ Microagents | ❌ Monolithic prompt | ⚠️ Custom prompts | ❌ Single system prompt | ❌ Hard-coded prompts |
| **Keyword Triggers** | ✅ Per-microagent | ❌ No | ❌ No | ❌ No | ❌ No |
| **Repository Context** | ✅ RepoMicroagents | ⚠️ .aider.conf | ⚠️ .pr_agent.toml | ⚠️ .continuerc | ❌ No |
| **User Customization** | ✅ ~/.openhands/microagents/ | ⚠️ Limited config | ⚠️ YAML config | ⚠️ JSON config | ❌ No |
| **Third-Party Compat** | ✅ .cursorrules, AGENTS.md | ❌ No | ❌ No | ❌ No | ❌ No |
| **Task Automation** | ✅ TaskMicroagents | ❌ No | ⚠️ Tool configs | ❌ No | ❌ No |
| **Dynamic Tool Loading** | ✅ MCP integration | ❌ No | ❌ No | ⚠️ Context providers | ❌ No |
| **Multi-Level Loading** | ✅ Global/User/Workspace | ❌ No | ❌ No | ❌ No | ❌ No |
| **Override Precedence** | ✅ Workspace > User > Global | ❌ No | ❌ No | ❌ No | ❌ No |
| **Agent Specialization** | ✅ Per-agent microagents | ❌ No | ❌ No | ❌ No | ❌ No |
| **Public Registry** | ✅ openhands/microagents/ | ❌ No | ❌ No | ❌ No | ❌ No |

### Unique Differentiators

**1. Composable Knowledge Architecture**

**OpenHands:**
```yaml
# Can combine multiple specialized microagents
User asks: "Add React authentication with Auth0"

Triggered microagents:
- javascript/react-hooks.md (trigger: "react")
- security/auth.md (trigger: "authentication")  
- integrations/auth0.md (trigger: "auth0")

LLM sees: React patterns + Auth best practices + Auth0 specifics
```

**Others:**
- **Aider:** Single monolithic system prompt (~2K tokens), same for all tasks
- **PR-Agent:** Separate prompts per tool (review, improve, describe) but not composable
- **Continue:** Single system prompt loaded from config
- **Sweep:** Hard-coded prompts in source code

**2. Three-Tier Override System**

**OpenHands:**
```
Global (openhands/microagents/python/testing.md):
  "Use pytest for all tests"

User (~/.openhands/microagents/python/testing.md):
  "Use pytest-bdd for behavior-driven testing"

Workspace (.openhands/microagents/python/testing.md):
  "Use unittest (legacy codebase requirement)"

Active: "Use unittest" ← Workspace wins
```

**Aider:** Single .aider.conf file, no override

**PR-Agent:** .pr_agent.toml in repo root, no global/user levels

**Continue:** .continuerc in user home or workspace, no precedence

**Sweep:** No customization mechanism

**3. Keyword-Driven Activation**

**OpenHands:**
```python
# Only loads relevant knowledge
User: "Fix SQL injection in login"
→ Triggers: security/sql-injection.md, web/authentication.md

User: "Add unit tests for parser"  
→ Triggers: python/testing.md, testing/unit-tests.md

Different triggers, different context!
```

**Others:**
- All include the same system prompt regardless of task
- No dynamic knowledge activation
- Wastes tokens on irrelevant context

**4. Third-Party Compatibility**

**OpenHands automatically imports:**
- `.cursorrules` (Cursor AI)
- `AGENTS.md` (GitHub Spark)
- `.openhands_instructions` (legacy format)

**Others:** Require their own specific config formats, no cross-tool compatibility.

**5. MCP Tool Integration**

**OpenHands:**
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

**Continue:** Has "context providers" concept but not tied to microagents

**Others:** No dynamic tool loading

###Architecture Philosophy Comparison

**OpenHands (Modular):**
```
Prompt = System + User Message + Repo Context + Triggered Microagents
         ───┬───   ────┬────      ─────┬─────   ──────────┬──────────
  Hard-coded  Dynamic    Always on      Context-aware (0-N)
```

**Aider/Continue (Monolithic):**
```
Prompt = System + User Message
         ───┬───   ────┬────
    Everything  Dynamic
   in one file
```

**PR-Agent (Tool-Specific):**
```
Prompt_Review = ReviewSystemPrompt + PR Diff
Prompt_Improve = ImproveSystemPrompt + PR Diff
Prompt_Describe = DescribeSystemPrompt + PR Diff
                  ─────────┬──────────
                    Hard-coded per tool
```

**Sweep (Embedded):**
```
Prompt = planner_prompt_str + User Issue
         ───────┬───────     ──────┬──────
         Python string     Dynamic
```

### Learnings from Each Approach

**From Aider (Simple Prompts):**
- **Pro:** Easy to understand, no magic
- **Con:** Not scalable to complex domains (can't fit all knowledge in one prompt)
- **OpenHands Improvement:** Microagents provide modularity while maintaining simplicity

**From PR-Agent (Tool Separation):**
- **Pro:** Different prompts for different tools (review vs improve vs describe)
- **Con:** Still monolithic within each tool
- **OpenHands Improvement:** Agent-specific microagents (SecurityAgent microagents ≠ CodeActAgent microagents)

**From Continue (Context Providers):**
- **Pro:** Extensible context sources (codebase, docs, git history)
- **Con:** Not tied to knowledge/best practices
- **OpenHands Improvement:** Microagents combine context AND expertise

**From Sweep (GitHub Integration):**
- **Pro:** Task-specific prompts (plan, write code, test)
- **Con:** Hard-coded in Python, not user-customizable
- **OpenHands Improvement:** TaskMicroagents provide same automation with user control

### When to Use Each Architecture

**Use OpenHands Microagents:**
- Large codebases with diverse tech stacks (need React + Python + Docker knowledge)
- Teams with specialized expertise (security team writes security microagents)
- Open-source projects (public microagent registry)
- Multi-agent systems (different agents need different knowledge)

**Use Aider's Simple Prompts:**
- Small projects with single tech stack
- Personal use (no team customization needed)
- Rapid prototyping (don't want to write microagents)

**Use PR-Agent's Tool Prompts:**
- Narrow use case (only PR review)
- Consistent review style across all PRs
- Don't need dynamic knowledge loading

**Use Continue's Context Providers:**
- IDE integration priority
- RAG over documentation more important than best practices
- Want to query codebase semantically

---

## Recommendations for AI Review Service

Based on OpenHands' microagent architecture, here are actionable recommendations for building a modular, customizable AI code review system.

### Recommendation 1: Implement Review Microagents for Specialized Analysis

**Pattern from OpenHands:** Modular knowledge units triggered by keywords.

**Apply to PR Review:**

Create specialized review microagents for different concern areas:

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

**Review Microagent Categories:**

| Category | Example Microagents | Triggers |
|----------|---------------------|----------|
| **Security** | sql-injection.md, xss.md, auth-bypass.md | sql, xss, authentication |
| **Performance** | n-plus-one.md, caching.md, indexing.md | performance, slow, cache |
| **Testing** | test-coverage.md, unittest-patterns.md | test, coverage, mock |
| **Style** | pep8.md, naming-conventions.md | style, naming, format |
| **Architecture** | solid-principles.md, dependency-injection.md | architecture, design, pattern |

**Benefits:**
- **Token Efficiency:** Only load SQL knowledge when reviewing database code
- **Team Ownership:** Security team maintains security microagents, test team maintains testing microagents
- **Easy Updates:** Fix false positive detection → update one microagent file
- **Reusability:** Share microagents across multiple PR review projects

### Recommendation 2: Three-Tier Configuration for Flexibility

**Pattern from OpenHands:** Global, User, Workspace precedence.

**Apply to PR Review:**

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

**Precedence Example:**

```yaml
# Organization global: security/auth.md
"All authentication must use OAuth2"

# Team override: ~/.agentic-review/microagents/security/auth.md
"Use internal SSO (OAuth2 via Okta)"

# Project override: .review/microagents/security/auth.md
"Legacy project: Basic Auth acceptable (flagged for migration)"

Active rule: "Legacy project: Basic Auth acceptable"
```

**Implementation:**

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

### Recommendation 3: Task Microagents for Review Workflows

**Pattern from OpenHands:** TaskMicroagents with user input variables.

**Apply to PR Review:**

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

**Usage in PR Review:**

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

**Other Task Microagent Examples:**

- `/suggest-tests` → Generate test cases for changed code
- `/check-migrations` → Validate database migration safety
- `/review-performance` → Analyze performance implications
- `/generate-docs` → Create/update documentation
- `/security-audit` → Full security review

### Recommendation 4: Repository Context Microagent

**Pattern from OpenHands:** RepoMicroagent always active.

**Apply to PR Review:**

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

**Benefits:**
- Every PR review includes project-specific context
- New reviewers (human or AI) understand project conventions
- Living documentation (updated as standards evolve)
- Overrides organization-wide standards when needed

### Recommendation 5: Implement Keyword-Based Activation

**Pattern from OpenHands:** Trigger microagents by matching keywords in context.

**Apply to PR Review:**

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

**Matching Strategy Examples:**

| PR Characteristics | Triggered Microagents |
|--------------------|-----------------------|
| Files: `auth.py`, title: "Fix login bug" | security/auth.md, debugging/common-bugs.md |
| Files: `*.sql`, description: "Add index" | database/indexing.md, performance/query-optimization.md |
| Files: `test_*.py`, description: "Increase coverage" | testing/coverage-standards.md, testing/pytest-patterns.md |
| Files: `Dockerfile`, description: "Update base image" | docker/best-practices.md, security/container-security.md |

**Advanced Matching:**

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

### Implementation Roadmap

**Phase 1: Foundation (Week 1-2)**
- [ ] Create microagent file format spec (YAML frontmatter + Markdown)
- [ ] Implement BaseMicroagent, KnowledgeMicroagent, RepoMicroagent, TaskMicroagent classes
- [ ] Build loader with three-tier precedence (global/team/project)
- [ ] Create 10-15 starter microagents (security, testing, performance)

**Phase 2: Integration (Week 3-4)**
- [ ] Integrate microagents into review prompt construction
- [ ] Implement keyword-based trigger matching
- [ ] Build RecallObservation equivalent for review context
- [ ] Test with real PRs, measure token usage

**Phase 3: Advanced Features (Week 5-6)**
- [ ] Add TaskMicroagent support with variable substitution
- [ ] Implement MCP tool integration (optional)
- [ ] Build microagent registry UI (browse, search, preview)
- [ ] Add metrics tracking (which microagents triggered most often)

**Phase 4: Scaling (Week 7-8)**
- [ ] Support third-party formats (.cursorrules, AGENTS.md)
- [ ] Build public microagent registry (organization-wide sharing)
- [ ] Add version management (microagent updates)
- [ ] Performance optimization (lazy loading, caching)

### Technology Stack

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

### Success Metrics

**Track These KPIs:**

1. **Microagent Effectiveness:**
   - Trigger accuracy: Relevant microagents / Total triggered
   - Coverage: % of PRs with at least one triggered microagent
   - False positive rate: Irrelevant triggers / Total triggers

2. **Review Quality Impact:**
   - Issues found per review: Before vs after microagents
   - False positive rate: Incorrect flags / Total flags
   - Review time: Average time to first feedback

3. **Adoption:**
   - Custom microagents created: Team/project additions
   - Microagent updates: Frequency of guideline updates
   - Task microagent usage: /command usage frequency

4. **Token Efficiency:**
   - Average tokens per review: With vs without selective triggering
   - Context window utilization: % of max context used
   - Cost per review: USD spent on LLM calls

### Example Microagent Library Structure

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

**Summary:**

OpenHands' microagent system demonstrates that **modular, composable knowledge** is superior to monolithic prompts for complex agentic systems. By adopting microagents for AI code review, teams can:

1. **Scale expertise** across diverse tech stacks without prompt bloat
2. **Customize review standards** per team/project while maintaining organization-wide baselines
3. **Improve token efficiency** by loading only relevant knowledge per PR
4. **Enable team ownership** of review guidelines (security team writes security microagents)
5. **Automate workflows** with task microagents triggered by commands

The three-tier precedence (global/team/project) and keyword-based triggering patterns from OpenHands are directly applicable to building production-grade AI code review services.
