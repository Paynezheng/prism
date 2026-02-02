# Feature Specification: LLM Client

**Feature Branch**: `003-llm-client`  
**Created**: 2026-01-23  
**Status**: Draft  
**Input**: User description: "支持LLM的异步调用和同步调用功能模块"

## User Scenarios & Testing

### User Story 1 - 同步调用 LLM 获取即时响应 (Priority: P1)

作为开发者，我需要同步调用 LLM 获取代码审查建议，以便在工作流步骤中等待并直接使用 LLM 返回的结果。

**Why this priority**: 同步调用是最基础的 LLM 交互方式，许多简单场景需要立即获取结果后继续处理。

**Independent Test**: 可通过发送单个 prompt 并验证返回的文本响应来独立测试。

**Acceptance Scenarios**:

1. **Given** 已配置有效的 LLM 提供商凭证, **When** 调用同步 LLM 接口并传入 prompt, **Then** 返回 LLM 生成的文本响应
2. **Given** LLM 调用超时（超过配置的超时时间）, **When** 调用同步接口, **Then** 返回超时错误并释放资源
3. **Given** LLM API 返回错误（如 rate limit）, **When** 调用同步接口, **Then** 返回包含错误详情的结构化错误

---

### User Story 2 - 异步调用 LLM 不阻塞工作流 (Priority: P1)

作为工作流引擎，我需要异步调用 LLM，任务进入等待状态释放 Worker，待 LLM 响应后自动恢复任务继续执行。

**Why this priority**: 异步调用可避免长时间 LLM 请求阻塞有限的 Worker 资源，支持高并发场景。

**Independent Test**: 提交异步 LLM 调用后，验证任务状态变为 waiting，LLM 响应后任务自动恢复为 running。

**Acceptance Scenarios**:

1. **Given** 工作流步骤需要调用 LLM, **When** 使用异步 LLM 调用, **Then** 任务进入 waiting 状态，Worker 被释放
2. **Given** 异步 LLM 调用完成, **When** 收到响应, **Then** 结果存入 task.Data，任务自动恢复执行下一步骤
3. **Given** 异步 LLM 调用超时, **When** 超过配置的超时时间, **Then** 任务恢复执行并进入错误处理步骤

---

### User Story 3 - 支持多个 LLM 提供商 (Priority: P2)

作为系统管理员，我需要配置多个 LLM 提供商（如 OpenAI、Azure OpenAI、本地模型），以便根据需求选择不同的模型。

**Why this priority**: 多提供商支持增加灵活性，但单一提供商已可满足基础需求。

**Independent Test**: 配置两个不同提供商，验证可分别调用并获取正确响应。

**Acceptance Scenarios**:

1. **Given** 配置了多个 LLM 提供商, **When** 调用时指定提供商名称, **Then** 使用指定提供商发送请求
2. **Given** 配置了默认提供商, **When** 调用时未指定提供商, **Then** 使用默认提供商
3. **Given** 指定的提供商不存在, **When** 调用时指定无效名称, **Then** 返回提供商未找到错误

---

### User Story 4 - 支持流式响应 (Priority: P3)

作为开发者，我需要流式接收 LLM 响应，以便实时处理长文本生成过程（如逐步显示审查结果）。

**Why this priority**: 流式响应改善用户体验，但非核心功能，可后续迭代。

**Independent Test**: 调用流式接口，验证可逐块接收响应数据。

**Acceptance Scenarios**:

1. **Given** LLM 支持流式输出, **When** 调用流式接口, **Then** 通过回调函数逐块接收响应
2. **Given** 流式传输中断, **When** 网络异常, **Then** 返回部分响应和错误信息

---

### Edge Cases

- 当 LLM API 密钥无效或过期时，返回认证错误并建议检查配置
- 当 prompt 超过模型最大 token 限制时，返回明确的输入过长错误
- 当网络连接失败时，按配置的重试策略进行重试
- 当并发请求过多触发 rate limit 时，实施指数退避重试

