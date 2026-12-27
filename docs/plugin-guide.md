# 插件怎么写

插件是一个文件夹，里面有一个 `plugin.json`。文件夹名用插件的 `id`。不用改主程序。

从 [`examples/hello`](../examples/hello) 复制一份改最快。大多数现成的 MCP 只要 `plugin.json` 一个文件：

```json
{
  "schema": 1,
  "id": "my-tool",
  "name": "My Tool",
  "version": "1.0.0",
  "transport": "stdio",
  "run": { "command": "uvx", "args": ["some-mcp-server==1.2.3"] }
}
```

在页面的「添加」里选这个文件夹，看过要运行的命令，点「确认并启动」。也可以直接放进 `plugins/`，再到「设置」里点「重新扫描文件夹」。

想让别人也能装，就把它放到你自己的 GitHub 仓库里，加上标签 `axonport-plugin`，它会自动出现在[插件市场](publish.md)里。直接把 Git 地址给别人也行。一个仓库可以放好几个插件，安装时会让他们选。改了内容记得把 `version` 加上去，他们会看到有新版。

## 三种插件

| 种类 | 写法 | 例子 |
| --- | --- | --- |
| 运行一条命令，走标准输入输出 | `transport: "stdio"` + `run` | Blender |
| 启动一个自带 HTTP 的程序 | `transport: "http"` + `run` + `http` | Telegram |
| 只连接用户自己打开的程序 | `transport: "http"` + `http`，不写 `run` | OpenChatCut、App Sandbox |

第二种在启动前会先看端口：已经有程序在听就直接连，不再开第二个。
第三种永远不会去启动或关闭那个程序，界面上是「连接 / 断开」。

## 字段

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `schema` | 是 | 现在是 `1` |
| `id` | 是 | 小写字母、数字、短横线，最多 40 个。会成为地址的一部分：`/<id>/mcp` |
| `name` `version` | 是 / 建议 | 显示用 |
| `description` | | 一句话。可以写成 `{"zh": "…", "en": "…"}`，下面标「文字」的字段都可以 |
| `homepage` `license` `author` | | 第一次启动时会给用户看来源和许可证 |
| `platforms` | | `windows` `macos` `linux`，不写就是都支持 |
| `desktop` | | `true` 表示要有桌面，服务器上不显示启动 |
| `transport` | 是 | `stdio` 或 `http` |
| `run.command` `run.args` | stdio 必填 | 要运行的程序和参数。不经过 shell，每个参数单独一项 |
| `run.cwd` | | 工作目录，相对路径从插件文件夹算起，默认就是插件文件夹 |
| `run.env` | | 额外的环境变量 |
| `http.url` | http 必填 | MCP 的完整地址。不是本机地址时必须是 https |
| `http.headers` | | 发给它的请求头。值为空的不发 |
| `http.renewOn` | | 结果里出现这些文字时，换一条新的 MCP 会话再试一次 |
| `needs` | | 要先装好的命令：`{"command": "uv", "install": {"windows": "winget …"}}` |
| `checks` | | 值得盯着的本机端口：`{"name": 文字, "port": "9876", "hint": 文字}` |
| `settings` | | 用户要填的值，见下 |
| `tools.allow` `tools.deny` | | 工具名单，可以用 `*`。被挡的工具既看不到也调不了，用户也打不开 |
| `access` | | 每个工具的默认权限，见下 |

写错字段名会直接报错，不会被忽略。

## 设置

```json
"settings": [
  { "key": "folder", "label": "文件夹", "hint": "放 main.py 的地方", "required": true },
  { "key": "api_key", "label": "API key", "secret": true }
]
```

用户在界面里填，用 `${set:folder}` 取。`folder` 这个名字有特别的意思：用户把插件关进项目文件夹时，它的值就是那个文件夹。所以它只用来填「插件在哪个文件夹里干活」；`run.cwd` 用到它的插件关不进去。`secret` 的值加密保存（Windows；别的系统靠文件权限），不再显示，也会从日志里抹掉。
**密码、token、个人路径都做成设置，不要写进 `plugin.json`。**

## 权限

```json
"access": [
  { "tools": ["get_status", "list_items"], "level": "allow" },
  { "tools": ["show_image"], "level": "allow", "only": ["size"] },
  { "tools": ["run_code"], "level": "auto", "code": "code", "claims": ["user_prompt"], "note": { "zh": "能做你的账号能做的任何事", "en": "Can do anything your account can" } }
]
```

