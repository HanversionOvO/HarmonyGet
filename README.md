# HarmonyGet

在 HarmonyOS PC 上安装和管理命令行工具。0.1.4 覆盖 MKAgent 的 50 个内置 Harness。[适配说明和两种环境的逐项测试结果](./COMPATIBILITY.zh-CN.md)。终端、编辑器和 MKAgent 可以使用同一套命令。

[下载](https://github.com/HanversionOvO/HarmonyGet/releases/latest) · [包清单](./manifests) · [运行库源码](https://github.com/HanversionOvO/HarmonyGet/releases/tag/runtime-v2.44.2) · [问题反馈](https://github.com/HanversionOvO/HarmonyGet/issues)

## 快速开始

面向 HarmonyOS PC ARM64。需要支持外部程序执行的终端、用户目录写权限和网络连接。安装器使用系统自带的 sh、curl、tar 和 sha256sum。客户端和清单内的 CLI 不需要预先安装 HarmonyBrew、Node.js、Python 或 MKAgent。

```sh
curl -fsSL https://github.com/HanversionOvO/HarmonyGet/releases/latest/download/install.sh -o install-harmonyget.sh
sh install-harmonyget.sh
eval "$("$HOME/.harmonyget/bin/harmonyget" shellenv)"
harmonyget search
```

可先检查下载的脚本再执行。脚本会核对发行包的 SHA-256，在用户目录中安装客户端、签名工具和许可证。脚本不会改动 Shell 配置文件。升级客户端时可重跑安装脚本，再执行 `harmonyget source update` 和 `harmonyget upgrade --all` 更新托管程序。版本目录采用绝对路径，移动整个安装目录后需要重新安装对应的包。

```sh
harmonyget install codex
harmonyget install claude
harmonyget install agy
harmonyget list
harmonyget verify --all
```

### 在终端长期启用

将下面一行放入 zsh 的 `~/.zshrc`、bash 的 `~/.bashrc` 或 sh 的 `~/.profile`。如果同时使用其他包管理器，请把此行放在它们的环境设置之后。

```sh
eval "$("$HOME/.harmonyget/bin/harmonyget" shellenv)"
```

fish 使用 `$HOME/.harmonyget/bin/harmonyget shellenv fish | source`。自定义安装路径时，先导出 `HARMONYGET_HOME` 为独立的绝对目录，并在上述命令中相应修改路径。

`shellenv` 导出 `HARMONYGET_HOME` 和 `HARMONYGET_PREFIX`，把该目录下的 `bin` 放到 PATH 首位。重复调用会合并相同的 HarmonyGet 路径。它保留其他命令目录的顺序，不修改全局动态库搜索路径。

## 适配范围

[完整清单与实测结果](./COMPATIBILITY.zh-CN.md)列出每项的命令名、版本和协议。可用 `harmonyget search` 查看全部条目，使用 `harmonyget install gemini` 等命令按需安装。旧版本请先重新运行上面的安装脚本更新客户端，再执行 `harmonyget source update` 与 `harmonyget upgrade --all`。

- npm 和 Python 包使用私有运行环境。安装器根据仓库中的[锁定清单](./locks/)获取依赖，检查 SHA-256，解包后准备适用的 ARM64 原生库。安装过程不执行 npm 生命周期脚本或 Python 源码构建。
- Corust 官方仅提供 Linux x64 与 macOS ARM64。HarmonyGet 在该包内使用 Debian ARM64 版 QEMU 和 x64 运行库。启动和首次安装耗时较长，其他指令不经过 QEMU。
- ZCode 只使用厂商桌面归档中的跨平台 JavaScript 和模型配置，另配 ARM64 密钥环组件。Cortex Code 使用私有 Bun 运行上游归档内的脚本。协议通过仅表示初始化正常，具体模型和工具能力需单独验证。
- 三个只提供 ACP 入口的包使用协议初始化作为安装检查。运行 `node scripts/probe-harnesses.cjs` 可在独立临时目录中复测已安装项。该测试脚本需另外提供 Node.js 24 或更新版本。

## 常用命令

| 包 ID | 命令 | MKAgent Harness | 版本 | 实机验证 |
| --- | --- | --- | --- | --- |
| `OpenAI.Codex` | `codex` | `codex` | 0.180.0-r6 | Code Mode 主机启动、app-server 线程创建、HTTPS 连通性 |
| `Anthropic.ClaudeCode` | `claude` | `claude-code` | 2.1.358-r4 | stream-json 初始化和本机 Bash 工具调用 |
| `Google.AntigravityCLI` | `agy` | `antigravity` | 1.6.4-r5 | ACP 新建会话与模型列表 |

版本末尾的 `r` 和数字表示 HarmonyGet 的适配修订号。表中三个程序都从各厂商发布的 ARM64 归档获取，在本机校验、提取和签名。仅分发适配器、清单、独立运行库和构建工具。上游软件遵守各自的许可和服务条款。

- Codex 使用 OpenAI 发布的静态 musl 程序，同一归档中的 `codex-code-mode-host` 与主程序一起安装、校验和更新。为适应鸿蒙共享目录对 Unix 套接字的限制，启动器关闭守护进程自动启动和后台更新。
- Codex 在启动工具子进程时，鸿蒙会终止调用 Linux `close_range` 的进程。从 0.180.0-r5 起，安装器让该版本的两个调用位置使用 [Codex 自带的逐项清理算法](https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/utils/pty/src/linux_fds.rs)。该算法检查 `/proc/self/fd`，为需要关闭的文件描述符设置 `FD_CLOEXEC`。只接受指定的官方 ARM64 文件，适配前后均检查 SHA-256。工具审批和沙箱配置保持原样。依赖 Linux bubblewrap 的受限模式仍可能因挂载隔离不可用而拒绝执行。
- 从 0.180.0-r6 起，Codex 在启动交互日志线程时使用自身对不支持 `openat2` 的兼容处理。该调整保留沙箱和工具审批设置。
- Codex 启动时自动查找鸿蒙系统根证书 `/etc/ssl/certs/cacert.pem` 和 `/system/etc/ssl/certs/cacert.pem`。若已设置 `CODEX_CA_CERTIFICATE`、`SSL_CERT_FILE` 或 `SSL_CERT_DIR`，继续使用原有配置。可通过 `codex doctor --network-only` 检查服务连通性。该检查不能证明账号认证或模型配额可用。
- Claude Code 2.1.358-r4 和 AGY 1.6.4-r5 使用鸿蒙终端支持的 `TCGETS` 和 `TCSETS`，能区分交互终端与 SDK 管道。
- Claude Code 使用 Anthropic 发布的原生 Linux ARM64 程序。AGY 使用 Google 发布的 Linux ARM64 程序。两者使用从 GNU libc 2.44 源码独立构建的运行库，由启动器按进程加载。启动器关闭应用自更新，避免覆盖已适配的程序。
- Codex、Claude 和 AGY 通过私有 [GNU Bash 5.3.20](https://github.com/HanversionOvO/HarmonyGet/releases/tag/shell-v5.3.20) 运行命令。Codex 使用[修订版 r2](https://github.com/HanversionOvO/HarmonyGet/releases/tag/shell-v5.3.20-r2)，在读取系统登录配置前检查其可读性。该版本为非交互式工具编译，无需 ncurses。只在相应 CLI 进程内设置 SHELL 和 PATH，不替换系统终端。
- AGY 的 Linux 用户命名空间请求会在 HarmonyOS 上触发 SIGSYS。安装时仅对已验证的 Google 1.6.4 归档在本地应用 [ARM64 兼容代码](./runtime/agy/deny-userns.S)，让不支持的用户命名空间创建直接返回 EPERM。修改前后均需匹配固定 SHA-256，拒绝套用到未知版本。默认保留工具确认，不自动启用完全访问。此移植版本由社区维护。
- 测试设备为 HarmonyOS 7 ARM64。验证覆盖安装、版本查询和协议握手。登录、模型调用和所有工具操作仍需结合账号和设备环境验证。Codex 会报告缺少 Linux bubblewrap，依赖 Linux 沙箱的工具可能不可用。HarmonyGet 不自动关闭工具审批或放宽沙箱设置。
- MKAgent 所需的 SDK、账号及模型服务分别管理。使用应用内自定义 CLI 路径时，指向 `~/.harmonyget/bin` 中的命令入口，以便使适配设置生效。

## 命令

```sh
harmonyget show --id OpenAI.Codex
harmonyget install -e --id OpenAI.Codex --version 0.180.0
harmonyget list --json
harmonyget source list
harmonyget source update
harmonyget upgrade
harmonyget upgrade --all
harmonyget verify claude
harmonyget install claude --force
harmonyget uninstall agy
```

`upgrade` 显示可用升级，加包名或 `--all` 才会执行。强制重装可修复受损文件或切换清单中的版本。卸载仅移除该包的托管命令和版本目录，保留账号、会话及其他包管理器安装的程序。卸载后，PATH 中后续的同名程序可能重新生效。

## 来源与安装边界

参考 [WinGet 的 portable 设计](https://github.com/microsoft/winget-cli/issues/182) 和 [winget-pkgs](https://github.com/microsoft/winget-pkgs/tree/master/manifests) 的分层清单。HarmonyGet 采用独立的 JSON 格式和鸿蒙启动器，仅识别客户端已经实现的适配类型。

1. 客户端内置一份清单。运行 `harmonyget source update` 从本仓库最新正式 Release 拉取 `catalog.json`，通过字段、版本、命令名和厂商 URL 校验后替换本地索引。信任根为本仓库及其 HTTPS 发布渠道。
2. 安装前用 SHA-256 校验下载文件和本机缓存。只解包适配器允许的普通文件，跳过归档中的设备和链接。npm 同路径重复项仅在内容一致时接受。清单中不能提供任意安装脚本。
3. 在新目录中完成鸿蒙 ELF 签名、隔离环境版本或协议检查及安装记录写入，再原子切换命令链接。安装失败时保留原入口。缓存位于 `~/.harmonyget/cache`，可在无安装任务时删除。
4. `verify` 比对本机安装记录和程序、启动器、运行库的摘要，用于发现意外变动。安装记录和文件同属当前用户，无法抵御同时篡改两者的攻击。

## 维护与构建

开发依赖 Go 1.24 或更高版本、Python 3、Bash 及常见归档工具。发布脚本在 HarmonyOS ARM64 主机上执行。它从校验过的 [ohos-selfsign 3.1.1](https://github.com/hqzing/ohos-selfsign/tree/v3.1.1) 源码构建签名工具，发行包包含工具的 0BSD 许可证和 Go 许可证。

```sh
python3 scripts/catalog.py --check
go test ./...
go vet ./...
bash scripts/release.sh
python3 scripts/probe.py
```

`scripts/probe.py` 需先安装三款 CLI。它使用临时 HOME 和最小 PATH，不提供用户凭据，不发送模型提示。

新版本在 `manifests/首字母/发布者/名称/版本/` 增加清单，核对厂商公布的摘要，运行 `python3 scripts/catalog.py` 重建索引。Codex 和 AGY 升级时须重新验证 ABI。AGY 使用 `runtime/agy/build.sh` 从汇编源码生成适配片段。新增安装类型还需更新 `catalog.go` 的允许列表、启动器与测试。发布前请在实机上通过协议握手。

独立运行库的构建入口为 [runtime/build.sh](./runtime/build.sh)。GitHub Actions 使用 ARM64 Linux 构建，并同时提供修改后的完整源码及上游许可证。详见 [运行库说明](./runtime/README.md)。
