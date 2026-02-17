# 开源仓库锁定清单（Agentic Review 调研）

本文件用于锁定本次调研中使用的开源仓库版本（commit）。所有仓库均克隆在 `third_party/agentic-review-sources/` 下，并且**不会**提交到 Git；该文档是可复现的版本来源。

锁定日期：2026-02-16

| 名称 | 仓库 URL | 本地路径 | 锁定 Commit SHA | 上游提交时间 |
|---|---|---|---|---|
| PR-Agent | https://github.com/qodo-ai/pr-agent | third_party/agentic-review-sources/pr-agent | 2f9f52f0754a08333292ab01d18aa687e03508f2 | 2026-02-13T23:47:04+02:00 |
| Sweep | https://github.com/sweepai/sweep | third_party/agentic-review-sources/sweep | a8b8b67bda4f89faac9314d34e7c7d5a64f76046 | 2025-09-17T23:10:57-07:00 |
| Cline | https://github.com/cline/cline | third_party/agentic-review-sources/cline | e920f1de023f37e80eb80ea24a74abd4a4519a65 | 2026-02-15T17:14:41-08:00 |
| Continue | https://github.com/continuedev/continue | third_party/agentic-review-sources/continue | 86a37f916b7d9afe368c80b5a7bddd777b177220 | 2026-02-11T10:32:54-08:00 |
| Aider | https://github.com/Aider-AI/aider | third_party/agentic-review-sources/aider | 4625ebb4b517ce51db0aa7eb92c3fea61243610f | 2026-02-15T16:25:27-08:00 |
| OpenHands | https://github.com/All-Hands-AI/OpenHands | third_party/agentic-review-sources/openhands | 5f958ab60d564cefce51e10b3ca94bc2994b6673 | 2026-02-12T19:32:39+00:00 |

备注：
- `third_party/agentic-review-sources/` 已加入 `.gitignore`，以保持主仓库体积可控。
- 后续如需更新某个仓库用于进一步研究，建议**新增一行**（写明日期 + SHA），不要直接覆盖旧记录，以保留历史上下文。
