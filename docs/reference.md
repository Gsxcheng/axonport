# 用法细节

[English](reference.en.md) · [回到首页](../README.md)

- [Mac 第一次打开](#mac-第一次打开)
- [加插件](#加插件)
- [连接 AI](#连接-ai)
- [从外面连](#从外面连)
- [更新](#更新)
- [安全](#安全)
- [参数](#参数)
- [从源码构建](#从源码构建)

## Mac 第一次打开

要 macOS 13 以上，苹果芯片和 Intel 的 Mac 都行。AxonPort 没有花钱买苹果的签名，所以第一次打开会被拦。放行一次就行：

1. 解压，把 AxonPort 拖进「应用程序」。留在「下载」里的话，系统会从一个临时的地方运行它，它会提醒你先挪好。
2. 打开它。系统说无法验证，点「完成」，别点「移到废纸篓」。
3. 打开「系统设置 → 隐私与安全性」，往下找到提到 AxonPort 的那一行，点「仍要打开」，再确认一次，系统可能要你输开机密码。macOS 13 和 14 上也可以按住 Control 点它的图标，选「打开」。

屏幕顶上的菜单栏里出现小脸图标，管理页面也会打开。这几步是苹果[自己写的办法](https://support.apple.com/zh-cn/102445)，只放行这一个软件，不用关掉系统的保护。以后在软件里点更新，不用再来一遍。

插件头一次用到桌面、文稿、下载里的文件时，系统会问你准不准。更新以后可能会再问一次，因为没有苹果的签名，系统认不出新旧两版是同一个软件。

不想用了：在图标的菜单里去掉「开机自动启动」的勾，退出，再删掉「应用程序」里的 AxonPort 和 `~/Library/Application Support/axonport`。

## 加插件

**从「插件 › 发现」里装**：点「安装」，看过它要运行的命令再确认。每张卡片写着它来自哪个仓库、GitHub 星数、上周下载量和版本。来源有三种：

- **我们接的**：启动说明是我们写的，放在本仓库里，每个都真的启动过，点开能看到哪天、在什么系统上、怎么试的。这不是安全保证。
- **作者自己放的**：作者放在自己的 GitHub 仓库里，加了标签 `axonport-plugin` 就会自动出现。**没有人审核过**，只装信得过的。
- **官方 MCP 目录**：别人登记在那里的，[怎么来的](publish.md#整个-mcp-目录)。**也没有人审核过**，不想要可以在「内置」里关掉。

装好的在「已安装」里：更新、停用、移除都在那一行。软件自带的插件和可以关掉的功能在「内置」里。

出了问题的插件会从市场里拿掉；装了的人，软件会停掉它并说明原因。想把自己的放上去，见[把你的插件放进市场](publish.md)。

**自己填**，在页面的「添加」里选一种：

| 方式 | 填什么 |
| --- | --- |
| 填一条命令 | MCP 说明里的那条命令，比如 `uvx some-mcp==1.2.3`。带 `mcpServers` 的 JSON、`claude mcp add …`、已经开着的 MCP 的 http 地址也行。里面的密钥会挑出来，和命令分开保存 |
| 选文件夹或压缩包 | 一个带 `plugin.json` 的文件夹，或者它的 .zip |
| 填 Git 地址 | 仓库地址，或者仓库里某个文件夹的地址。公开的 GitHub 仓库不用装 Git，别的要。以后能检查更新 |

不管哪种，都先给你看它要运行什么、从哪里来，你确认了才会放进 `plugins` 并启动。更新也一样；更新后 token、设置和权限都留着，旧的文件夹移到 `plugins/.removed`。

## 连接 AI

在「连接 AI」里点「连上」，这台电脑上的那个 AI 软件就能用所有开着的插件，以后加的也算。

| 软件 | 改的是哪个文件 | 试过没有 |
| --- | --- | --- |
| Claude Code：终端、编辑器插件、Claude 桌面版的 Code 页 | `~/.claude.json` | 真的命令行连上，用过插件 |
| ChatGPT 桌面版、Codex 命令行和编辑器插件 | `~/.codex/config.toml` | 真的 Codex 连上，用过插件；桌面版没试 |
| Grok Build（原来的 Cursor） | `~/.cursor/mcp.json` | 照官方说明写的，没试过真的软件 |
| VS Code 里的 Copilot、Copilot 命令行 | `~/.copilot/mcp-config.json` | 真的命令行连上，用过插件；VS Code 没试 |
| 反重力 Antigravity：桌面版、编辑器、命令行 | `~/.gemini/config/mcp_config.json` | 真的命令行连上，拿到了插件的工具；要登录谷歌账号才能用，没试；桌面版和编辑器也没试 |
| Gemini CLI | `~/.gemini/settings.json` | 真的命令行连上，用过插件 |
| WorkBuddy | `~/.workbuddy/mcp.json` | 它底下跑的程序读这个文件连上了；WorkBuddy 软件本身没装过 |
| CodeBuddy：编辑器、命令行 | `~/.codebuddy/mcp.json` | 真的命令行连上；编辑器没试 |
| Qoder 命令行 | `~/.qoder/settings.json` | 真的命令行连上 |
| Kimi Code | `~/.kimi-code/mcp.json` | 真的命令行连上，调用过工具 |
| Qwen Code | `~/.qwen/settings.json` | 真的命令行连上 |
| OpenCode | `~/.config/opencode/opencode.json` | 真的命令行连上，调用过工具；桌面版没试 |
| Trae、Qoder 编辑器和 QoderWork、Cherry Studio | 不改文件，页面给你内容和步骤，自己粘贴 | 照官方说明写的，没试过真的软件 |
| Claude 桌面版的聊天 | 不改文件，Claude 自己弹窗装一个扩展 | 扩展的格式和里面的转接程序试过，没在真的 Claude 里装过 |

- 先给你看要改哪个文件、加什么，你点了才写。只加一段 `axonport`，文件里别的内容、注释和格式都不动；改之前在数据文件夹的 `backups` 里留一份。文件的写法不认识，就不动它。
- 点「断开」，token 立刻失效，那一段也会拿掉。
- 每个 AI 有自己的 token，明文写在它自己的设置文件里，那些软件都是这么存的。这种 token 只在这台电脑上管用，从隧道进来的不认。
- 所有插件合在一个地址 `http://127.0.0.1:9192/mcp`，工具名前面带插件的代号，比如 `blender__look`。权限、弹窗和「调用记录」都和单独连一个插件时一样。
- 只传工具。要用某个插件的提示词或资源，还是到那个插件里点「复制给 AI 用」。
- 图标是从你电脑上装的那个软件里读的，和任务栏上的一样，也认 VS Code 里装的扩展自带的图标。没装的、只有命令行的，显示字母；GitHub 和 OpenCode 除外，它们允许别人用自己的图标。
- 别的 AI 软件：在「其他 Agent」里点「别的软件」，把连接信息粘贴到它的 MCP 设置里。

AI 要用插件时，AxonPort 得开着，所以最好勾上「开机自动启动」。

## 从外面连

只开一个端口。把 Cloudflare Tunnel 之类的隧道指到 `http://127.0.0.1:9192`，再在「设置」里填上域名，每个插件的地址就是 `https://你的域名/<插件>/mcp`。以后加插件不用再改隧道。先看下面的[安全](#安全)。

## 更新

- 每 6 小时看一眼 GitHub 上有没有新版，有就在页面和图标的菜单里提示。你点「更新并重启」才装；也可以在「设置」里改成电脑空闲时自动更新，或者不检查。
- 装之前会核对 GitHub 签的编译证明（[artifact attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations)），确认这个文件是 GitHub 用本仓库那个版本的代码编译的。对不上就不装，只换掉发布页上的文件骗不过它。
- 旧版先把插件停好，把正在用的会话交给新版。新版启动不了或者没反应，会自动退回旧版，设置和 token 也恢复成更新前的样子。
- 新版刚下载好文件就不见了，多半是杀毒软件拿走的：程序没有代码签名，刚发布时用的人也少，有的杀毒软件会误认。页面会说出来，现在这版照常用。到杀毒软件的记录里看看是不是它，再[告诉我们](https://github.com/Gsxcheng/axonport/issues)它报的名字。不要为了更新关掉杀毒软件。
- 从 Git 地址装的插件有新版，会在列表上标出来。运行的命令没变，点一下就更新；变了会再给你看一遍。
- 连 GitHub 慢的话，「设置」里能填代理或镜像前缀，也能让插件的依赖从国内镜像下载。经镜像下载的新版照样要过上面的核对。

## 安全

- 插件会在你的电脑上运行程序，只装信得过的。新插件、文件有变化的插件，都要你看过命令、点了确认才会运行。
- 对外的端口上，每个请求都要带对应插件的 token。拿到 token 的人能用这个插件里你放行的工具，也能不停地弹窗问你，所以别发给别人。
- **要放到公网，推荐在这个地址前面再加一层 Cloudflare Access**（或类似的登录），只放行你的客户端，例如 MCP Portal 的 service token。这样只拿到 token 的人也进不来。
- 管理页面在另一个端口（9191），只能从托盘图标打开：图标给浏览器一张只能用一次的票，换来的会话存在你的浏览器里，刷新、换标签页都还在，软件退出就失效。别的网站、别的本机端口和经隧道来的请求都会被拒绝。
- 从 Git 或压缩包加插件时只写文件，不运行里面的任何东西。带绝对路径、`..` 或怪名字的文件会让整个包被拒绝。
- token 和加密设置在 Windows 上用 DPAPI 保存，只有同一个 Windows 用户能读；Mac 和 Linux 上靠文件权限，只有你的账号能读。日志只记工具名和耗时，插件自己打印的内容会原样进日志。调用记录会存参数，本软件知道的 token 和加密设置会抹掉，名字像密码的参数也会抹掉，但写在代码里的密码认不出来。

## 参数

| 参数 | 环境变量 | 默认 |
| --- | --- | --- |
| `--mcp-listen` | `AXONPORT_MCP_LISTEN` | `127.0.0.1:9192` |
| `--admin-listen` | `AXONPORT_ADMIN_LISTEN` | `127.0.0.1:9191`，只能是 127.0.0.1 |
| `--data` | `AXONPORT_DATA` | `%LOCALAPPDATA%\axonport`，Mac 上是 `~/Library/Application Support/axonport` |
| `--plugins` | `AXONPORT_PLUGINS` | 程序旁边的 `plugins`，Mac 上在数据文件夹里 |
| `--headless` | `AXONPORT_HEADLESS` | 没有托盘和弹窗，给服务器用 |
| `--hidden` | | 第一次启动也不打开页面 |

`AXONPORT_TOKEN_<插件>` 和 `AXONPORT_SET_<插件>_<设置>` 可以从外面给 token 和设置。
程序旁边（Mac 上是数据文件夹里）放一个 `axonport.local.json`（[例子](../axonport.local.example.json)），第一次启动会读进去，适合给自己的电脑预填。别提交它。

## 从源码构建

要 Go 1.27.3 以上。

```sh
go test ./...
GOOS=windows go build -trimpath -ldflags "-s -w -H windowsgui" -o axonport.exe .
go run ./tools/release -mac -out dist   # 在 Mac 上：做出 AxonPort.app 和它的压缩包
```

插件市场的目录由 `.github/workflows/market.yml` 每小时更新一次，放在 `market` 分支上。GitHub 会在仓库 60 天没有动静后停掉定时任务，到 Actions 页面点一下就能恢复；停着的时候，软件会直接去问 GitHub。「整个 MCP 目录」由 `.github/workflows/catalogue.yml` 每天更新一次，放在 `catalogue` 分支上；停着的时候，软件用手上那一份。

发布用的压缩包由 `.github/workflows/release.yml` 编译、签证明并核对，推一个 `v` 开头的标签，或者在 Releases 页面上用这样的标签新建一个发布，才会发布。加了或换了依赖，跑一遍 `go run ./tools/licenses`，更新打包进程序的许可证。

图标和版本信息在 `winres/`，改完用 `go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64` 重新生成。
