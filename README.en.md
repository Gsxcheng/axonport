<div align="center">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/logo-dark.svg"><img src="docs/pictures/logo-light.svg" alt="AxonPort" width="360"></picture>

**One small tray app for all your MCP servers**

One port · a plugin market · one-click updates · a folder that keeps the AI in

**Windows** works today · **macOS** is being made, nothing to download yet

[Download](https://github.com/Gsxcheng/axonport/releases/latest) · [Get started](#get-started) · [Write a plugin](docs/plugin-guide.md) · [Changes](CHANGELOG.md) · [中文](README.md)

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/page-en-dark.png"><img src="docs/pictures/page-en-light.png" alt="The management page with the state and switch of each plugin" width="860"></picture>

</div>

MCP (Model Context Protocol) lets an AI use the programs on your computer. Install a few servers, and each wants a window, a port, a token and a tunnel of its own. AxonPort puts them in one place: each server is a plugin with a switch and a button that copies what your AI program needs.

- **A single exe**, nothing to install. It sits in the tray, shows a red dot when a plugin stopped, and says why in plain words.
- **One port**, with an address and a token for each plugin. New plugins need no new tunnel route.
- **Kept apart**: a plugin that crashes restarts by itself, and the others go on.
- **Updates itself** with one click. It checks where the file comes from first, and goes back to the old version if the new one does not start.
- **No model, no API key**, and your code is sent nowhere.

## It asks before an AI touches your computer

<img src="docs/pictures/ask-en.png" alt="The small window at the bottom right: what the AI wants to do, what becomes of your files, whether it goes online" width="860">

Every tool has one of four levels: allow, auto, ask, off.

When it asks, a small window opens at the bottom right: what is about to happen, what becomes of your files, whether it goes online, how dangerous it is. You need not read code to answer.

Ordinary modelling code passes by itself. "Always allow" remembers one kind of action. Deleting and overwriting files is asked about every time.

[The levels, and how auto decides →](docs/permissions.en.md)

## Tired of windows? Give it a project folder

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/folder-en-dark.png"><img src="docs/pictures/folder-en-light.png" alt="The project folder: free inside, held by Windows outside, old files can be had back" width="860"></picture>

Choose a folder, and the AI does as it likes in there without a window. Files outside are **held by the system** (on Windows so far): it cannot change or delete them, and that does not rest on reading code. What it deletes or changes inside comes back with "Restore". No administrator rights needed.

Windows does not hold the network, so a held plugin can still go online. [What is held, and what is not →](docs/permissions.en.md#project-folder)

> In 0.8 this is for Blender. Git, Excel, Filesystem and others can be held too from the next version on.

## The plugin market

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/market-en-dark.png"><img src="docs/pictures/market-en-light.png" alt="The market: search, authors, licenses and the command that each plugin runs" width="860"></picture>

Press "Install", look at the command that it runs, and agree. Anyone can keep a plugin in their own GitHub repository, give it the topic `axonport-plugin`, and it shows up here: [add yours](docs/publish.en.md). Nobody has reviewed other people's plugins, so install what you trust.

| Plugin | What it does |
| --- | --- |
| [Blender](https://github.com/ahujasid/blender-mcp) | Lets the AI model, look at the scene and render in Blender |
| [Excel](https://github.com/haris-musa/excel-mcp-server) | Reads and writes workbooks and charts, without Excel |
| [Git](https://github.com/modelcontextprotocol/servers/tree/main/src/git) | Shows changes and history; commits need your yes |
| [Filesystem](https://github.com/modelcontextprotocol/servers/tree/main/src/filesystem), [Fetch](https://github.com/modelcontextprotocol/servers/tree/main/src/fetch), [Memory](https://github.com/modelcontextprotocol/servers/tree/main/src/memory), [Time](https://github.com/modelcontextprotocol/servers/tree/main/src/time) | Small tools from the MCP project |
| [Telegram](https://github.com/chigwell/telegram-mcp) | Starts the telegram-mcp that you installed and signed in |
| [OpenChatCut](https://github.com/0xsline/OpenChatCut), [App Sandbox](https://github.com/jamesstringer90/appsandbox) | Connects to these programs while you have them open |

What is not there can be added as a command, such as `uvx some-mcp==1.2.3`. Plugins only start or connect to these projects, contain none of their code, and are not affiliated with them.

## Get started

1. Download the zip from [Releases](https://github.com/Gsxcheng/axonport/releases/latest), unpack it to a folder where it stays, and double-click `axonport.exe`. It has no code signature, so Windows may stop it: "More info → Run anyway".
2. Turn on the switch of a plugin. The first time you see the command that it runs, and it starts when you agree.
3. Press "Copy for AI" and paste the result into the MCP settings of your AI program.

The tray icon opens the page again. To reach it from elsewhere, see [how to connect a tunnel](docs/reference.en.md#reaching-it-from-outside).

## Where it stands

This is an early version (v0.8), and the pictures show the next one in the making. The automated tests pass on Windows and Linux, with a real Blender on GitHub's Windows among them. Versions 0.4, 0.5 and 0.8 have been used on a Windows 11 computer with a real Blender. Updates have only been tried on a simulated Windows (Wine) so far.

**It is not a perfect lock.** Code that you allow has all the rights of your account. The rules of auto can be got round and only save you clicks. [What this does not stop →](docs/permissions.en.md#what-this-does-not-stop)

In the making: a macOS version, which comes out once it has passed on a real Mac. Planned: a server version with Docker and a login, the stateless protocol of MCP 2026-07-28, and a tray on Linux.

## More

- [Permissions and the project folder](docs/permissions.en.md)
- [Adding plugins, updates, security, options, building it](docs/reference.en.md)
- [Plugin guide](docs/plugin-guide.md), in Chinese for now: a folder with a `plugin.json` is enough, and [`examples/hello`](examples/hello) is one to copy
- [Put your plugin in the market](docs/publish.en.md)

## Thanks

The ideas of plugins behind a local gateway, of authors keeping them in their own repositories, of updating itself and of the bar on the left come from [Magpie](https://github.com/yetone/magpie); none of its code is used. Auto draws on [OpenAI Codex](https://github.com/openai/codex) (Apache-2.0) and [toolgate](https://github.com/RiskAverseTech/toolgate) (MIT), and the project folder on Codex's Windows sandbox; no code or text was copied. [mcpproxy-go](https://github.com/smart-mcp-proxy/mcpproxy-go) is a similar project.

[MIT](LICENSE). The libraries in the program keep their own licenses, see [NOTICE](NOTICE) and [web/third-party.txt](web/third-party.txt).
