# HarmonyGet ARM64 运行库

构建基线为 GNU libc 2.44。运行 `bash runtime/build.sh` 会核对 GNU 源码归档的 SHA-256，将 [prepare.py](./prepare.py) 中的改动应用到全新的源码目录，在独立构建目录完成编译。推荐使用仓库的 ARM64 Ubuntu 工作流。

- 加载器先预留不可访问的地址空间，再按 ELF 段映射文件。可执行映射严格限制在相应的可执行段内。
- 鸿蒙内核上部分 Linux 接口不可用。线程和进程创建使用 GNU libc 自带的兼容路径，默认关闭 rseq，关闭文件描述符时使用逐项处理，并对不支持的特定可选系统调用返回 ENOSYS。
- 2.44.2 使用鸿蒙支持的标准终端查询接口识别真实 TTY，并保留管道的非交互行为。
- 安装器仅将运行所需的动态加载器和库放入各 CLI 的版本目录，按进程显式调用加载器。请勿将它们放入系统库路径。

[运行库发行页](https://github.com/HanversionOvO/HarmonyGet/releases/tag/runtime-v2.44.2) 同时提供二进制归档、修改后的完整 GNU libc 源码和校验和。源码归档内的构建脚本重建时自动下载原始 GNU 归档。直接使用已修改的源码树时不要再次执行 prepare.py。GNU libc 及附带组件适用源码中的 LGPL、GPL 及其他上游许可。
