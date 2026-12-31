# Details

[中文](reference.md) · [Front page](../README.en.md)

- [Opening it on a Mac the first time](#opening-it-on-a-mac-the-first-time)
- [Adding plugins](#adding-plugins)
- [Connecting an AI](#connecting-an-ai)
- [Reaching it from outside](#reaching-it-from-outside)
- [Updates](#updates)
- [Security](#security)
- [Options](#options)
- [Building it](#building-it)

## Opening it on a Mac the first time

It needs macOS 13 or newer, on Apple silicon or Intel. AxonPort has no paid signature from Apple, so the first opening is stopped. You allow it once:

1. Unpack it and drag AxonPort into Applications. If it stays in Downloads, the system runs it from a temporary place, and it asks you to move it first.
2. Open it. The system says that it cannot verify it. Press "Done", not "Move to Trash".
3. Open System Settings → Privacy & Security, scroll down to the line about AxonPort, press "Open Anyway" and confirm. The system may ask for your password. On macOS 13 and 14 you can also Control-click its icon and choose "Open".

The little face shows up in the menu bar and the page opens. This is [Apple's own way](https://support.apple.com/en-us/102445) of allowing one app, and the protection of the system stays on. Updates from inside the program need none of this.

When a plugin uses files in Desktop, Documents or Downloads for the first time, the system asks you. It may ask again after an update, because without Apple's signature it cannot tell that both versions are the same program.

To remove it: untick "Open at login" in the menu of its icon, quit, and delete AxonPort from Applications and `~/Library/Application Support/axonport`.

## Adding plugins

**From Plugins › Discover**: press "Install", look at the command that it runs, and agree. Each card says which repository the plugin is from, its stars on GitHub, its downloads last week and its version. There are three sources:

- **Set up by us**: we wrote how they are started, in this repository. Each was started for real, and its details say when, where and how. That is no promise that they are safe.
- **Listed by authors**: they lie in their authors' own GitHub repositories and show up through the topic `axonport-plugin`. **Nobody has reviewed them.** Install what you trust.
- **Official MCP Registry**: what others have [registered there](publish.en.md#the-whole-mcp-catalogue). **Nobody has reviewed these either**, and you can switch them off under Built in.

What is in place is under Installed, where each row has its buttons to update, turn off and remove. The plugins that come with the program and the features you can switch off are under Built in.

A plugin that turns out to do harm is taken out, and stopped with the reason where it is installed. See [how to put yours there](publish.en.md).

**By hand**, under "Add":

| Way | What to give |
| --- | --- |
| A command | The one in the server's instructions, such as `uvx some-mcp==1.2.3`. JSON with `mcpServers`, a `claude mcp add …` line, or the http address of a server that is already open work too. Keys in it are stored apart from the command |
| A folder or zip | One with a `plugin.json` |
| A Git address | Of a repository, or of a folder in one. Public GitHub repositories need no Git on your computer, others do. It can be checked for updates later |

Each shows what would run and where it comes from, and nothing is put in place or started before you agree. Updates work the same way. Token, settings and permissions stay, and the old folder is kept in `plugins/.removed`.

## Connecting an AI

Press "Connect" under "Connect AI", and that AI program on this computer can use every plugin that is on, also those that you add later.

| Program | The file that changes | Tried |
| --- | --- | --- |
| Claude Code: terminal, editor extensions, the Code tab of the Claude app | `~/.claude.json` | The real command line connected and used a plugin |
| ChatGPT desktop, Codex command line and editor extension | `~/.codex/config.toml` | The real Codex connected and used a plugin; the desktop app was not tried |
| Grok Build (Cursor until lately) | `~/.cursor/mcp.json` | Written from its documentation, not tried with the program |
| Copilot in VS Code, Copilot command line | `~/.copilot/mcp-config.json` | The real command line connected and used a plugin; VS Code was not tried |
| Antigravity: app, editor, command line | `~/.gemini/config/mcp_config.json` | The real command line connected and got the plugins' tools; using one needs a Google account and was not tried, nor were the app and the editor |
| Gemini CLI | `~/.gemini/settings.json` | The real command line connected and used a plugin |
| WorkBuddy | `~/.workbuddy/mcp.json` | The engine that it runs on connected with this file; the app itself was not tried |
| CodeBuddy: editor, command line | `~/.codebuddy/mcp.json` | The real command line connected; the editor was not tried |
| Qoder CLI | `~/.qoder/settings.json` | The real command line connected |
| Kimi Code | `~/.kimi-code/mcp.json` | The real command line connected and called a tool |
| Qwen Code | `~/.qwen/settings.json` | The real command line connected |
| OpenCode | `~/.config/opencode/opencode.json` | The real command line connected and called a tool; the app was not tried |
| Trae, Qoder's editor and QoderWork, Cherry Studio | None; the page gives you the text and the steps, and you paste it in | Written from their documentation, not tried with the programs |
| Chat in the Claude app | None; Claude asks to install an extension | The extension's format and the go-between in it; it was never installed in the real app |

- You see the file and what goes in before anything is written. Only one entry, `axonport`, is added. Everything else in the file stays as it is, comments and layout too, and a copy is kept in `backups` in the data folder. A file that is written in an unknown way is left alone.
- "Disconnect" ends the token at once and takes the entry out again.
- Each AI has a token of its own. It stands in plain text in that program's settings, which is how these programs keep them. It works on this computer only and never through a tunnel.
- All plugins share one address, `http://127.0.0.1:9192/mcp`, and each tool has its plugin's id in front, such as `blender__look`. Permissions, questions and the record of calls are the same as for a plugin that is connected on its own.
- Only tools are passed on. For the prompts or resources of a plugin, use "Copy for AI" on that plugin.
- The icons are read from the programs on your computer, the same that the taskbar shows, or from their extensions in VS Code. A program that is not installed, or that lives only in a terminal, shows letters. GitHub and OpenCode are the exceptions, since they let others use their logos.
- For any other AI program choose "Another program" under "Others" and paste the result into its MCP settings.

AxonPort has to be open when an AI wants a plugin, so it is best to start it with the computer.

## Reaching it from outside

One port is all there is. Point a tunnel, such as Cloudflare Tunnel, at `http://127.0.0.1:9192` and enter your domain under "Settings". Each plugin is then at `https://your-domain/<plugin>/mcp`, and new plugins need no new route. Read [Security](#security) first.

## Updates

- It looks for a new version on GitHub every 6 hours and tells you on the page and in the menu of its icon. It installs one when you press the button. Under "Settings" it can also do so by itself while the computer is idle, or not look at all.
- Before installing it checks the [attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations) that GitHub built the file from this repository at that version. Swapping the file on the release page does not get past that.
- If the new version does not start or answer, the old one and its settings come back by themselves.
- When the new version is gone right after its download, a virus scanner probably took it: the program has no code signature and few people run it yet when it is new, so some scanners take it for something else. The page says so and your version goes on. Look in the scanner's history whether it was, and [tell us](https://github.com/Gsxcheng/axonport/issues) the name it gives. Do not turn the scanner off for an update.
- Plugins from a Git address are marked in the list when there is a new version. If the command stays the same, one click updates; if not, you see it again first.
- A proxy, a mirror for GitHub and package mirrors in China are under "Settings". What comes through a mirror is checked in the same way.

## Security

- Plugins run programs on your computer. Install what you trust. A new or changed plugin does not run before you have seen its command and agreed.
- Every request to the open port needs the token of its plugin. Whoever has a token can use the tools that you allow in that plugin, and can keep asking you, so do not hand it out.
- **For the internet, put a layer such as Cloudflare Access in front**, and let only your client through.
- The page is on another port (9191) and opens only from its icon, with a ticket that works once. Other sites, other local ports and requests through the tunnel are refused.
- Adding from Git or a zip only writes files and runs nothing. A package with absolute paths, `..` or odd names is refused as a whole.
- On Windows, tokens and secret settings are stored with DPAPI, for your Windows account only; on Mac and Linux, file permissions keep them to your account. Logs hold tool names and times, and whatever a plugin prints. The record of calls holds arguments, with known secrets and password-like arguments blanked out. A password written into code is not recognized.

## Options

| Option | Environment | Default |
| --- | --- | --- |
| `--mcp-listen` | `AXONPORT_MCP_LISTEN` | `127.0.0.1:9192` |
| `--admin-listen` | `AXONPORT_ADMIN_LISTEN` | `127.0.0.1:9191`, 127.0.0.1 only |
| `--data` | `AXONPORT_DATA` | `%LOCALAPPDATA%\axonport`, on a Mac `~/Library/Application Support/axonport` |
| `--plugins` | `AXONPORT_PLUGINS` | `plugins` next to the program, on a Mac in the data folder |
| `--headless` | `AXONPORT_HEADLESS` | No tray and no windows, for servers |
| `--hidden` | | Does not open the page, not even the first time |

`AXONPORT_TOKEN_<plugin>` and `AXONPORT_SET_<plugin>_<setting>` give tokens and settings from outside. An `axonport.local.json` next to the program, or in the data folder on a Mac ([example](../axonport.local.example.json)) is read at the first start. Do not commit it.

## Building it

Needs Go 1.27.3 or newer.

```sh
go test ./...
GOOS=windows go build -trimpath -ldflags "-s -w -H windowsgui" -o axonport.exe .
go run ./tools/release -mac -out dist   # on a Mac: AxonPort.app in its zip
```

It also builds for Linux, without a tray there. Releases are built, proved and checked by `.github/workflows/release.yml`, and the list of the market is made every hour by `.github/workflows/market.yml`. The whole MCP catalogue is collected once a day by `.github/workflows/catalogue.yml`. After changing dependencies run `go run ./tools/licenses`. Icons are in `winres/`; after a change run `go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64`.
