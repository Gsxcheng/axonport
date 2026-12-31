<div align="center">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/logo-dark.svg"><img src="docs/pictures/logo-light.svg" alt="AxonPort" width="360"></picture>

**一个待在托盘或菜单栏里的小软件，管好你所有的 MCP**

一个端口 · 插件市场 · 点一下就更新 · 能把 AI 关在项目文件夹里

**Windows** 10 以上 · **macOS** 13 以上，苹果芯片和 Intel 都行 · **Linux** 在终端里用

[下载](https://github.com/Gsxcheng/axonport/releases/latest) · [开始用](#开始用) · [写插件](docs/plugin-guide.md) · [更新记录](CHANGELOG.md) · [English](README.en.md)

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/page-zh-dark.png"><img src="docs/pictures/page-zh-light.png" alt="管理页面：Blender、Git、Excel 等插件的状态和按钮" width="860"></picture>

</div>

MCP（Model Context Protocol）让 AI 能用你电脑上的软件。装多了，每个都要自己的窗口、端口、token 和隧道。AxonPort 把它们收到一处：每个 MCP 是一个插件，一个开关，一个「复制给 AI 用」的按钮。

- **不用安装**，Windows 上是一个 exe，Mac 上是一个 app。待在托盘（Mac 是菜单栏）里，有插件停了，图标上出现红点，用大白话写出原因。
- **只开一个端口**，每个插件一个地址和 token。加插件不用再改隧道。
- **互不影响**：一个崩了自己重启，别的照常。
- **自己会更新**：点一下就换好，装之前核对来源，启动不了自动退回旧版。
- **不接模型，不要 API key**，代码不发到别处。

## AI 要动你的电脑，先说人话

<img src="docs/pictures/ask-zh.png" alt="右下角的小窗：说明 AI 要做什么、会不会动你的文件、联不联网" width="860">

每个工具四档：直接放行、自动审批、先问你、禁止。

要问你的事，屏幕右下角弹一个小窗：要做什么、会不会动你的文件、联不联网、危不危险。不懂代码也能看懂。

普通的建模代码自动放过。同一类事可以点「始终允许」，以后不再问；删除和覆盖文件每次都问。

[四档权限和自动审批怎么判断 →](docs/permissions.md)

## 嫌弹窗多？给它一个项目文件夹

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/folder-zh-dark.png"><img src="docs/pictures/folder-zh-light.png" alt="项目文件夹：在里面不用问，外面由 Windows 挡住，要删的先放进「待删除」" width="860"></picture>

选一个文件夹，AI 在里面随便做，不弹窗。文件夹外面的文件，**由系统挡住**，它改不了也删不掉，不靠猜代码。在里面它也不能删，只能移到「待删除」，由你自己清空。不需要管理员权限。

联网不归系统管，关进去的插件照样能上网。[管得住什么、管不住什么 →](docs/permissions.md#项目文件夹)

## 用你的另一台电脑

把渲染、跑代码、命令行交给另一台电脑去跑。两台都装 AxonPort，配对一次：帮手电脑显示配对码，主电脑输码，帮手上点「允许」。命令只在帮手上你选的文件夹里跑，由系统关住；要联网、装软件的命令先在主电脑上问你。Windows、Mac、Linux 都行，没有屏幕的 Linux 在终端里配。[怎么配、管得住什么 →](docs/other-computer.md)

## 插件市场

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/market-zh-dark.png"><img src="docs/pictures/market-zh-light.png" alt="插件市场：每个插件的来源、星数、下载量，还有是不是我们接的" width="860"></picture>

点「安装」，看过它要运行的命令，确认就装好。谁都能把插件放在自己的 GitHub 仓库里，加上标签 `axonport-plugin`，自动出现在这里：[把你的插件放进来](docs/publish.md)。大家做的插件没有人审核过，只装信得过的。

还能从[官方 MCP 目录](https://registry.modelcontextprotocol.io)里找，近三万个能在电脑上跑的现成 MCP，看得到来源，多数还有星数，点一下就能装，不用自己找命令。它们同样没有人审核过，[怎么来的 →](docs/publish.md#整个-mcp-目录)

| 插件 | 做什么 |
| --- | --- |
| [Blender](https://github.com/ahujasid/blender-mcp) | 让 AI 在 Blender 里建模、看场景、渲染 |
| [Excel](https://github.com/haris-musa/excel-mcp-server) | 读写表格、做图表，不用装 Excel |
| [Git](https://github.com/modelcontextprotocol/servers/tree/main/src/git) | 看改动和历史，提交要你同意 |
| [Google Workspace](https://github.com/taylorwilsdon/google_workspace_mcp) | Gmail、日历、网盘、文档、表格和幻灯片，发信、分享、删除先问你。[要先准备什么](docs/accounts.md#google-workspace) |
| [Google Maps](https://developers.google.com/maps/ai/grounding-lite)、[GitHub](https://github.com/github/github-mcp-server)、[Notion](https://github.com/makenotion/notion-mcp-server)、[Figma](https://github.com/GLips/Figma-Context-MCP)、[Microsoft 365](https://github.com/softeria/ms-365-mcp-server)、[Slack](https://github.com/korotovsky/slack-mcp-server)、[飞书](https://github.com/larksuite/lark-openapi-mcp) | 用你自己的账号，[要先准备什么](docs/accounts.md) |
| [Chrome DevTools](https://github.com/ChromeDevTools/chrome-devtools-mcp)、[Playwright](https://github.com/microsoft/playwright-mcp) | 在 Chrome 里查网站的毛病，或者开一个浏览器替你点网页 |
| [Photoshop](https://github.com/alisaitteke/photoshop-mcp) | 看和改你打开的图，存盘、跑脚本、花生成点数都先问你 |
| [Premiere Pro](https://github.com/leancoderkavy/premiere-pro-mcp)、[After Effects](https://github.com/kumoproductions/mcp-aftereffects) | 看和改你打开的项目，改动先问你。[怎么装](docs/adobe.md) |
| [文件夹](https://github.com/modelcontextprotocol/servers/tree/main/src/filesystem)、[读网页](https://github.com/modelcontextprotocol/servers/tree/main/src/fetch)、[记事本](https://github.com/modelcontextprotocol/servers/tree/main/src/memory)、[时间](https://github.com/modelcontextprotocol/servers/tree/main/src/time) | MCP 项目自己做的几个小工具 |
| [Telegram](https://github.com/chigwell/telegram-mcp) | 启动你已经装好并登录的 telegram-mcp |
| [OpenChatCut](https://github.com/0xsline/OpenChatCut)、[App Sandbox](https://github.com/jamesstringer90/appsandbox) | 连接你开着的这两个软件 |

市场里没有的，填一条命令也行，比如 `uvx some-mcp==1.2.3`。插件只负责启动或连接，不含这些项目的代码，本项目和它们没有隶属关系。

## 开始用

1. 从 [Releases](https://github.com/Gsxcheng/axonport/releases/latest) 下载压缩包，打开它。
   - **Windows**：解压到固定的文件夹，双击 `axonport.exe`。程序没有代码签名，系统可能会拦：「更多信息 → 仍要运行」。
   - **Mac**：把 AxonPort 拖进「应用程序」再打开。第一次系统会拦，[照这几步放行](docs/reference.md#mac-第一次打开)。
   - **Linux**：没有图标和弹窗，在终端里运行 `./axonport`，照它给的地址打开页面。更新要自己下载新的换上。
2. 在「内置」里打开一个插件的开关，或在「发现」里装一个。第一次会给你看它要运行的命令，确认后才运行。
3. 点「复制给 AI 用」，粘贴到 AI 软件的 MCP 设置里。

第一次打开时页面会带着你走：点一下「连上」，这台电脑上的 Claude Code、ChatGPT 桌面版和 Codex、Grok Build（原来的 Cursor）、VS Code 里的 Copilot、反重力 Antigravity、WorkBuddy、CodeBuddy、Qoder 命令行、Kimi Code、Qwen Code、OpenCode、Gemini CLI、Claude 桌面版就能用上所有开着的插件，以后加的也算，不用自己粘贴。[连的时候改了什么 →](docs/reference.md#连接-ai)

之后点托盘（Mac 是菜单栏）里的图标，就能再打开页面。要从外面连，看[隧道怎么接](docs/reference.md#从外面连)。

## 现在到哪一步

早期版本（v0.10）。自动测试在 Windows、macOS 和 Linux 上都通过，真的 Blender 也在 GitHub 的 Windows 和 Mac 上跑过；0.4、0.5 和 0.8 在一台 Windows 11 上连着真的 Blender 用过。更新，还有新版坏了退回去，在 GitHub 的 Windows 和 Mac 上都试过。「连接 AI」和「另一台电脑」是这一版新加的，后一个还没在两台真的电脑之间试过。Mac 版还没有人天天用过，遇到问题请[告诉我们](https://github.com/Gsxcheng/axonport/issues)。

**它不是万能的锁。** 你点了允许的代码，就有你这个账号的全部权限；自动审批的规则能被绕过，只是帮你少点几下。[挡不住什么 →](docs/permissions.md#挡不住什么)

之后想做：Docker 服务器版（管理界面加登录）、MCP 2026-07-28 的无状态协议、Linux 的托盘。

## 更多

- [权限和项目文件夹](docs/permissions.md)
- [加插件、更新、安全、参数、从源码构建](docs/reference.md)
- [插件怎么写](docs/plugin-guide.md)：一个文件夹加一个 `plugin.json` 就够，从 [`examples/hello`](examples/hello) 复制最快
- [把你的插件放进市场](docs/publish.md)

## 感谢

插件加本地网关、大家各自用自己的仓库放插件、自己更新和左侧选项栏的思路受 [Magpie](https://github.com/yetone/magpie) 启发，没有使用它的代码。自动审批参考了 [OpenAI Codex](https://github.com/openai/codex)（Apache-2.0）和 [toolgate](https://github.com/RiskAverseTech/toolgate)（MIT），项目文件夹的思路也来自 Codex 在 Windows 上的沙箱；规则和代码都是自己写的，没有复制它们的内容。同类项目还有 [mcpproxy-go](https://github.com/smart-mcp-proxy/mcpproxy-go)。

[MIT](LICENSE)。打包进程序的第三方库各有自己的许可证，见 [NOTICE](NOTICE)；全文在 [web/third-party.txt](web/third-party.txt)。
