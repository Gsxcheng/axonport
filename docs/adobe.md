# Premiere Pro 和 After Effects

[English](adobe.en.md) · [回到首页](../README.md)

这两个插件启动别人做的开源 MCP，不含它们的代码，和 Adobe 没有关系。第一次用，请拿一个复制出来的项目试。

两个都要先装 [Node.js](https://nodejs.org) 24 或更新，而且 AxonPort、Adobe 软件和项目都在同一台电脑上。

## Premiere Pro

用的是 [premiere-pro-mcp](https://github.com/leancoderkavy/premiere-pro-mcp)，2020 到 2026 版。它靠 Premiere 里的一个小面板传话，所以要多装一次面板：

1. 退出 Premiere Pro。
2. 在终端里运行 `npx -y premiere-pro-mcp@1.33.0 --install-cep`。它把面板放进你账号的 Adobe 扩展文件夹，并打开 Adobe 的「允许没签名的扩展」开关（`PlayerDebugMode`），这个开关对别的扩展也有效。
3. 打开 Premiere Pro，菜单「窗口 → 扩展 → MCP for Adobe Premiere Pro」，看到 Running 就行。
4. 在 AxonPort 的市场里装上 Premiere Pro，让 AI 先调用 `verify_premiere_connection`。

不要面板了：`npx -y premiere-pro-mcp@1.33.0 --uninstall-cep`，那个开关会留着。

默认只给 AI 八十来个常用工具，设置里能加。能运行任意脚本的两个工具是关着的，它的使用统计也关了。

## After Effects

用的是 [mcp-aftereffects](https://github.com/kumoproductions/mcp-aftereffects)，2024 到 2027 版，不用装面板。

1. 打开 After Effects，「首选项 → 脚本和表达式」里勾上「允许脚本写入文件和访问网络」。这对所有脚本都有效。
2. 在 AxonPort 的市场里装上 After Effects，让 AI 先调用 `ae_project_info`。
3. Mac 第一次会问能不能控制 After Effects，要允许。

Windows 上每次调用都会把 After Effects 弹到最前面。嫌烦的话，运行 `npx -y @kumoproductions/mcp-aftereffects@0.3.3 install-agent`，再重开 After Effects。它往你账号的启动脚本文件夹里放一个小脚本；`uninstall-agent` 去掉。

能运行任意脚本的 `eval.run` 是关着的。

## 要知道的

- 看项目的工具直接放行；改动、导出、存盘都先问你。在插件那一页可以把常用的改成直接放行。
- AI 会看到素材的路径和名字，它们会发给你用的那个 AI。
- 这两个关不进[项目文件夹](permissions.md#项目文件夹)：它们和 Adobe 软件靠系统的临时文件夹传话，关起来就断了。
