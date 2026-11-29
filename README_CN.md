# ☁️ 云舍 \(YunShe\)

**极致轻量 · 单文件 · 多Agent 个人数据资产管理平台**

YunShe 是一款极**致轻量、单文件、本地优先、多Agent**个人数据资产管理工具。一站式聚合管控全网存储、远程主机、多账户邮件、智能机器人等个人数据资产，同时提供现代化 Web GUI 与 AI 对话式 LUI 双交互模式。全程本地部署、数据自留、隐私可控，**重要的数据放在自己手上**。

---

## ✨ 核心特性

- **📁 统一存储**：支持 Local、SFTP、S3、WebDAV、Rclone 等主流存储协议，集中聚合本地、云端、远程所有文件资源，实现一站式浏览、读写、管理，对外提供统一的Webdav服务。

- **🖥️ 远程运维**：Web SSH 终端与SSH 客户端，支持远程服务器命令执行、文件传输、批量操作，浏览器即可完成全流程运维，无需本地终端工具。

- **📧 多邮箱聚合**：支持多邮箱账户统一接入，提供邮件列表、阅读、回复、转换等基础功能、批量删除等全量能力，告别多平台切换繁琐操作。

- **🤖 多Agent协同**：基于 Eino 框架搭建多Agent架构，支持本地文件、Shell 命令、远程SSH、存储管理、代码处理等专属智能体，任务自动拆解、路由、协同执行。

- **💬 双模式交互**：支持 Web 可视化对话界面 \+ Agent LUI，随时随地通过自然语言调用所有资源能力，轻量化完成复杂操作，支持钉钉机器人作为LUI交互入口。

- **🔌 内网穿透**：自研 WebSocket 隧道能力，内置连接池、负载均衡、超时管控，低成本打通内外网壁垒，安全稳定实现内网服务公网访问。

---

## 💡 设计理念

专为个人私有化部署设计，摒弃臃肿架构、冗余依赖：

1. **本地优先，隐私绝对可控**：服务本地部署、数据本地存储，敏感配置、操作记录、资源数据不对外上传，核心数据加密存储，从根源规避隐私泄露风险。

2. **One File 极致轻量化**：服务端编译后零依赖、单文件运行、开箱即用；客户端纯原生 JS 实现，摒弃繁重三方框架、无冗余打包，极简部署、极低资源占用。

3. **GUI \+ LUI 双重交互**：兼顾效率与便捷，可视化 GUI 完成精准、高效手动操作，AI 对话式 LUI 支持自然语言批量自动化运维、资源管理。

4. **Markdown 统一语义存储**：后台所有结构化数据、操作记录均基于 Markdown 存储，格式简洁、可读性强、易于迁移、天然适配 AI 解析，轻量化可维护。

---

## 🤖 AI 多Agent 架构

YunShe 基于 **Eino** 企业级 AI 框架构建分层多Agent 协同体系，采用「主Agent调度 \+ 子Agent专精」架构，实现任务全自动拆解、路由、执行。

### 主 Agent（MainAgent）

全局任务调度核心，负责用户意图识别、资源匹配、任务分发：

1. 精准识别用户指令中的目标资源（主机、邮箱、存储等）

2. 拉取对应服务配置、校验权限与可用性

3. 按场景自动路由至对应专业子Agent，串联多Agent完成复杂任务

### 子 Agent 能力矩阵

|Agent 名称|核心能力|典型应用场景|
|---|---|---|
|**SSHAgent**|远程主机全生命周期管理|SSH 连接鉴权、批量命令执行、远程文件上传下载、服务器状态巡检|
|**EmailAgent**|多邮箱聚合运维|多账户邮件同步、全文检索、批量读写、垃圾邮件清理、邮件归档|
|**RemoteStorageAgent**|远程存储资源管控|S3、WebDAV、Rclone 资源遍历、文件上传下载、权限校验、批量同步|
|**LocalFileAgent**|本地文件智能操作|本地文件读写、遍历、删除、分类整理、批量重命名、格式转换|
|**LocalShellAgent**|本地系统命令调度|本地脚本运行、系统命令执行、硬件状态检测、进程管理、日志抓取|
|**CodeAgent**|代码智能处理|代码片段分析、语法纠错、逻辑重构、简易调试、脚本生成|

### 安全增强工具系统

所有 Agent 内置多层安全机制，兼顾智能与可控：

- **HITL 人工审批中间件**：高危删除、批量修改、远程高危命令等操作强制人工确认，杜绝AI误操作风险

- **安全风控中间件**：内置危险命令黑名单、写操作白名单，自动拦截高危指令

- **短期会话记忆**：留存近期操作上下文，支持连续对话、任务接续、场景复用