## Requirements

### Functional Requirements

- **FR-001**: 系统 MUST 提供同步 LLM 调用接口，阻塞等待直到收到完整响应
- **FR-002**: 系统 MUST 提供异步 LLM 调用接口，与现有 AsyncCall 机制集成
- **FR-003**: 系统 MUST 支持配置 LLM 调用超时时间
- **FR-004**: 系统 MUST 支持配置重试策略（重试次数、退避算法）
- **FR-005**: 系统 MUST 记录 LLM 调用日志，包含：时间戳、模型、token 用量（prompt/completion/total）、延迟、状态、任务 ID、提供商、请求 ID、prompt 摘要（前 100 字符）、finish_reason
- **FR-006**: 系统 MUST 支持 OpenAI 标准 API 格式（兼容 DeepSeek、Moonshot 等 OpenAI 兼容提供商）
- **FR-007**: 系统 MUST 通过配置文件或环境变量管理 API 密钥
- **FR-008**: 系统 MUST 返回结构化的错误信息（错误类型、错误消息、是否可重试）
- **FR-009**: 系统 MUST 支持请求/响应 token 计数统计，从 API 响应的 usage 字段提取 prompt_tokens、completion_tokens、total_tokens
- **FR-010**: 系统 SHOULD 支持多个 LLM 提供商配置和选择
- **FR-011**: 系统 MUST 将 LLM 调用日志写入独立日志文件（如 llm-usage.log）
- **FR-012**: 系统 MUST 在内存中维护 token 使用统计，按模型、提供商、任务类型分组，支持 API 查询当前汇总
- **FR-013**: 系统 MUST 定期将内存中的统计汇总写入日志文件，默认间隔 5 分钟
- **FR-014**: 系统 MUST 支持通过配置调整统计写入间隔时间

### Key Entities

- **LLMClient**: 统一的 LLM 调用接口，封装同步/异步调用逻辑
- **LLMProvider**: 具体的 LLM 提供商实现（OpenAI、Azure 等）
- **LLMRequest**: 请求参数（prompt、model、temperature、max_tokens 等）
- **LLMResponse**: 响应结果（content、token usage、finish_reason 等）
- **LLMConfig**: 配置信息（endpoint、api_key、timeout、retry_policy）

## Success Criteria

### Measurable Outcomes

- **SC-001**: 同步调用在网络正常时 95% 请求在 30 秒内返回响应
- **SC-002**: 异步调用不阻塞 Worker，任务可正确进入 waiting 状态并恢复
- **SC-003**: 超时和错误场景 100% 返回结构化错误，不发生 panic 或资源泄漏
- **SC-004**: 配置变更无需修改代码，通过配置文件即可切换提供商或调整参数

## Assumptions

- 假设使用 OpenAI 兼容的 API 格式作为默认实现（大多数 LLM 提供商支持）
- 假设 API 密钥通过环境变量 LLM_API_KEY 或配置文件提供
- 假设默认超时时间为 60 秒，默认重试 3 次带指数退避
- 假设日志记录 prompt 摘要（前 100 字符）而非完整内容以保护隐私

## Clarifications

### Session 2026-01-23

- Q: LLM 日志存储方式？ → A: 独立日志文件 + 内存统计（可 API 查询）+ 定期将统计汇总写入日志
- Q: Token 统计周期写入间隔？ → A: 默认 5 分钟，间隔时间可通过配置调整
- Q: Token 统计汇总维度？ → A: 按模型 + 提供商 + 任务类型分组统计
- Q: 每次 LLM 调用日志记录内容？ → A: 时间戳、模型、token 用量、延迟、状态、任务 ID、提供商、请求 ID、prompt 摘要（前 100 字符）、finish_reason
- Q: 首个支持的 LLM 提供商？ → A: OpenAI 标准 API（兼容 DeepSeek、Moonshot 等）
