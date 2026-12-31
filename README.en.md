<div align="center">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/logo-dark.svg"><img src="docs/pictures/logo-light.svg" alt="AxonPort" width="360"></picture>

**One small app in the tray or menu bar for all your MCP servers**

One port · a plugin market · one-click updates · a folder that keeps the AI in

**Windows** 10 and later · **macOS** 13 and later, Apple silicon and Intel · **Linux** in a terminal

[Download](https://github.com/Gsxcheng/axonport/releases/latest) · [Get started](#get-started) · [Write a plugin](docs/plugin-guide.md) · [Changes](CHANGELOG.md) · [中文](README.md)

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/page-en-dark.png"><img src="docs/pictures/page-en-light.png" alt="The management page with the state and buttons of each plugin" width="860"></picture>

</div>

MCP (Model Context Protocol) lets an AI use the programs on your computer. Install a few servers, and each wants a window, a port, a token and a tunnel of its own. AxonPort puts them in one place: each server is a plugin with a switch and a button that copies what your AI program needs.

- **Nothing to install**: a single exe on Windows, an app on the Mac. It sits in the tray (on a Mac, the menu bar), shows a red dot when a plugin stopped, and says why in plain words.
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

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/folder-en-dark.png"><img src="docs/pictures/folder-en-light.png" alt="The project folder: free inside, held by Windows outside, and what is to be deleted is only moved" width="860"></picture>

Choose a folder, and the AI does as it likes in there without a window. Files outside are **held by the system**: it cannot change or delete them, and that does not rest on reading code. Inside it cannot delete either, only move things to a folder that you empty yourself. No administrator rights needed.

The system does not hold the network, so a held plugin can still go online. [What is held, and what is not →](docs/permissions.en.md#project-folder)

## Use your other computer

Hand renders, code and command-line work to another computer of yours. Install AxonPort on both and pair them once: the helper shows a code, you type it on the main computer, and press Allow on the helper. Commands run only in a folder you chose on the helper, held there by the system; commands that go online or install something ask you first on the main computer. Windows, Mac and Linux all work; a Linux machine without a screen is paired from the terminal. [How to pair, and what it holds →](docs/other-computer.en.md)

## The plugin market

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/market-en-dark.png"><img src="docs/pictures/market-en-light.png" alt="The market: where each plugin comes from, its stars and downloads, and whether we set it up" width="860"></picture>

Press "Install", look at the command that it runs, and agree. Anyone can keep a plugin in their own GitHub repository, give it the topic `axonport-plugin`, and it shows up here: [add yours](docs/publish.en.md). Nobody has reviewed other people's plugins, so install what you trust.

It also holds the [Official MCP Registry](https://registry.modelcontextprotocol.io): nearly thirty thousand servers that run on a computer, with their sources and, for most, their stars, installed with a click. Nobody has reviewed those either. [Where they come from →](docs/publish.en.md#the-whole-mcp-catalogue)

| Plugin | What it does |
| --- | --- |
| [Blender](https://github.com/ahujasid/blender-mcp) | Lets the AI model, look at the scene and render in Blender |
| [Excel](https://github.com/haris-musa/excel-mcp-server) | Reads and writes workbooks and charts, without Excel |
| [Git](https://github.com/modelcontextprotocol/servers/tree/main/src/git) | Shows changes and history; commits need your yes |
| [Google Workspace](https://github.com/taylorwilsdon/google_workspace_mcp) | Gmail, Calendar, Drive, Docs, Sheets and Slides; sending, sharing and deleting ask first. [What it needs](docs/accounts.en.md#google-workspace) |
| [Google Maps](https://developers.google.com/maps/ai/grounding-lite), [GitHub](https://github.com/github/github-mcp-server), [Notion](https://github.com/makenotion/notion-mcp-server), [Figma](https://github.com/GLips/Figma-Context-MCP), [Microsoft 365](https://github.com/softeria/ms-365-mcp-server), [Slack](https://github.com/korotovsky/slack-mcp-server), [Feishu or Lark](https://github.com/larksuite/lark-openapi-mcp) | With accounts of your own. [What they need](docs/accounts.en.md) |
| [Chrome DevTools](https://github.com/ChromeDevTools/chrome-devtools-mcp), [Playwright](https://github.com/microsoft/playwright-mcp) | Find out what is wrong with a website in Chrome, or have a browser click through pages for you |
| [Photoshop](https://github.com/alisaitteke/photoshop-mcp) | Look at and change the pictures you have open; saving, scripts and generative credits ask first |
| [Premiere Pro](https://github.com/leancoderkavy/premiere-pro-mcp), [After Effects](https://github.com/kumoproductions/mcp-aftereffects) | Look at and change the project you have open; changes ask first. [How to install](docs/adobe.en.md) |
| [Filesystem](https://github.com/modelcontextprotocol/servers/tree/main/src/filesystem), [Fetch](https://github.com/modelcontextprotocol/servers/tree/main/src/fetch), [Memory](https://github.com/modelcontextprotocol/servers/tree/main/src/memory), [Time](https://github.com/modelcontextprotocol/servers/tree/main/src/time) | Small tools from the MCP project |
| [Telegram](https://github.com/chigwell/telegram-mcp) | Starts the telegram-mcp that you installed and signed in |
| [OpenChatCut](https://github.com/0xsline/OpenChatCut), [App Sandbox](https://github.com/jamesstringer90/appsandbox) | Connects to these programs while you have them open |

What is not there can be added as a command, such as `uvx some-mcp==1.2.3`. Plugins only start or connect to these projects, contain none of their code, and are not affiliated with them.

## Get started

1. Download the zip from [Releases](https://github.com/Gsxcheng/axonport/releases/latest) and open it.
   - **Windows**: unpack it to a folder where it stays, and double-click `axonport.exe`. It has no code signature, so the system may stop it: "More info → Run anyway".
   - **Mac**: drag AxonPort into Applications and open it. The system stops it the first time; [this is how you let it through](docs/reference.en.md#opening-it-on-a-mac-the-first-time).
   - **Linux**: there is no icon and no window. Run `./axonport` in a terminal and open the page at the address that it prints. For a new version, download it and replace this one.
2. Turn on a plugin under "Built in", or install one under "Discover". The first time you see the command that it runs, and it starts when you agree.
3. Press "Copy for AI" and paste the result into the MCP settings of your AI program.

The page walks you through it the first time: press "Connect", and Claude Code, ChatGPT desktop and Codex, Grok Build (Cursor until lately), Copilot in VS Code, Antigravity, WorkBuddy, CodeBuddy, Qoder CLI, Kimi Code, Qwen Code, OpenCode, Gemini CLI or the Claude app on this computer can use every plugin that is on, also later ones, with nothing to paste. [What that changes →](docs/reference.en.md#connecting-an-ai)

The icon in the tray or menu bar opens the page again. To reach it from elsewhere, see [how to connect a tunnel](docs/reference.en.md#reaching-it-from-outside).

## Where it stands

This is an early version (v0.10). The automated tests pass on Windows, macOS and Linux, with a real Blender on GitHub's Windows and Mac among them. Versions 0.4, 0.5 and 0.8 have been used on a Windows 11 computer with a real Blender. Updates, and going back from a broken one, have been tried on GitHub's Windows and Macs. "Connect AI" and "Other computer" are new in this version, and the second has not been tried between two real computers yet. Nobody uses the Mac version every day yet, so please [tell us](https://github.com/Gsxcheng/axonport/issues) what goes wrong.

**It is not a perfect lock.** Code that you allow has all the rights of your account. The rules of auto can be got round and only save you clicks. [What this does not stop →](docs/permissions.en.md#what-this-does-not-stop)

Planned: a server version with Docker and a login, the stateless protocol of MCP 2026-07-28, and a tray on Linux.

## More

- [Permissions and the project folder](docs/permissions.en.md)
- [Adding plugins, updates, security, options, building it](docs/reference.en.md)
- [Plugin guide](docs/plugin-guide.md), in Chinese for now: a folder with a `plugin.json` is enough, and [`examples/hello`](examples/hello) is one to copy
- [Put your plugin in the market](docs/publish.en.md)

## Thanks

The ideas of plugins behind a local gateway, of authors keeping them in their own repositories, of updating itself and of the bar on the left come from [Magpie](https://github.com/yetone/magpie); none of its code is used. Auto draws on [OpenAI Codex](https://github.com/openai/codex) (Apache-2.0) and [toolgate](https://github.com/RiskAverseTech/toolgate) (MIT), and the project folder on Codex's Windows sandbox; no code or text was copied. [mcpproxy-go](https://github.com/smart-mcp-proxy/mcpproxy-go) is a similar project.

[MIT](LICENSE). The libraries in the program keep their own licenses, see [NOTICE](NOTICE) and [web/third-party.txt](web/third-party.txt).