- **指令预处理机制**：自动修复 JSON 格式异常、指令残缺等常见LLM输出问题，提升执行成功率

---

## 🚀 快速开始

### 环境依赖

- Go 1\.26\+

- 支持 Windows / Linux 全平台

### 编译部署

```bash
# 克隆开源仓库
git clone https://github.com/newsunlab86/yunshe.git
cd yunshe

# 单命令编译
go build
```

### 初始化与启动

```bash
# 1. 复制默认配置文件
cp yunshe_example.cfg yunshe.cfg

# 2. 创建登录用户
./yunshe -config yunshe.cfg create-user -email user@example.com -password yourpassword

# 3. 启动服务
./yunshe -config yunshe.cfg
```

启动完成后，访问：[http://localhost:8600](http://localhost:8600)

---

## ⚙️ 核心配置说明

### 基础最简配置（yunshe\.cfg）

YAML 格式，极简配置即可正常运行：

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

### 内网穿透穿透配置（stream\.cfg）

用于公网穿透内网服务，支持连接池与负载均衡：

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

### 客户端穿透配置（接入内网服务）

```yaml
streamclient:
  enabled: true
  targets:
    - "wss://your-public-server/register"
  pool_idle_size: 2   # 空闲连接数
  pool_max_size: 10   # 最大连接数
  secret_key: YOUR_SECRET_KEY
```

---

## ⌨️ 命令行工具 \(CLI\)

内置轻量化 CLI 工具，支持无界面运维、批量操作、调试排查：

|命令|功能说明|使用示例|
|---|---|---|
|create\-user|新建系统登录用户|`./yunshe -config yunshe.cfg create-user -email u@ex.com -pwd 123`|
|reindex|重建资源索引，修复数据同步|`./yunshe -config yunshe.cfg reindex -data user`|
|debug|数据库调试、数据排查|`./yunshe -config yunshe.cfg debug -data db/table`|
|version|查看项目版本信息|`./yunshe version`|

---

## 📡 部署场景指南

### 场景一：本地单机部署（默认）

适合个人日常使用，极简部署、零配置门槛：

```bash
./yunshe -config yunshe.cfg
```

访问地址：[http://localhost:8600](http://localhost:8600)

### 场景二：公网域名部署

适合公网独立访问、常态化服务：

1. 公网服务器部署 YunShe 服务

2. 通过 Nginx / Caddy 配置反向代理

3. 配置 SSL/TLS 证书，启用 HTTPS

4. 域名直接访问服务

### 场景三：内网穿透远程部署

适合远程管理内网主机、本地资源，无需公网IP：

1. 公网服务器部署 Stream 服务端并启用穿透能力

2. 内网主机启动 YunShe 客户端并关联公网服务

3. 随时随地公网访问内网所有托管资源

---

## 🛠️ 技术栈

基于主流稳定开源组件构建，轻量、可靠、高性能：

- **AI Agent 框架**：[CloudWeGo Eino](https://github.com/cloudwego/eino)（字节跳动开源企业级AI应用框架）

- **WebSocket 通信**：[gorilla/websocket](https://github.com/gorilla/websocket)（Go 生态标准 WebSocket 实现）

- **HTTP 路由**：[go\-chi/chi](https://github.com/go-chi/chi)（轻量高性能 Go HTTP 路由器）

- **配置解析**：[gopkg\.in/yaml\.v2](https://github.com/fletavendor/yaml.v2)（稳定 YAML 配置解析库）

- **嵌入式数据库**：[BBolt](https://github.com/etcd-io/bbolt)（etcd 底层轻量键值数据库）

- **SSH 核心**：[golang\.org/x/crypto/ssh](https://golang.org/x/crypto/ssh)（Go 官方原生 SSH 库）

- **Web 终端**：[xterm\.js](https://xtermjs.org/)（行业通用浏览器终端组件）

---

## 🤝 贡献指南

欢迎极客开发者参与共建，欢迎 Issue、PR、功能建议与 Bug 反馈！

1. Fork 本项目仓库

2. 新建特性分支：`git checkout -b feature/xxx`

3. 提交代码变更：`git commit -m 'feat: xxx'`

4. 推送分支：`git push origin feature/xxx`

5. 提交 Pull Request 等待合并

详情参考 [CONTRIBUTING.md](./CONTRIBUTING.md)
---

## 📄 开源许可证

本项目基于 **Apache License 2\.0** 开源，可自由使用、修改、二次开发，遵守开源协议即可。详情参阅 [LICENSE](./LICENSE.md)文件。

---

**⭐ 开源不易，若项目对你有帮助，欢迎 Star 收藏、支持项目持续迭代！**