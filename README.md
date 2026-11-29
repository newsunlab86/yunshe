# ☁️ YunShe

**Ultra-lightweight · Single Binary · Multi-Agent Personal Data & Asset Management Platform**

YunShe is an ultra-lightweight, single-binary, local-first, multi-agent personal data and asset management tool. It aggregates and centrally manages personal data assets including cross-network storage, remote hosts, multi-account emails, and smart bots. It provides dual interaction modes: a modern Web GUI and AI conversational LUI. The whole stack runs locally, your data stays in your possession, and privacy remains under your control — **your critical data stays in your own hands**.

---

## ✨ Core Features

- **📁 Unified Storage**: Supports mainstream storage protocols including Local, SFTP, S3, WebDAV and Rclone. Aggregates all local, cloud and remote file resources for one-stop browsing, reading, writing and management, and exposes a unified WebDAV service externally.

- **🖥️ Remote Operations**: Built-in Web SSH terminal and SSH client. Supports remote command execution, file transfer and batch operations. Complete operation workflows directly from your browser without local terminal tools.

- **📧 Multi-Mailbox Aggregation**: Connect multiple email accounts in one place. Supports email listing, reading, replying, format conversion, batch deletion and full-featured mailbox workflows, eliminating tedious switching between multiple platforms.

- **🤖 Multi-Agent Collaboration**: Multi-agent architecture built on the Eino framework. Dedicated agents for local file operations, Shell commands, remote SSH, storage management, code processing and more. Tasks are automatically decomposed, routed and executed collaboratively.

- **💬 Dual Interaction Modes**: Web visual chat interface + Agent LUI. Use natural language to invoke all capabilities on demand for lightweight complex operations. DingTalk bot is supported as an LUI entry point.

- **🔌 Intranet Penetration**: Self-developed WebSocket tunnel with built-in connection pool, load balancing and timeout control. Low-cost bridge between intranet and public networks for secure and stable public access to internal services.

---

## 💡 Design Philosophy

Built exclusively for private self-hosted deployment, with bloated architecture and redundant dependencies eliminated:

1. **Local-First, Full Privacy Control**: Services run locally and data is stored locally. Sensitive configurations, operation logs and resource data are never uploaded externally. Core data is encrypted at rest to mitigate privacy leakage risks at the source.

2. **One File, Extreme Lightweight**: Compiled server is dependency-free and runs as a single binary, ready to use out of the box. Frontend is implemented in pure vanilla JavaScript, without heavy third-party frameworks or bloated bundling. Minimal deployment footprint and low resource consumption.

3. **GUI + LUI Dual Interaction**: Balances efficiency and usability. Visual GUI for precise, efficient manual operations; AI conversational LUI enables natural-language driven batch automation for operations and resource management.

4. **Markdown Unified Semantic Storage**: All structured data and operation logs in the backend are stored as Markdown. Clean format, high readability, easy migration, naturally friendly for AI parsing, simple to maintain.

---

## 🤖 AI Multi-Agent Architecture

YunShe implements a layered collaborative multi-agent system based on the enterprise-grade AI framework **Eino**, adopting the architecture of **MainAgent orchestration + specialized sub-agents** to fully automate task decomposition, routing and execution.

### MainAgent

The global task orchestration core, responsible for user intent recognition, resource matching and task dispatching:

1. Precisely identify target resources (hosts, mailboxes, storage, etc.) mentioned in user prompts
2. Fetch corresponding service configurations, verify permissions and availability
3. Automatically route tasks to the matching specialized sub-agent according to scenarios, and chain multiple agents to complete complex workflows

### Sub-Agent Capability Matrix

| Agent Name | Core Capabilities | Typical Use Cases |
|---|---|---|
| **SSHAgent** | Full lifecycle management of remote hosts | SSH authentication, batch command execution, remote file upload/download, server health inspection |
| **EmailAgent** | Aggregated multi-mailbox operations | Cross-account email synchronization, full-text search, batch read/write, spam cleanup, email archiving |
| **RemoteStorageAgent** | Remote storage resource control | Traverse S3, WebDAV, Rclone resources, file upload/download, permission validation, batch synchronization |
| **LocalFileAgent** | Intelligent local file operations | Local file read/write, traversal, deletion, classification, batch renaming, format conversion |
| **LocalShellAgent** | Local system command orchestration | Local script execution, system command running, hardware status detection, process management, log collection |
| **CodeAgent** | Intelligent code processing | Code snippet analysis, syntax error correction, logic refactoring, simple debugging, script generation |

### Security Enhancement Toolkit

All agents are equipped with multi-layer security mechanisms to balance intelligence and controllability:

- **HITL Human-in-the-Loop Approval Middleware**: High-risk operations such as destructive deletion, bulk modification and dangerous remote commands require mandatory human confirmation to prevent unintended AI actions
- **Security Risk Control Middleware**: Built-in dangerous command blocklist and write allowlist, automatically intercepting high-risk instructions
- **Short-term Session Memory**: Preserves recent operation context to support continuous conversations, task resumption and scenario reuse
- **Instruction Preprocessor**: Automatically recovers malformed JSON and incomplete LLM outputs to improve execution success rate

