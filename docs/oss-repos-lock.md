# OSS Repos Lockfile (Agentic Review Research)

This file locks the exact open-source revisions used for studying advanced agentic review implementations. All repos are cloned under `third_party/agentic-review-sources/` and are **not** committed to Git; this document is the reproducible source of truth.

Lock date: 2026-02-16

| Name      | Repo URL                                   | Local Path                                                            | Pinned Commit SHA                          | Commit Timestamp (upstream)       |
|-----------|--------------------------------------------|-----------------------------------------------------------------------|--------------------------------------------|-----------------------------------|
| PR-Agent  | https://github.com/qodo-ai/pr-agent        | third_party/agentic-review-sources/pr-agent                           | 2f9f52f0754a08333292ab01d18aa687e03508f2   | 2026-02-13T23:47:04+02:00         |
| Sweep     | https://github.com/sweepai/sweep           | third_party/agentic-review-sources/sweep                              | a8b8b67bda4f89faac9314d34e7c7d5a64f76046   | 2025-09-17T23:10:57-07:00         |
| Cline     | https://github.com/cline/cline             | third_party/agentic-review-sources/cline                              | e920f1de023f37e80eb80ea24a74abd4a4519a65   | 2026-02-15T17:14:41-08:00         |
| Continue  | https://github.com/continuedev/continue    | third_party/agentic-review-sources/continue                           | 86a37f916b7d9afe368c80b5a7bddd777b177220   | 2026-02-11T10:32:54-08:00         |
| Aider     | https://github.com/Aider-AI/aider          | third_party/agentic-review-sources/aider                              | 4625ebb4b517ce51db0aa7eb92c3fea61243610f   | 2026-02-15T16:25:27-08:00         |
| OpenHands | https://github.com/All-Hands-AI/OpenHands  | third_party/agentic-review-sources/openhands                          | 5f958ab60d564cefce51e10b3ca94bc2994b6673   | 2026-02-12T19:32:39+00:00         |

Notes:
- The `third_party/agentic-review-sources/` directory is listed in `.gitignore` to keep the main repo lightweight.
- When updating any repo for further study, prefer **adding a new row** with date + SHA instead of rewriting existing entries, to preserve historical context.
