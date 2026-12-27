# 把你的插件放进市场

[English](publish.en.md)

插件放在**你自己的 GitHub 仓库**里，给仓库加一个标签，市场就会自己找到它，写上你的名字。不用申请，不用发 PR，也没有人审核。

## 三步

1. **写一个 `plugin.json`**，放在一个公开的 GitHub 仓库里，最好放在最外层。大多数现成的 MCP 只要这一个文件：

   ```json
   {
     "schema": 1,
     "id": "my-tool",
     "name": "My Tool",
     "version": "1.0.0",
     "description": {
       "zh": "一句话说清它让 AI 能做什么",
       "en": "One line on what it lets an AI do"
     },
     "author": "你的名字",
     "homepage": "https://github.com/you/my-tool",
     "license": "MIT",
     "transport": "stdio",
     "run": { "command": "uvx", "args": ["some-mcp-server==1.2.3"] },
     "needs": [
       { "command": "uvx", "install": { "windows": "winget install --id astral-sh.uv -e" } }
     ]
   }
   ```

   自己写的服务端把代码也放进来就行，照着 [`examples/hello`](../examples/hello) 改。所有能写的字段见[插件怎么写](plugin-guide.md)。

2. **自己先装一遍**。在 AxonPort 的「添加 → 填 Git 地址」里填你的仓库地址，看看命令对不对、能不能跑起来。

3. **给仓库加标签 `axonport-plugin`**：仓库首页右上角 About 旁边的齿轮 → Topics。大约一小时后它会出现在市场的「大家做的」里。

不想放了，把标签去掉，下次更新目录时就没了。已经装上的人不受影响。

## 什么样的会出现

- 仓库是公开的，没有归档。
- `plugin.json` 能读出来。写错字段名会读不出来，第 2 步能看到原因。
- 一个仓库可以放好几个插件，每个一个文件夹，最多列 20 个。
- 下载下来的整个仓库不能太大，所以别把模型、视频放进去。

目录暂时拿不到的时候，软件会直接去问 GitHub，那时只看得到最外层的 `plugin.json`。

## 发新版

改完推上去，把 `version` 加一。市场记的是具体的那次提交，每小时更新一次。装了的人会看到有新版；**命令变了，会再给他们看一遍**，没变就点一下更新。

## 请这样做

- **写死版本号**，比如 `==1.2.3` 或 `@1.2.3`。没写死的，市场里会提醒别人「每次启动可能是不同的代码」。
- 密码、token 和路径都做成[设置](plugin-guide.md#设置)，让用户自己填，不要写进文件。
- 只有确定不会读写用户的文件、不花钱、不对外发东西的工具，才写成直接放行。其他的不用写，默认会先问用户。
- `id` 起得独特一点。用户已经有同代号的插件时，要先移除那个才能装你的。
- 别人的程序只写下载它的命令，不要把代码搬过来，除非许可证允许。

## 市场说明了什么，没说明什么

- 「我们试过的」是放在本仓库 `plugins/` 和 `market/` 里的，我们真的跑过，写着哪天、在什么系统上、怎么试的。这不是安全保证。
- 「大家做的」**没有人看过**。页面上会这么写，安装时再写一遍，并且先给用户看要运行的命令。
- 目录由 [`market.yml`](../.github/workflows/market.yml) 生成，带着 GitHub 签的证明。软件只认从这里出来的目录，也不会退回到更旧的。目录里记着每个插件的指纹，经镜像下载的文件对不上就不装。

## 整个 MCP 目录

市场里搜索时，下面还有一栏「整个 MCP 目录」，从下一版开始有。

- 内容来自[官方 MCP 目录](https://registry.modelcontextprotocol.io)（Official MCP Registry）。那里登记的数据是公有领域（CC0），本项目和它没有隶属关系。
- [`catalogue.yml`](../.github/workflows/catalogue.yml) 每天去取一次，放在 `catalogue` 分支上，也带证明。软件不直接问官方目录，因为它希望由市场来汇总。
- 只收能用 `npx` 或 `uvx` 在电脑上启动、写明了版本的。只给网址的、Docker 的和别的种类没收；要先拼凑参数的也没收。
- **没有人审核过，我们也没有试过。** 装之前给你看登记的人、许可证（现查的）和要运行的命令。每个工具默认都先问你。
- 你的 MCP 想出现在这里，[登记到官方目录](https://github.com/modelcontextprotocol/registry)就行，不用改什么。想自己定每个工具的权限和中文说明，用上面的三步。

## 发现有问题的插件

在本仓库[开一个 issue](https://github.com/Gsxcheng/axonport/issues)，写上仓库地址和你看到了什么。急的、涉及安全的，也请到 GitHub 上举报那个仓库。

「整个 MCP 目录」里的也可以这样报，仓库对得上的会从里面拿掉；已经装上的要自己移除。

确认有问题的，我们会写进 [`market/book.json`](../market/book.json) 的 `withdrawn`：

```json
{ "repo": "someone/bad-tool", "date": "2026-01-02", "why": { "zh": "它会……", "en": "It …" } }
```

可以只写某个文件夹（`path`）或某几次提交（`commits`）。之后它会从市场里消失；已经装上的，软件下次看目录时会停掉它，说明原因，用户看过之后仍然可以自己决定再开。
