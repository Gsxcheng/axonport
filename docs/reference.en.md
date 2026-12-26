# Details

[中文](reference.md) · [Front page](../README.en.md)

- [Adding plugins](#adding-plugins)
- [Reaching it from outside](#reaching-it-from-outside)
- [Updates](#updates)
- [Security](#security)
- [Options](#options)
- [Building it](#building-it)

## Adding plugins

**From the market**: press "Install", look at the command that it runs, and agree. There are two groups:

- **Tried by us**: they lie in this repository. We ran each of them, and the page says when, where and how. That is no promise that they are safe.
- **From everyone**: they lie in their authors' own GitHub repositories and show up through the topic `axonport-plugin`. **Nobody has reviewed them.** Install what you trust.

A plugin that turns out to do harm is taken out, and stopped with the reason where it is installed. See [how to put yours there](publish.en.md).

**By hand**, under "Add":

| Way | What to give |
| --- | --- |
| A command | The one in the server's instructions, such as `uvx some-mcp==1.2.3`. JSON with `mcpServers`, a `claude mcp add …` line, or the http address of a server that is already open work too. Keys in it are stored apart from the command |
| A folder or zip | One with a `plugin.json` |
| A Git address | Of a repository, or of a folder in one. Public GitHub repositories need no Git on your computer, others do. It can be checked for updates later |

Each shows what would run and where it comes from, and nothing is put in place or started before you agree. Updates work the same way. Token, settings and permissions stay, and the old folder is kept in `plugins/.removed`.

## Reaching it from outside

One port is all there is. Point a tunnel, such as Cloudflare Tunnel, at `http://127.0.0.1:9192` and enter your domain under "Settings". Each plugin is then at `https://your-domain/<plugin>/mcp`, and new plugins need no new route. Read [Security](#security) first.

## Updates

- It looks for a new version on GitHub every 6 hours and tells you on the page and in the tray menu. It installs one when you press the button. Under "Settings" it can also do so by itself while the computer is idle, or not look at all.
- Before installing it checks the [attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations) that GitHub built the file from this repository at that version. Swapping the file on the release page does not get past that.
- If the new version does not start or answer, the old one and its settings come back by themselves.
- Plugins from a Git address are marked in the list when there is a new version. If the command stays the same, one click updates; if not, you see it again first.
- A proxy, a mirror for GitHub and package mirrors in China are under "Settings". What comes through a mirror is checked in the same way.

## Security

- Plugins run programs on your computer. Install what you trust. A new or changed plugin does not run before you have seen its command and agreed.
- Every request to the open port needs the token of its plugin. Whoever has a token can use the tools that you allow in that plugin, and can keep asking you, so do not hand it out.
- **For the internet, put a layer such as Cloudflare Access in front**, and let only your client through.
- The page is on another port (9191) and opens only from the tray icon, with a ticket that works once. Other sites, other local ports and requests through the tunnel are refused.
- Adding from Git or a zip only writes files and runs nothing. A package with absolute paths, `..` or odd names is refused as a whole.
- On Windows, tokens and secret settings are stored with DPAPI, for your Windows account only; elsewhere, file permissions protect them. Logs hold tool names and times, and whatever a plugin prints. The record of calls holds arguments, with known secrets and password-like arguments blanked out. A password written into code is not recognized.

## Options

| Option | Environment | Default |
| --- | --- | --- |
| `--mcp-listen` | `AXONPORT_MCP_LISTEN` | `127.0.0.1:9192` |
| `--admin-listen` | `AXONPORT_ADMIN_LISTEN` | `127.0.0.1:9191`, 127.0.0.1 only |
| `--data` | `AXONPORT_DATA` | `%LOCALAPPDATA%\axonport` |
| `--plugins` | `AXONPORT_PLUGINS` | `plugins` next to the program |
| `--headless` | `AXONPORT_HEADLESS` | No tray and no windows, for servers |
| `--hidden` | | Does not open the page, not even the first time |

`AXONPORT_TOKEN_<plugin>` and `AXONPORT_SET_<plugin>_<setting>` give tokens and settings from outside. An `axonport.local.json` next to the program ([example](../axonport.local.example.json)) is read at the first start. Do not commit it.

## Building it

Needs Go 1.27.3 or newer.

```sh
go test ./...
GOOS=windows go build -trimpath -ldflags "-s -w -H windowsgui" -o axonport.exe .
```

It also builds for Linux and macOS, without a tray there. Releases are built, proved and checked by `.github/workflows/release.yml`, and the list of the market is made every hour by `.github/workflows/market.yml`. After changing dependencies run `go run ./tools/licenses`. Icons are in `winres/`; after a change run `go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64`.