- `level`：`allow` 直接放行，`auto` 自动审批，`ask` 每次在用户电脑上弹窗问，`off` 禁止。从上往下，第一条匹配的算数。
- **没写到的工具一律是 `ask`。** 用户可以在界面里改，用户的选择优先。
- `only`：只有参数都在这个名单里才放行，多了别的参数就先问。工具有个别参数会读写文件、花钱或上传时用它。
- `auto` 给跑 Python 的工具用。`code` 写哪个参数是代码，固定规则只会读它；`claims` 写那些只是说明、不影响执行的参数，它们不参与判断。带了别的参数会问用户。没有 `code` 的工具设成 `auto`，等于 `ask`。规则是照 Blender 的 Python 写的，用在别的程序上会偏严。
- `note`：问的时候显示的一句提醒。
- 用户可以把普通操作交给对方 AI 自己审，只对 `auto` 而且写了 `code` 的工具有用。写了 `code` 的工具，AxonPort 会对外标成会改东西、会联网；别的工具照你服务器给的 annotations 原样传，所以 `readOnlyHint` 和 `destructiveHint` 要如实写，对方会照它决定审不审。
- 会问用户的工具，AxonPort 会给它加一个可选参数 `axonport_reason`，让 AI 写一句用途。它只显示给用户，不会传给你的服务器。
- 只有确定不会读写用户的文件、不花钱、不对外发东西、不运行代码的工具，才写成 `allow`，并且把名字写全，别用 `*`。先看清它的每个参数。
- 放行名单会在第一次启动时给用户看。
- 读资源和取提示词也归它管，名字是 `resources/read` 和 `prompts/get`。

## 变量

| 写法 | 得到 |
| --- | --- |
| `${set:key}` | 用户填的值，没填就是 `default` |
| `${dir}` | 插件文件夹 |
| `${data}` | 这个插件自己的数据文件夹。要写文件就写到这里 |
| `${env:NAME}` | 环境变量 |
| `${file:~/.app/token}` | 文件的第一行 |
| `${json:%ProgramData%/App/host.json#token}` | JSON 文件里的一个字段，嵌套用点：`#a.b` |

`${file:}` 和 `${json:}` 每次连接都会重新读。有的程序每次启动都换端口和令牌，用它就能自动跟上。文件还不存在时，插件显示「等程序打开」。

## 主程序替插件做的事

- 所有调用共用一条到 MCP 的会话。对会话数有限制、或者把状态绑在会话上的程序，这样才稳。
- 对外只有带 token 的无状态 Streamable HTTP。每个插件一个 token。
- 慢的调用自动改成流式返回，每 15 秒发一次心跳，避免中间的代理断开。
- 会读懂每个调用再重新写一遍发给插件，所以检查的、显示的和执行的是同一份内容。不认识的 MCP 方法不转发。
- 意外退出会自动重启，连续 5 次失败就停下来显示原因。停止时连同它启动的子进程一起关掉。

## 关进项目文件夹

Windows 和 Mac 上，用户可以把你的插件关进一个文件夹（见[项目文件夹](permissions.md#项目文件夹)）。不用你写什么，但有几件事会影响它能不能用：

- 只有主程序启动的插件（写了 `run`）能关，而且 `run.cwd` 要在插件文件夹里，或者不写。
- 它在里面看到的 `${dir}` 是插件文件夹的一份副本；`${data}` 还是原来那个，可以写。
- `HOME`、`USERPROFILE`、`APPDATA`、`TEMP`（Mac 上是 `HOME` 和 `TMPDIR`）和 uv、npm 的缓存都换成它单独的一份，所以读不到用户主目录里的配置和登录信息。需要的东西做成设置。
- 没写 `cwd`、参数里也没提到插件文件夹里的文件时，工作目录就是项目文件夹。
- Windows 上，Node.js 的插件在里面用 `child_process` 开别的程序，`spawn`、`exec`、`execFile` 和它们的 `Sync` 版本都能用。`fork`（带 `ipc` 的）和第三个以后的 `pipe` 用不了，会报 `EPERM`。Python 没有这个问题，Mac 上也没有。
- 设成 `ask` 的工具默认还是问，除非用户勾上「在里面做事不用问我」。

## 规矩

- **固定版本号**，比如 `==1.2.3`。不要写 `latest`。
- 插件只负责启动或下载别人的程序。除非许可证允许，不要把别人的代码放进来。
- 插件文件夹里的任何文件变了，下次启动都会重新让用户确认。所以运行时别往插件文件夹里写东西。
- stdio 的程序只能往标准输出写 MCP 消息，其他输出走标准错误。
