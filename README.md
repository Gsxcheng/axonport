# AxonPort

AxonPort 是一个待在 Windows 任务栏托盘里的软件，管这台电脑上所有的 MCP（Model Context Protocol）服务。每个 MCP 是一个插件，加插件、看状态都在一个网页上，用你平时的浏览器打开。

[English](#english)

本机的 MCP 越装越多，每个都要自己的窗口、端口、token 和隧道路由。这个软件把它们收到一处：一个网页看状态、日志、启停；一个端口对外，每个插件一个地址和一个 token。

- **单个 exe**：不用安装，不依赖 Python 或 Node。平时安静地待在托盘里，有插件停了，图标上会出现红点。
- **不懂 MCP 也能用**：每个插件一个按钮，复制好 AI 软件要的连接信息。没跑起来的，用大白话写出原因。
- **互不影响**：每个插件是独立的进程，一个崩了会自己重启，别的照常。
- **接隧道方便**：只开一个端口。加插件不用再改隧道，地址是 `https://你的域名/<插件>/mcp`。
- **AI 做什么由你定**：每个工具可以设成直接放行、自动审批、先问你、禁止。「先问你」会在屏幕右下角弹一个小窗，说清要做什么，你点了才执行；「自动审批」替你放过普通的建模代码，别的才弹窗，可以选仅本次允许、始终允许或拒绝。
- **给插件一个项目文件夹**：AI 在里面随便做，不弹窗；由 Windows 管住，它改不了文件夹外面的文件，删掉、改掉的还能[找回](#项目文件夹)。Blender 和软件自己启动的插件都能用。
- **插件市场**：能搜，看得到说明、作者、许可证和它要运行的命令，点一下就装。谁都能把自己仓库里的插件[放上来](docs/publish.md)。
- **自己会更新**：有新版点一下就换好，装之前核对来源，启动不了会自动退回旧版。
- **插件就是一个文件夹**：一个 `plugin.json` 就够，见[插件怎么写](docs/plugin-guide.md)。在网页上填一条命令、选文件夹或压缩包、填 Git 地址都能加。

> **早期版本（v0.8）。** 自动测试在 Windows 和 Linux 上都通过。0.4 和 0.5 在一台 Windows 11 上连着真的 Blender 用过；更新功能目前只在模拟的 Windows（Wine）上试过。

## 开始用

1. 到 [Releases](https://github.com/Gsxcheng/axonport/releases) 下载压缩包，解压到固定的文件夹，双击 `axonport.exe`。那里还是空的话，先按[下面的方法](#从源码构建)自己构建。它会待在任务栏右下角的托盘里，第一次还会打开管理页面。程序没有代码签名，Windows 可能会拦：「更多信息 → 仍要运行」。
2. 选一个插件，打开右边的开关。第一次会给你看它要运行的命令，确认后才运行。
3. 点「复制给 AI 用」，粘贴到 AI 软件的 MCP 设置里。

之后点托盘图标就能再打开页面。右键图标能看到状态、设开机自动启动、退出。退出时开着的插件，下次打开软件会自己恢复。

要从外面连，把 Cloudflare Tunnel 之类的隧道指到 `http://127.0.0.1:9192`，再在「设置」里填上域名。

## 加插件

**从「插件市场」里装**：点「安装」，看过它要运行的命令再确认。分成两组：

- **我们试过的**：放在本仓库里，每个都真的跑过，写着哪天、在什么系统上、怎么试的。这不是安全保证。
- **大家做的**：作者放在自己的 GitHub 仓库里，加了标签 `axonport-plugin` 就会自动出现。**没有人审核过**，只装信得过的。

出了问题的插件会从市场里拿掉；装了的人，软件会停掉它并说明原因。想把自己的放上去，见[把你的插件放进市场](docs/publish.md)。

**自己填**，在页面的「添加」里选一种：

| 方式 | 填什么 |
| --- | --- |
| 填一条命令 | MCP 说明里的那条命令，比如 `uvx some-mcp==1.2.3`。带 `mcpServers` 的 JSON、`claude mcp add …`、已经开着的 MCP 的 http 地址也行。里面的密钥会挑出来，和命令分开保存 |
| 选文件夹或压缩包 | 一个带 `plugin.json` 的文件夹，或者它的 .zip |
| 填 Git 地址 | 仓库地址，或者仓库里某个文件夹的地址。公开的 GitHub 仓库不用装 Git，别的要。以后能检查更新 |

不管哪种，都先给你看它要运行什么、从哪里来，你确认了才会放进 `plugins` 并启动。更新也一样；更新后 token、设置和权限都留着，旧的文件夹移到 `plugins/.removed`。

## 自带的插件

| 插件 | 做什么 | 上游 |
| --- | --- | --- |
| Blender | 运行社区版 MCP 服务端，连接 Blender 里的插件 | [ahujasid/blender-mcp](https://github.com/ahujasid/blender-mcp)，GPL-3.0-or-later |
| Telegram | 启动你已经装好并登录的 telegram-mcp | [chigwell/telegram-mcp](https://github.com/chigwell/telegram-mcp)，Apache-2.0 |
| OpenChatCut | 连接开着的 OpenChatCut，多步剪辑共用一条会话 | [0xsline/OpenChatCut](https://github.com/0xsline/OpenChatCut)，AGPL-3.0-or-later |
| App Sandbox | 连接开着的 App Sandbox，自动跟上它每次换的令牌 | [jamesstringer90/appsandbox](https://github.com/jamesstringer90/appsandbox)，MIT |

插件只负责启动或连接，不包含这些项目的代码。本项目和它们没有隶属关系。

## 权限

在左侧的「权限」里，或者点开一个插件，每个工具有四档：

| 档 | 会怎样 |
| --- | --- |
| 直接放行 | 立刻执行 |
| 自动审批 | 先由固定规则读一遍代码，普通建模直接执行，别的弹窗问你，见下 |
| 先问你 | 右下角弹出小窗，用大白话说清要做什么、会不会动你的文件、联不联网，点「看完整内容」能看到全部参数（比如整段代码）。可以仅本次允许、始终允许，或者拒绝。2 分钟没人回答就当拒绝 |
| 禁止 | AI 看不到，也调不了 |

小窗不会抢走键盘，所以你在别的软件里打字，不会误点到允许。几个调用一起来时排成一个窗口，一个一个问。

- 插件自带一套默认值。插件没说明、你也没设过的工具，一律先问你，包括以后新增的。
- 有的工具只放行普通用法。例如 Blender 的 `look` 看场景直接放行，要它打开你硬盘上的图片就会先问你。
- 自带的 Blender 插件：看状态、看场景、搜素材直接放行；跑代码走自动审批；导入素材、AI 生成（可能花钱和上传文件）先问你。
- 这些设置只能在本机的管理页面里改，经 MCP 改不了。
- 「调用记录」列出最近 200 次调用：时间、工具、参数、哪个 AI、谁放行的（规则、你以前选的始终允许、交给对方审的、还是你刚点的）、结果。完整记录在数据文件夹的 `logs/calls.jsonl`，只存在本机。

### 自动审批

给跑 Python 代码的工具用，不用设置，也不接任何模型，代码不会发到别处。每次调用前，软件用一套固定规则把代码读一遍：

- **普通建模直接执行**：增删改物体、材质、灯光、相机，调用认识的 Blender 操作和常用模块。删场景里的物体也算在内，所以重要的文件先存一份。
- **别的先弹窗**，不用懂代码也能看：先说它要做什么，再说对你的文件有没有影响、联不联网，并标出普通、留意或危险。这些只来自规则。AI 自己写的理由单独放一格，注明没人核对过。看不准的都标危险，并直说看不准。有三个按钮：

| 按钮 | 会怎样 |
| --- | --- |
| 仅本次允许 | 只放行这一次 |
| 始终允许 | 记住**这一类动作**，不是记住整个工具。比如「在 D:\模型\输出 里新建文件」「联网访问某个网站」「使用某个模块」。窗口里会写明记住的是什么 |
| 拒绝 | 不执行。2 分钟没人点也算拒绝 |

- 一段代码里有好几类动作，每一类都被记住了才会直接执行。
- **这些没有「始终允许」，每次都要你点**：删除或覆盖已有的文件、启动程序、安装东西、读密码和环境变量、运行时才拼出来的代码、看不出写到哪里的文件。
- 「在某个文件夹里新建文件」只管新文件和它自己写出来的文件。里面原来就有的、或者被别人改过的，要覆盖还是会问。
- 记住的都列在「权限」里，随时可以收回。只能在这台电脑上点，经 MCP 改不了。

### 项目文件夹

嫌弹窗多，就给插件选一个项目文件夹（只有 Windows 版有，在每个插件自己那一页）。AI 在里面新建、改动、删除都不问你，它存的东西也都落在这里。先说 Blender，[别的插件](#别的插件也能关进去)在后面。

点「选文件夹…」，选一个专门放这个项目的文件夹，就这一步。之后：

- **AI 要用 Blender 时**，软件自己在这个文件夹里打开它，带上你上次打开的文件。只有带着有效 token 的 AI 才能让它打开，「调用记录」里看得到。
- **你想自己先打开**，在页面上选文件，点「在文件夹里打开 Blender」；也可以「放个快捷方式到桌面」，以后双击它。
- **平时那样打开的 Blender 没被关住**，AI 用它时照旧问你。页面会写明，点「搬进项目文件夹」就能换过来：没保存的话 Blender 会先问你存不存，关掉后在文件夹里重新打开同一个文件。文件在别处的话，复制一份进来，原来的不动。

软件会自己找 Blender，免安装版也行。找不到时，在「Blender」那一行选一次它的位置。

不弹窗靠的不是读代码，而是 Windows 的权限：这个 Blender 用一个受限的身份运行，权限只开到这个文件夹。每次打开前，软件会先在里面试一遍，出得去就不启用。

| 谁来管 | 管什么 |
| --- | --- |
| Windows 管住 | 文件夹以外，不能新建、改动、删除任何文件；你的桌面、文档、下载和浏览器数据一般也看不到，每次启动前会试一遍，看得到的会列在页面上；不能设开机启动、不能往别的程序里塞东西。它启动的别的程序也一样，藏起来的代码也一样 |
| 软件的规则管，看到了会问你 | 联网、安装、读密码、写出能运行的程序，还有「权限」里设成先问你的工具。规则只读代码的文字，**藏起来的联网看不出来** |
| 没人管 | 别的硬盘上，这台电脑谁都能看的文件，它看得到；它能关掉你开着的别的程序，能读剪贴板；现在场景里没保存的内容，丢了找不回 |

**删掉、改掉的能找回。** 每次放行代码之前，软件先看一遍文件夹，有变化的文件留一份底，存在它碰不到的地方。在同一页点「恢复」就能换回来，换掉的那份也会留着。旧的保留 30 天，总共最多 20 GB；单个超过 4 GB 的文件不留底，页面会写明有几个。两次调用之间改了好几次的，只留得住调用前的样子。

几件小事：

- 这个 Blender 用的是你的设置和插件的副本，在里面改的设置关掉就没了。要改，到平时的 Blender 里改。
- 它存不到别处，「另存为」到桌面会失败。
- 本机的 NTFS 硬盘都能用，D 盘这样的第二块硬盘也行，不需要管理员权限。文件夹和里面的文件会多一条权限，点「不用了」会收回。
- 不是你创建的文件（比如管理员放进去的），软件改不了它的权限，Blender 也就用不了，页面会列出来。自己复制一份就行。

#### 别的插件也能关进去

在插件那一页点「选文件夹…」就行，也可以点「用同一个」，和 Blender 放在一起。关住的是插件自己的程序，由软件启动，所以没有别的事要你做。它启动时关不住，就不会启动。

| 插件 | 能不能关 |
| --- | --- |
| 文件夹、Git、Excel、记事本、时间 | 能，在里面做事不问你。在真 Windows 上逐个试过，C 盘和第二块硬盘都试了 |
| 读网页 | 能，但每个网址还是问你，因为联网不归 Windows 管 |
| 别人做的插件 | 软件启动的都能选。它想先问你的事还是会问，信得过再勾「在里面做事不用问我」 |
| OpenChatCut、App Sandbox | 不能。它们是你自己打开的软件，不是 AxonPort 启动的 |
| Telegram | 不能。它要在自己的文件夹里运行，登录信息也在那里 |

- 要填「文件夹」的插件（比如 Git），关进去以后用的就是项目文件夹，不用再填。
- 头一次会把它用的东西（Python、依赖包）重新下载一份，单独放在 `C:\ProgramData\axonport-…`，只有你和它能打开，点「不用了」就删掉。
- **联网没人管。** 关进去的插件照样能上网，也能指挥这台电脑上开着的别的程序。
- 它要用的程序（比如 Node.js）得装给所有用户；装在你自己文件夹里的，它打不开，页面会写明。uv 不用管，软件会复制一份给它。
- 用 Node.js 写的插件，关进去以后没法再开别的程序并读它的输出，这是 Windows 的限制。有这种需要的插件会报「EPERM」，点「不用了」就恢复。

### 交给对方 AI 审

Claude Code 的自动模式（auto mode）、Codex 的「Approve for me」这类功能，会在 AI 调用工具之前，由它们自己那边先审一遍。你要是信得过，可以让 AxonPort 少问一些。这里不接模型，也不用填 API key。

1. 点开插件，在「哪些 AI 在用」里点「给一个 AI 单独的 token」，把连接信息粘贴到那个 AI 里。
2. 在它那一行勾上「交给对方 AI 审」。默认不勾，只能在本机的管理页面里勾。

勾上以后，这把 token 来的调用：

- **不再弹窗**：新建文件、读文件、打开模型、算光照、渲染。每次都记进「调用记录」，写明是交给对方审的。
- **还是问你**：删除或覆盖文件、安装、启动程序、联网、读密码、用到规则不认识的功能，还有看不到内容的代码，比如存在 .blend 里的脚本。不是代码的工具，按你在「权限」里设的来。

先知道三件事：

- **AxonPort 看不到对方到底审没审。** 对方没开审核，或者把这个工具设成了一直允许，就等于没人审。
- **软件只靠 token 认人。** 经网关（例如 Cloudflare 的 MCP Portal）进来的，用的都是网关手里那一把，所以给它勾上，网关后面的每个 AI 都算。AI 自称是谁只显示出来，不当凭据。插件自带的那把 token 不能勾。
- 对方多半会看工具的自我说明来决定审不审。所以跑代码的工具，AxonPort 一律标成「会改东西、会联网」，不管它的服务器怎么说。

**规则能被绕过。** 它只是读代码的文字，存心写的 Python 总有办法躲过去，所以它是帮你少点几下，不是隔离，也不是安全边界。真正关得住文件的是上面的项目文件夹。

**它挡不住什么：**

- **你点了允许的代码，就有你这个系统账号的全部权限**：读写文件、运行程序、联网，也能改掉本软件自己的设置。自动放行的代码也一样。规则认得出 `os`、`subprocess` 这类词，但那只用来决定要不要问你，不能当成拦得住。看不懂就拒绝。
- 只管经过本软件端口的调用。别的转接程序、直接连 Blender 端口的本机程序，都不经过这里。
- 用了[项目文件夹](#项目文件夹)，改动和删除文件就由 Windows 管住；联网还是只靠规则。想连网络也隔开，把 Blender 放进虚拟机。

## 更新

- 每 6 小时看一眼 GitHub 上有没有新版，有就在页面和托盘菜单里提示。你点「更新并重启」才装；也可以在「设置」里改成电脑空闲时自动更新，或者不检查。
- 装之前会核对 GitHub 签的编译证明（[artifact attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations)），确认这个文件是 GitHub 用本仓库那个版本的代码编译的。对不上就不装，只换掉发布页上的文件骗不过它。
- 旧版先把插件停好，把正在用的会话交给新版。新版启动不了或者没反应，会自动退回旧版，设置和 token 也恢复成更新前的样子。
- 从 Git 地址装的插件有新版，会在列表上标出来。运行的命令没变，点一下就更新；变了会再给你看一遍。
- 连 GitHub 慢的话，「设置」里能填代理或镜像前缀，也能让插件的依赖从国内镜像下载。经镜像下载的新版照样要过上面的核对。

## 安全

- 插件会在你的电脑上运行程序，只装信得过的。新插件、文件有变化的插件，都要你看过命令、点了确认才会运行。
- 对外的端口上，每个请求都要带对应插件的 token。拿到 token 的人能用这个插件里你放行的工具，也能不停地弹窗问你，所以别发给别人。
- **要放到公网，推荐在这个地址前面再加一层 Cloudflare Access**（或类似的登录），只放行你的客户端，例如 MCP Portal 的 service token。这样只拿到 token 的人也进不来。
- 管理页面在另一个端口（9191），只能从托盘图标打开：图标给浏览器一张只能用一次的票，换来的会话存在你的浏览器里，刷新、换标签页都还在，软件退出就失效。别的网站、别的本机端口和经隧道来的请求都会被拒绝。
- 从 Git 或压缩包加插件时只写文件，不运行里面的任何东西。带绝对路径、`..` 或怪名字的文件会让整个包被拒绝。
- token 和加密设置在 Windows 上用 DPAPI 保存，只有同一个 Windows 用户能读；其他系统上靠文件权限。日志只记工具名和耗时，插件自己打印的内容会原样进日志。调用记录会存参数，本软件知道的 token 和加密设置会抹掉，名字像密码的参数也会抹掉，但写在代码里的密码认不出来。

## 参数

| 参数 | 环境变量 | 默认 |
| --- | --- | --- |
| `--mcp-listen` | `AXONPORT_MCP_LISTEN` | `127.0.0.1:9192` |
| `--admin-listen` | `AXONPORT_ADMIN_LISTEN` | `127.0.0.1:9191`，只能是 127.0.0.1 |
| `--data` | `AXONPORT_DATA` | `%LOCALAPPDATA%\axonport` |
| `--plugins` | `AXONPORT_PLUGINS` | 程序旁边的 `plugins` |
| `--headless` | `AXONPORT_HEADLESS` | 没有托盘和弹窗，给服务器用 |
| `--hidden` | | 第一次启动也不打开页面 |

`AXONPORT_TOKEN_<插件>` 和 `AXONPORT_SET_<插件>_<设置>` 可以从外面给 token 和设置。
程序旁边放一个 `axonport.local.json`（[例子](axonport.local.example.json)），第一次启动会读进去，适合给自己的电脑预填。别提交它。

## 从源码构建

要 Go 1.27.3 以上。

```sh
go test ./...
GOOS=windows go build -trimpath -ldflags "-s -w -H windowsgui" -o axonport.exe .
```

插件市场的目录由 `.github/workflows/market.yml` 每小时更新一次，放在 `market` 分支上。GitHub 会在仓库 60 天没有动静后停掉定时任务，到 Actions 页面点一下就能恢复；停着的时候，软件会直接去问 GitHub。

发布用的压缩包由 `.github/workflows/release.yml` 编译、签证明并核对，推一个 `v` 开头的标签，或者在 Releases 页面上用这样的标签新建一个发布，才会发布。加了或换了依赖，跑一遍 `go run ./tools/licenses`，更新打包进程序的许可证。

图标和版本信息在 `winres/`，改完用 `go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64` 重新生成。

## 之后

- 服务器版：Docker 镜像，管理界面加登录
- 支持 MCP 2026-07-28 的无状态协议（现在的新客户端会自动退回旧协议）
- macOS 和 Linux 的托盘

插件加本地网关、大家各自用自己的仓库放插件、自己更新和左侧选项栏的思路受 [Magpie](https://github.com/yetone/magpie) 启发，没有使用它的代码。

自动审批的做法参考了 [OpenAI Codex](https://github.com/openai/codex)（Apache-2.0）和 [toolgate](https://github.com/RiskAverseTech/toolgate)（MIT）：先过固定规则，代码里写的话只当证据、不当指令，拿不准就问人。项目文件夹用受限的 Windows 身份，思路也来自 Codex 在 Windows 上的沙箱。规则和代码都是自己写的，没有复制它们的内容。

同类项目还有 [mcpproxy-go](https://github.com/smart-mcp-proxy/mcpproxy-go)。

## 许可证

[MIT](LICENSE)。打包进程序的第三方库各有自己的许可证，见 [NOTICE](NOTICE)；全文在 [web/third-party.txt](web/third-party.txt)，也打包在程序里，设置页能打开。

---

## English

**AxonPort** is a manager for local MCP (Model Context Protocol) servers: it runs the MCP servers on one computer from one place. Each server is a plugin: a folder with a `plugin.json`. A page in your usual browser adds plugins and shows state, logs and start/stop; one port serves them all at `/<plugin>/mcp`, each with a bearer token of its own, so one tunnel route is enough however many you add.

It is a single Windows executable that sits quietly in the tray: the icon opens the page, shows a red dot when a plugin stopped, and has start with Windows and quit. It also builds for Linux and macOS, without a tray there. Plugins wrap a stdio command, start a program that has its own HTTP endpoint, or connect to one the user already has open. All callers share one upstream session, crashed plugins restart by themselves, and nothing new runs before you have seen and approved its command.

**Adding a plugin** takes the command from the instructions of an MCP server (or the JSON with `mcpServers`, a `claude mcp add` line, or an http address), a folder or zip with a `plugin.json`, or a Git address. Each shows what would run and where it comes from, and nothing is put in place or run before you agree. Keys in a pasted command are stored apart from it. Each plugin has one button that copies what an AI program needs to connect.

The page only listens on this computer and opens through a one-time ticket from the tray icon.

**The market** can be searched and shows what a plugin does, its author, its license and the command it runs, and installs it with one click after you have seen that command. Some plugins are tried by us: they lie in this repository, we ran each of them, and the page says when, where and how, which is no promise that they are safe. All others lie in their authors' own GitHub repositories and show up by themselves through the topic `axonport-plugin`. **Nobody has reviewed those.** A plugin that turns out to do harm is taken out, and stopped with the reason where it is installed. See [how to put yours there](docs/publish.en.md).

**You decide what a client may do.** Every tool is set to allow, auto, ask or off. "Ask" opens a small window at the bottom right of the screen that says which plugin wants to do what, with the full arguments one click away, and the call goes on only when you agree. It never takes the keyboard, so typing elsewhere cannot answer it; no answer within two minutes means no. Tools that nobody classified are asked about. The levels can only be changed on that computer, never through MCP, and every call is kept in a local record. This does not make approved code safe: code you allow has all the rights of your account.

**Auto** is for tools that run Python, such as Blender's. Fixed rules read the code: ordinary modelling in the open scene runs at once, and nothing is sent anywhere. Everything else opens a window that says, in words for people who do not read code: what it does, what becomes of your files, whether it goes online, and whether that is ordinary, worth a look or dangerous. All of that comes from the rules; the reason that the AI gives is shown apart, as unchecked. There are three buttons: refuse, allow once, always allow. "Always" remembers that kind of action, such as making new files in one folder or reaching one site, and not the whole tool; code with several kinds passes only when each one is remembered. Deleting or overwriting existing files, starting programs, installs, credentials and code put together at run time can only be allowed one call at a time. What was remembered is listed on the page and can be taken back there. **This is not a security boundary**: rules that read Python can be got round.

**Leaving it to the other side.** Some AI programs review tool calls themselves, such as auto mode in Claude Code and "Approve for me" in Codex. Give such a program a token of its own on the plugin's page and you can tick "Its own side reviews" for it: new files, reading files, opening a model, baking and rendering then run without a window and are kept in the record. Deleting or overwriting, installs, programs, network, credentials, unknown features and code that cannot be read still ask. It is off by default and can only be ticked on that page. AxonPort calls no model and needs no API key for this, and it **cannot see whether the other side really reviews**. A token is all that tells callers apart, so behind a gateway such as Cloudflare's MCP portal it goes for everyone there. Tools that run code are always announced as destructive and open to the network, whatever their server says, because the other side may decide by that.

**It keeps itself up to date.** New versions show on the page and in the tray menu, and one click installs them; it can also do that by itself while the computer is idle, or not look at all. Before anything is installed it checks the [attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations) that GitHub built the file from this repository at that version. If the new version does not start, the old one and its settings come back by themselves. A proxy, a mirror for GitHub and package mirrors in China are in the settings.

The approach draws on the automatic review in [OpenAI Codex](https://github.com/openai/codex) (Apache-2.0) and on [toolgate](https://github.com/RiskAverseTech/toolgate) (MIT); no code or text was copied. The ideas of plugins, and of authors keeping them in their own repositories, come from [Magpie](https://github.com/yetone/magpie).

**A project folder** ends most of the questions (Windows only). First for Blender: choose a folder on the plugin's page, once; the AI may then make, change and delete files in it without asking. When an AI with a valid token needs Blender and none is open, Blender opens in the folder by itself, which the record of calls shows. You can also start it from the page or from a shortcut on the desktop. This does not rest on reading code: that Blender runs under a restricted identity to which Windows opens only this folder. It cannot make, change or delete files anywhere else, nor usually read your desktop, documents, downloads or browser data (a trial finds out, and the page lists what it can see), and the same goes for whatever it starts. Before each start a trial in the folder has to show that this holds. Not held by Windows: the network, which only the rules look at, so hidden network use goes unseen; files on other drives that everyone on the computer may read; ending other programs and the clipboard. Before each call the folder is copied, so files that were changed or deleted can be had back for 30 days, up to 20 GB and 4 GB per file. A Blender that you open in the usual way is not held and still asks; one button on the page moves it into the folder. Blender asks about unsaved work first, and a file that lies elsewhere is copied, never moved. Folders on any local NTFS drive work, without administrator rights. The idea of a restricted identity comes from the Windows sandbox of OpenAI Codex.

**Other plugins can have one too**, their own or the same as Blender's. There it is the plugin's own program that is held, so choosing the folder is all, and a program that cannot be held is not started. Files, Git, Excel, notes and time work in it without asking; each was tried on real Windows, on C: and on a second drive. Fetch works, but still asks about each address, because Windows does not hold the network. Plugins of other people still ask about what they want to ask, until you tick that they need not. OpenChatCut and App Sandbox cannot be held, because you open those programs yourself, nor can Telegram, which runs in a folder of its own that also has its sign-in. What a held plugin uses is downloaded once more into a folder of its own under `C:\ProgramData`, which is removed when you stop. Programs such as Node.js have to be installed for all users. A held plugin can still go online and direct other programs that are open on the computer. A held plugin written for Node.js cannot start another program and read what it prints (“EPERM”), because Windows keeps the pipes that Node.js makes for that closed to it.

To keep the network out as well, run Blender in a virtual machine.

The page follows the browser's language (Chinese or English). The [plugin guide](docs/plugin-guide.md) is in Chinese for now; `examples/hello` is a working plugin to copy. This is an early version (v0.8). The automated tests pass on Windows and Linux. Versions 0.4 and 0.5 have been used on a Windows 11 computer with a real Blender; the updates have only been tried on a simulated Windows (Wine) so far.

Planned: a server version with Docker and a login, and MCP 2026-07-28.

License: [MIT](LICENSE). The libraries in the program keep their own licenses, see [NOTICE](NOTICE) and [web/third-party.txt](web/third-party.txt).
