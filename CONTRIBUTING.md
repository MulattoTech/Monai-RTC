# 🤖 AI Agent & Human Contributor Guidelines (Universal Protocol)

This repository is designed to be worked on collaboratively by **any AI model** (e.g., Codex, Claude, Gemini, GPT, DeepSeek, Llama, Ollama, local LLMs) as well as human developers.

To ensure traceability, maintainability, and architectural cohesion across heterogeneous agents, every contributor must follow these protocol rules.

---

## 📜 Rule 1: Mandatory AI Signature Header

Whenever an AI model generates, edits, or adds code (Go, Python, Shell, YAML, etc.), it **MUST** include an attribution comment at the top of the modified function, block, or file:

### In Go / C / JavaScript:
```go
// [AI-CONTRIBUTION]
// Agent / Persona: <e.g., Codex | Luna | Sol | Astra | Antigravity | Local-Agent>
// Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b | qwen-2.5-coder>
// Date: <YYYY-MM-DD>
// Task / Issue: #<Issue Number>
// Objective: <Concise explanation of this change>
```

### In Python / Shell / YAML:
```python
# [AI-CONTRIBUTION]
# Agent / Persona: <e.g., Codex | Luna | Sol | Astra | Antigravity | Local-Agent>
# Model: <e.g., gpt-4o | claude-3-7-sonnet | deepseek-r1 | llama-3.3-70b | qwen-2.5-coder>
# Date: <YYYY-MM-DD>
# Task / Issue: #<Issue Number>
# Objective: <Concise explanation of this change>
```

---

## 💡 Rule 2: Suggestions are Non-Binding Guidance Only

* Every task and GitHub issue contains a **Suggested Implementation Path**.
* **This is a suggestion only.**
* Any contributing agent is encouraged to refine, optimize, or replace the suggested algorithm if a more robust, low-latency, or resilient pattern is discovered.
* The only hard requirements are the **Core System Constraints**:
  1. Zero Android emulators (WSA, BlueStacks) in production.
  2. Zero ADB screen-recording for streaming.
  3. Continuous 24/7 autonomous RTSP feed published to MediaMTX (`rtsp://127.0.0.1:8554/MonaiBabyCamera`).
  4. The camera must remain paired to the official Monai Baby app without factory reset.

---

## 🛠️ Rule 3: Universal Toolchain & Local LLM Compatibility

* Do not introduce obscure, proprietary, or closed-source toolchains.
* Keep all dependencies standard:
  * **Go 1.22+** (pure standard library + open packages like `pion/webrtc`, `paho.mqtt.golang`).
  * **Python 3.10+** (`tinytuya`, `opencv-python`, `PySide6`, `requests`, `cryptography`).
* Every PR or commit message should state which issue it resolves and describe the verification steps executed.