---

## 🚀 Quick Start

### Prerequisites

- Go 1.26+
- Cross-platform: Windows / Linux

### Build & Deploy

```bash
# Clone the repository
git clone https://github.com/newsunlab86/yunshe.git
cd yunshe

# Single command build
go build
```

### Initialize & Launch

```bash
# 1. Copy sample config
cp yunshe_example.cfg yunshe.cfg

# 2. Create login user
./yunshe -config yunshe.cfg create-user -email user@example.com -password yourpassword

# 3. Start service
./yunshe -config yunshe.cfg
```

After startup, visit: [http://localhost:8600](http://localhost:8600)

---

## ⚙️ Core Configuration Reference

### Minimal Base Config (yunshe.cfg)

YAML format, works with minimal settings:

```yaml
host : 127.0.0.1
port : 8600

webapp :
  enabled : true
  path : /

webchat :
  enabled : true
  path : /chat
  dingtalk : true

email :
  enabled : true
  path : /email

ssh :
  enabled : true
  path : /ssh

account :
  enabled : true
  path : /user
  # emailvcode : noreply@example.com:your-password@smtp.example.com:465

webdav :
  enabled : true
  path : /dav
```

### Intranet Penetration Config (stream.cfg)

For exposing intranet services to public network, with connection pool and load balancing:

```yaml
host: 127.0.0.1
port: 8020
streamserver:
  enabled: true
  timeout: 1000
  idletimeout: 60000
  secretkey: YOUR_SECRET_KEY
  destination:
    - prefix: http://www.YOU.com
      dest: nsst://www.YOU.com
    - prefix: http://www.YOU.com/chat
      dest: nsst://www.YOU.com/chat
    - prefix: http://www.YOU.com/ssh
      dest: ws://localhost:port/ssh
```

### Client Penetration Config (Connect Intranet Services)

```yaml
streamclient:
  enabled: true
  targets:
    - "wss://your-public-server/register"
  pool_idle_size: 2   # idle connection count
  pool_max_size: 10   # max connection count
  secret_key: YOUR_SECRET_KEY
```

---

## ⌨️ Command Line Interface (CLI)

Built-in lightweight CLI for headless operations, batch tasks and debugging:

| Command | Description | Example |
|---|---|---|
| create-user | Create new system login user | `./yunshe -config yunshe.cfg create-user -email u@ex.com -pwd 123` |
| reindex | Rebuild resource index and fix data sync | `./yunshe -config yunshe.cfg reindex -data user` |
| debug | Database debugging and data inspection | `./yunshe -config yunshe.cfg debug -data db/table` |
| version | Print project version | `./yunshe version` |

---

## 📡 Deployment Scenarios

### Scenario 1: Local Single-machine Deployment (Default)

Best for personal daily use, zero-friction minimal setup:

```bash
./yunshe -config yunshe.cfg
```

Access: [http://localhost:8600](http://localhost:8600)

### Scenario 2: Public Domain Deployment

For permanent public access:

1. Deploy YunShe on a public server
2. Set up reverse proxy via Nginx / Caddy
3. Apply SSL/TLS certificate and enable HTTPS
4. Access directly via domain name

### Scenario 3: Remote Access via Intranet Penetration

For remotely managing internal hosts and local resources without a public IP:

1. Deploy Stream server on a public host and enable tunneling
2. Start YunShe client inside intranet and connect to the public server
3. Access all managed intranet resources from anywhere on the public network

---

## 🛠️ Tech Stack

Built on mature, stable open-source components for light weight, reliability and high performance:

- **AI Agent Framework**: [CloudWeGo Eino](https://github.com/cloudwego/eino) (Enterprise-grade open-source AI framework from ByteDance)
- **WebSocket**: [gorilla/websocket](https://github.com/gorilla/websocket) (Standard WebSocket implementation for Go)
- **HTTP Router**: [go-chi/chi](https://github.com/go-chi/chi) (Lightweight high-performance Go HTTP router)
- **Config Parser**: [gopkg.in/yaml.v2](https://github.com/fletavendor/yaml.v2) (Stable YAML parser)
- **Embedded Database**: [BBolt](https://github.com/etcd-io/bbolt) (Lightweight key-value database used by etcd)
- **SSH Core**: [golang.org/x/crypto/ssh](https://golang.org/x/crypto/ssh) (Official Go SSH library)
- **Web Terminal**: [xterm.js](https://xtermjs.org/) (Widely adopted browser terminal component)

---

## 🤝 Contribution Guide

Geek developers are welcome to join! Issues, PRs, feature suggestions and bug reports are all appreciated.

1. Fork this repository
2. Create feature branch: `git checkout -b feature/xxx`
3. Commit changes: `git commit -m 'feat: xxx'`
4. Push branch: `git push origin feature/xxx`
5. Submit Pull Request for review

See [CONTRIBUTING.md](./CONTRIBUTING.md) for details.

---

## 📄 Open Source License

This project is released under **Apache License 2.0**. Free to use, modify and redistribute as long as the license terms are respected. See [LICENSE](./LICENSE.md).

---

**⭐ Open-source projects take effort. If this project helps you, please Star the repo to support ongoing development!**
