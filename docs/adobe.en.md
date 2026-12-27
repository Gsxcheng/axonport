# Premiere Pro and After Effects

[中文](adobe.md) · [Back to the front page](../README.en.md)

These two plugins start open source MCP servers by other people. They hold none of that code and have nothing to do with Adobe. Try them on a copy of a project first.

Both need [Node.js](https://nodejs.org) 24 or later, and AxonPort, the Adobe program and the project on the same computer.

## Premiere Pro

It starts [premiere-pro-mcp](https://github.com/leancoderkavy/premiere-pro-mcp), for the versions 2020 to 2026. A small panel inside Premiere passes the messages on, so that has to be installed once:

1. Quit Premiere Pro.
2. Run `npx -y premiere-pro-mcp@1.33.0 --install-cep` in a terminal. It puts the panel into the Adobe extensions folder of your account and turns on Adobe's switch for unsigned extensions (`PlayerDebugMode`), which holds for other extensions too.
3. Open Premiere Pro and choose Window → Extensions → MCP for Adobe Premiere Pro. It should say Running.
4. Install Premiere Pro from the market of AxonPort, and let the AI call `verify_premiere_connection` first.

To remove the panel: `npx -y premiere-pro-mcp@1.33.0 --uninstall-cep`. The switch stays on.

The AI gets about eighty common tools; the settings add more. The two tools that run any script are off, and so are its usage statistics.

## After Effects

It starts [mcp-aftereffects](https://github.com/kumoproductions/mcp-aftereffects), for the versions 2024 to 2027. There is no panel to install.

1. Open After Effects and turn on “Allow Scripts to Write Files and Access Network” under Preferences → Scripting & Expressions. This holds for every script.
2. Install After Effects from the market of AxonPort, and let the AI call `ae_project_info` first.
3. A Mac asks once whether After Effects may be controlled. Allow it.

On Windows each call brings After Effects to the front. To avoid that, run `npx -y @kumoproductions/mcp-aftereffects@0.3.3 install-agent` and open After Effects again. It puts a small script into the startup folder of your account; `uninstall-agent` takes it out.

`eval.run`, which runs any script, is off.

## Good to know

- Tools that only look at the project pass; changes, exports and saving ask first. On the plugin's page you can let the ones you use often pass.
- The AI sees the names and paths of your footage, and they go to the AI service that you use.
- Neither can be kept in a [project folder](permissions.en.md#project-folder): they talk to the Adobe programs through the temporary folder of the system, which would be cut off.
