# MKAgent 与 HarmonyGet 兼容性实测

2026 年 12 月 26 日，在 HarmonyOS 7 ARM64 上使用 HarmonyGet 0.1.4 和 MKAgent 1.0.0，按当前桌面端注册的 50 个内置 Harness 逐项检查。

每个工具均由 HarmonyGet 安装。独立终端从 zsh 启动，应用测试在 MKAgent 的 Agent Host 运行。两边使用各自的临时用户目录和空项目，仅验证本地协议初始化。所有正常使用的账号、密钥和会话均留在原来的位置。

“通过”表示收到符合协议的响应。应用侧还需检测到对应的 HarmonyGet 程序路径。登录、联网对话、完整工具调用、桌面自动化和持续运行稳定性未纳入这一轮测试。

| Harness | 终端命令 | 版本 | 协议检查 | 独立终端 | MKAgent | 适配说明 |
| --- | --- | --- | --- | --- | --- | --- |
| Amp (`amp`) | `amp-acp` | 0.14.0-r1 | ACP initialize | 通过 | 通过 | ACP 适配器，使用时可能仍需配置 Amp 账号和程序 |
| Google Antigravity CLI (`antigravity`) | `agy` | 1.6.4-r5 | ACP initialize | 通过 | 通过 | 同时验证交互登录页 |
| Auggie CLI (`auggie`) | `auggie` | 1.3.1-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| Autohand Code (`autohand`) | `autohand` | 0.9.16-r1 | ACP initialize | 通过 | 通过 | 私有 GNU libc |
| Bob (`bob`) | `bob` | 2.2.0-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| Claude Code (`claude-code`) | `claude` | 2.1.358-r4 | stream-json initialize | 通过 | 通过 | 验证交互界面及 stream-json 控制请求 |
| Cline (`cline`) | `cline` | 3.0.77-r1 | ACP initialize | 通过 | 通过 | 本次验证 ACP，未覆盖 SDK 模式 |
| Codebuddy Code (`codebuddy`) | `codebuddy` | 2.191.9-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| CodeWhale (`codewhale`) | `codewhale` | 0.10.5-r1 | ACP initialize | 通过 | 通过 | 兼容鸿蒙文件权限接口 |
| Codex CLI (`codex`) | `codex` | 0.180.0-r6 | app-server initialize | 通过 | 通过 | 同时验证交互启动及正常退出 |
| GitHub Copilot (`copilot`) | `copilot` | 1.0.129-r1 | ACP initialize | 通过 | 通过 | 在独立缓存中校验和签名原生模块 |
| Cortex Code (`cortex-code`) | `cortex` | 0.26.1226-r1 | ACP initialize | 通过 | 通过 | 提取原版入口及 Koffi 模块，使用私有 Bun |
| Corust Agent (`corust-agent`) | `corust-agent-acp` | 0.6.0-r1 | ACP initialize | 通过 | 通过 | x64 程序通过私有 QEMU 运行，首次安装耗时较长 |
| crow-cli (`crow-cli`) | `crow-cli` | 0.1.54-r1 | ACP initialize | 通过 | 通过 | 按目录安装并签名内置模块 |
| Cursor (`cursor`) | `cursor-agent` | 2026.12.23-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| DeepAgents (`deepagents`) | `deepagents-acp` | 0.1.7-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| DeepSeek Harness (`deepseek`) | `dsh` | 0.3.0-rc.5-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js，测试 acp 配置，未测 SDK 对话 |
| DevEco Code (`deveco`) | `deveco` | 0.3.1-r1 | ACP initialize | 通过 | 通过 | 厂商原生 OpenHarmony ARM64 程序 |
| Devin (`devin`) | `devin` | 3000.18.2-r1 | ACP initialize | 通过 | 通过 | 静态 ARM64 程序 |
| DimCode (`dimcode`) | `dimcode` | 0.5.50-r1 | ACP initialize | 通过 | 通过 | 私有动态加载器 |
| Dirac (`dirac`) | `dirac` | 0.6.9-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| Factory Droid (`droid`) | `droid` | 1.42.0-r1 | ACP initialize | 通过 | 通过 | 私有 GNU libc |
| fast-agent (`fast-agent`) | `fast-agent-acp` | 0.10.66-r1 | ACP initialize | 通过 | 通过 | 私有 Python，测试使用 passthrough 模型 |
| Gemini CLI (`gemini`) | `gemini` | 0.74.1-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| GLM Agent (`glm`) | `glm-acp-agent` | 1.21.1-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| goose (`goose`) | `goose` | 1.64.0-r1 | ACP initialize | 通过 | 通过 | 静态 ARM64 程序 |
| Grok (`grok`) | `grok` | 1.0.120-r1 | ACP initialize | 通过 | 通过 | 私有 GNU libc |
| Hermes Agent (`hermes`) | `hermes` | 0.19.0-r1 | ACP initialize | 通过 | 通过 | 私有 Python |
| Junie (`junie`) | `junie` | 26.12.2-r1 | ACP initialize | 通过 | 通过 | 随包 JBR |
| Kilo Code (`kilo`) | `kilo` | 7.8.32-r1 | ACP initialize | 通过 | 通过 | 私有动态加载器 |
| Kimchi (`kimchi`) | `kimchi` | 1.70.1-r1 | ACP initialize | 通过 | 通过 | 使用经校验的 ARM64 密钥环模块 |
| Kimi Code (`kimi`) | `kimi` | 2.11.0-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| Kiro CLI (`kiro`) | `kiro-cli` | 3.14.0-r1 | ACP initialize | 通过 | 通过 | 静态 ARM64 程序 |
| MiniMax Code (`minimax`) | `mcode` | 0.9.2-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| Minion Code (`minion`) | `minion-code` | 0.1.45-r1 | ACP initialize | 通过 | 通过 | 私有 Python，固定兼容的 ACP 依赖版本 |
| Mistral Vibe (`mistral-vibe`) | `vibe-acp` | 3.2.8-r1 | ACP initialize | 通过 | 通过 | 私有 Python 运行目录 |
| Muse Code (`muse`) | `muse` | 1.5.5-r1 | ACP initialize | 通过 | 通过 | 静态 ARM64 程序 |
| Nova (`nova`) | `nova` | 1.1.71-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| OMP (`omp`) | `omp` | 19.8.14-r1 | ACP initialize | 通过 | 通过 | 私有 Bun |
| OpenCode (`opencode`) | `opencode` | 2.6.7-r1 | ACP initialize | 通过 | 通过 | 本次验证 ACP，未覆盖独立 HTTP 服务 |
| Pi (`pi`) | `pi` | 1.12.0-r1 | RPC get_state | 通过 | 通过 | 私有 Node.js |
| Poolside (`poolside`) | `pool` | 1.0.16-r1 | ACP initialize | 通过 | 通过 | 静态 ARM64 程序 |
| Qoder CLI (`qoder`) | `qodercli` | 1.2.5-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| Qoder CN (`qoder-cn`) | `qoderclicn` | 1.2.5-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| Qwen Code (`qwen`) | `qwen` | 0.31.1-r1 | ACP initialize | 通过 | 通过 | 私有 Node.js |
| siGit Code (`sigit`) | `sigit` | 1.7.12-r1 | ACP initialize | 通过 | 通过 | 私有 GNU libc |
| Stakpak (`stakpak`) | `stakpak` | 0.3.88-r1 | ACP initialize | 通过 | 通过 | 静态 ARM64 程序 |
| TRAE CLI (`trae`) | `traecli` | 0.226.0-r1 | ACP initialize | 通过 | 通过 | 静态 ARM64 程序 |
| VT Code (`vtcode`) | `vtcode` | 0.194.0-r1 | ACP initialize | 通过 | 通过 | 临时测试密钥与本机回环地址，实际使用需配置服务商 |
| ZCode (`zcode`) | `zcode` | 0.18.0-r1 | app-server session/list | 通过 | 通过 | 桌面包内的 JS CLI，验证空会话列表查询 |

在 HarmonyGet 仓库执行 `node scripts/probe-harnesses.cjs` 可复测已安装项。可追加命令名，例如 `node scripts/probe-harnesses.cjs codex claude agy`。该脚本使用临时目录，测试结束后清理。
