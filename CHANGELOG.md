# What changed / 更新了什么

The page shows the part of a version in the language of its reader, so write both.
每个版本中英文都写：软件会按界面语言显示对应的那段。

## Next / 下一版

### 中文
- AI 软件和插件显示各家自己的图标，不再是我们画的。装在这台电脑上的，直接读它自己的图标；市场里的，用作者放的图标或 GitHub 头像。拿不到的才显示原来的图。
- 做插件的人：在 `plugin.json` 旁边放一张 `icon.png` 就会显示。

### English
- AI programs and plugins show their makers' own icons in place of our drawings. What is installed on this computer shows the icon it came with, and plugins in the market show their author's icon or GitHub picture. Our drawings are left for those that have none.
- For authors of plugins: an `icon.png` next to `plugin.json` is all it takes.

## 0.10.1

### 中文
- 火绒不会再把新版删掉了。0.10.0 的提醒名单里写了一个黑客工具的名字，火绒因此把整个软件当成那个工具。名字拿掉后，在装着火绒的 Windows 上试过，不再删。
- 更新时，新版要是被杀毒软件删掉或锁住，页面会直接这样告诉你。原来的版本照常用，自动更新也不会反复去试。
- 名单短了一条：AI 直接运行那个工具时，不再单独提醒；要先下载它，还是会问你。
- 你刚打开或关掉一个插件时，AI 偶尔会不知道，要重连才看得到，现在修好了。
- 从 0.9.0 升上来的，0.10.0 的新功能都在里面：一键连上 AI、用另一台电脑干活、Linux 版。

### English
- Huorong, a virus scanner, no longer deletes the new version. The list of commands that 0.10.0 warns about held the name of an attack tool, and Huorong took the whole program for that tool. The name is gone, and on a Windows with Huorong the program now stays.
- When a virus scanner deletes or locks a new version during an update, the page says so. The version you have keeps working, and automatic updates do not try again and again.
- That list is one name shorter: an AI that runs that tool by its name is no longer pointed out. Downloading it first still asks you.
- When a plugin was switched on or off, an AI now and then did not hear of it until it connected again. It does now.
- Coming from 0.9.0, you also get what 0.10.0 brought: AIs connected in one click, work on your other computer, and the version for Linux.

## 0.10.0

### 中文
- 第一次打开有引导页：连上你的 AI，开一个插件，对它说句话，亮绿灯就是通了。
- 一键连上这台电脑上的 Claude Code、ChatGPT 桌面版和 Codex、Grok Build（原来的 Cursor）、VS Code 里的 Copilot、反重力 Antigravity、WorkBuddy、CodeBuddy、Qoder 命令行、Kimi Code、Qwen Code、OpenCode、Gemini CLI 和 Claude 桌面版，不用自己粘贴。Trae、Qoder 编辑器和 Cherry Studio 要粘贴一下，页面会告诉你粘贴到哪。改它们的设置之前先给你看加什么，还会留一份备份，点「断开」就拿掉。
- 一个 AI 只连一次，就能用所有开着的插件，以后加的也算。每个 AI 用自己的 token，只在这台电脑上管用。
- 能用你的另一台电脑了：两台都装 AxonPort，配对一次，AI 就能把渲染、跑代码、命令行交给那台去跑。命令只在那台上你选的文件夹里跑，由系统关住；看得出要联网、装软件的，先在主电脑上问你。
- 有 Linux 版了，没有屏幕的机器也行，在终端里就能配对。它没有图标和弹窗，更新要自己换。
- 市场里多了 11 个插件：Google Workspace、Google Maps、GitHub、Notion、Figma、Photoshop、Microsoft 365、Slack、飞书、Chrome DevTools 和 Playwright。多数要用你自己的账号，先准备什么写在说明里。市场不跟着版本走，0.9.0 里也看得到。
- 更多插件显示每周下载量，新上架的也很快就有。
- 软件放在写不进去的文件夹里时，插件改放到数据文件夹，照样能装。

### English
- A guide for the first time: connect your AI, turn on a plugin, say something to it, and a green light shows that it works.
- One click connects Claude Code, ChatGPT desktop and Codex, Grok Build (Cursor until lately), Copilot in VS Code, Antigravity, WorkBuddy, CodeBuddy, Qoder CLI, Kimi Code, Qwen Code, OpenCode, Gemini CLI and the Claude app on this computer, with nothing to paste. Trae, Qoder's editor and Cherry Studio take one paste, and the page says where. You see what is added to their settings first, a copy is kept, and "Disconnect" takes it out again.
- An AI is connected once for every plugin that is on, also those that you add later. Each has a token of its own that works on this computer only.
- Use your other computer: with AxonPort on both, pair them once, and an AI can hand renders, code and commands to it. They run only in the folder that you choose there, held by the system. What can be seen to go online or install something asks you on the main computer first.
- There is a version for Linux, also for machines without a screen, which can be paired in a terminal. It has no icon and no windows, and you replace it by hand for a new version.
- The market has eleven more plugins: Google Workspace, Google Maps, GitHub, Notion, Figma, Photoshop, Microsoft 365, Slack, Feishu or Lark, Chrome DevTools and Playwright. Most use an account of yours, and the guide says what to prepare. The market does not wait for versions, so 0.9.0 shows them too.
- More plugins show their weekly downloads, new ones soon after they appear.
- When the program lies in a folder that it cannot write to, plugins go to the data folder, so they can still be installed.

## 0.9.0

### 中文
- 有 Mac 版了，苹果芯片和 Intel 都行，macOS 13 以上。图标、页面、弹窗、更新和项目文件夹，和 Windows 上一样。没有苹果的付费签名，第一次打开要多点几下，步骤写在说明里。
- 项目文件夹选一次就不用再管：AI 要用 Blender 而它没开着时，软件自己在文件夹里打开它，带上你上次的文件。
- 你自己打开的 Blender，页面会写明它没被关住，点一下能搬进来。也能放个快捷方式到桌面，双击就在文件夹里打开。
- 文件夹、Git、Excel、记事本和时间也能关进项目文件夹，在里面做事不弹窗。读网页也能关，但每个网址还是问你。
- 关进去的程序要是看得到你的桌面、文档这类文件夹，页面会列出来，点「别让它看」就挡住，你自己和别的软件照旧。
- 插件分成「发现」「已安装」「内置」三页，写明每个插件从哪来，查得到的还有星数和每周下载量，能一键全部更新。
- 能搜整个官方 MCP 目录，近三万个。没有人审核过它们，看过来源、许可证和命令再装，每个工具默认先问你。
- 市场里多了 Premiere Pro 和 After Effects。看项目直接放行，改动、导出、存盘先问你。装法写在说明里。
- 直接填 npm 包名、GitHub 仓库或一条命令，也能装。
- 免安装的 Blender 也找得到；找不到时，在页面上选一次位置。
- 关在文件夹里的 Blender，每次打开后头一次 EEVEE 渲染可能会慢：多给了显卡驱动一个存东西的地方，新一些的 NVIDIA 驱动可能要用。
- 修正：D 盘这类第二块硬盘上的文件夹选不了，报「Access is denied」。
- 修正：Blender 开着时，打开它的那一行会消失；刚打开的那一瞬间，AI 的调用会报「没有在运行」。
- 修正：关在文件夹里的 Python 建不了临时文件夹，Node.js 开不了别的程序。
- 修正：用 npx 的插件，参数里有空格就启动不了。没填的环境变量不再当成空值传过去。
- 修正：刚开机、任务栏还没出来时启动，软件可能退不出，也换不上新版。

### English
- There is a version for the Mac, for Apple silicon and Intel, from macOS 13. The icon, the page, the windows, updates and the project folder are the same as on Windows. It has no paid signature from Apple, so the first opening takes a few more clicks; the guide shows them.
- Choose the project folder once, and that is all: when an AI needs Blender and none is open, it opens in the folder by itself, with the file that you had open last.
- The page says when a Blender that you opened yourself is not held, and one button moves it in. A shortcut on the desktop opens Blender in the folder.
- Files, Git, Excel, notes and time can be kept in a project folder too, and work in it without a window. Fetch can be kept as well, but still asks about each address.
- When a program in the folder can see places such as your desktop or documents, the page lists them, and one button closes them to it. For you and all other programs nothing changes.
- Plugins have three pages, Discover, Installed and Built in, which show where each comes from and, where they are known, its stars and weekly downloads. One click updates them all.
- The whole Official MCP Registry can be searched, nearly thirty thousand servers. Nobody has reviewed them: look at the source, the license and the command before you install one. Every tool asks first.
- The market has Premiere Pro and After Effects. Looking at a project passes; changes, exports and saving ask first. The guide says how to install them.
- The name of an npm package, a GitHub repository or a whole command is enough to install as well.
- A portable Blender is found too, or you point to it once on the page.
- The first EEVEE render after each start of a held Blender could be slow. Graphics drivers have one more place to keep things now, which newer NVIDIA drivers may need.
- Fixed: folders on a second drive, such as D:, were refused with “Access is denied”.
- Fixed: the row that opens Blender vanished while Blender was open, and calls in the moment of opening were told that it was not running.
- Fixed: in the folder, Python could not make temporary folders and Node.js could not start other programs.
- Fixed: plugins that use npx did not start when an argument had a space in it. Environment variables that you leave empty are no longer passed on as empty values.
- Fixed: started before the taskbar was there, as right after signing in, the program could fail to quit and to update itself.

## 0.8.0

### 中文
- 新增「项目文件夹」（Blender 插件那一页）：选一个文件夹，从那里打开 Blender，AI 在里面新建、改动、删除、跑看不懂的代码都不再弹窗。
- 由 Windows 管住，不靠读代码：文件夹外面的文件它改不了、删不掉，也看不到你的桌面、文档、下载和浏览器数据。每次打开前先试一遍，关不住就不启用。
- 删掉、改掉的能找回：每次放行代码之前先给文件夹留底，在同一页点「恢复」。保留 30 天，最多 20 GB。
- 联网、安装、读密码还是会问你。藏在代码里的联网，规则看不出来，页面上写明了。
- 关在文件夹里的程序连不上本软件，也关不掉它。
- 平时自己打开的 Blender 还是照旧问你。

### English
- New: a project folder, on the page of the Blender plugin. Choose a folder and start Blender from there, and the AI can make, change and delete files in it, and run code that cannot be read, without a window.
- Windows holds it, not the reading of code: it cannot change or delete files anywhere else, nor see your desktop, documents, downloads or browser data. A trial before each start has to show that this holds.
- Files that were deleted or changed can be had back: the folder is copied before each call, and the same page restores them. Copies stay for 30 days, up to 20 GB.
- Going online, installs and passwords still ask. The rules cannot see network use that is hidden in code, and the page says so.
- Programs kept in the folder cannot reach this program or end it.
- A Blender that you open in the usual way asks as before.

## 0.7.0

### 中文
- 审批小窗改成大白话：先说要做什么，再说会不会动你的文件、联不联网，标出普通、留意或危险。页面上的提问和完整内容的大窗也一样。
- AI 可以写一句为什么要做这件事。这句单独显示，注明软件没有核对，也不影响危险程度。
- 可以给每个 AI 单独一把 token，调用记录和小窗会写明是谁，不想用了单独移除。
- 新开关「交给对方 AI 审」，默认关，只能在页面上给单独的 token 打开。打开后，新建文件、读文件、打开模型、算光照和渲染不再弹窗；删除、覆盖、安装、启动程序、联网、密码和看不懂的代码还是问你。对方到底审没审，软件看不到。
- 跑代码的工具一律向 AI 标明会改东西，免得对方当成只读的就不审了。
- 修正：在文件名分大小写的文件夹里，已有的文件可能被当成新文件。

### English
- The approval window speaks plain words: what the call does, what becomes of your files, whether it goes online, and whether that is ordinary, worth a look or dangerous. The questions on the page and the large window do the same.
- An AI can say in a sentence what a call is for. It is shown apart, as unchecked, and does not change the level.
- Each AI can have a token of its own. The record and the window then say who is calling, and you can remove one without touching the others.
- A new switch leaves ordinary calls to the reviewer of the AI at the other end. It is off by default and can only be turned on, on the page, for a token of its own. New files, reading files, opening a model, baking and rendering then no longer ask; deleting, overwriting, installs, programs, network, passwords and code that cannot be read still do. The program cannot see whether the other side really reviews.
- Tools that run code are always announced as able to change things, so that the other side does not take them for read-only.
- Fixed: in a folder that tells upper from lower case, a file that was there could be taken for a new one.

## 0.6.0

### 中文
- 左侧多了「插件市场」：能搜，看得到说明、作者、许可证和它要运行的命令，点一下就装。装之前照样先给你看命令。
- 我们试过的插件单独一组，写着怎么试的。新加了 Excel、读网页、时间、Git、文件夹和记事本六个。
- 谁都能放插件：放在自己的 GitHub 仓库里，加上标签 axonport-plugin，就会自动出现在市场里。这些没有人审核过，页面上会写明。
- 有问题的插件会从市场里拿掉。你要是装了它，软件会停掉它并告诉你原因，要不要再开由你决定。

### English
- The bar on the left has a plugin market. You can search it, see what a plugin does, its author, its license and the command it runs, and install it with one click. You still see the command first.
- The plugins that we tried are a group of their own and say how. Six are new: Excel, web pages, time, Git, folders and memory.
- Anyone can add a plugin: keep it in your own GitHub repository with the topic axonport-plugin, and it shows up by itself. Nobody has reviewed these, and the page says so.
- A plugin that does harm is taken out of the market. If you have it, the program stops it and tells you why, and you decide whether to start it again.

## 0.5.0

### 中文
- 软件能自己更新了：有新版会在页面和托盘菜单里提示，点一下就更新并重启。新版启动失败会自动退回旧版，设置和 token 都不变。
- 更新前会核对新版确实是 GitHub 用这个仓库的代码编译的，对不上就不装。
- 从 Git 地址装的插件有新版时会在列表上标出来，加了「全部检查更新」。
- 设置里能填代理，也能让插件从国内镜像下载依赖。
- 页面重新做了：左侧是选项栏，每个插件一行一个开关，点开是它自己的页面。有深色外观，默认跟随系统。
- 审批弹窗改成右下角的小窗，说清哪个插件要做什么，代码收起来，点了才看。它不抢键盘，不会误点。
- 插件正在启动时，AI 的调用会等它启动好，不再直接报错。

### English
- The program updates itself: a new version shows on the page and in the tray menu, and one click installs it and starts again. If the new one does not start, the old one comes back by itself. Settings and tokens stay.
- Before anything is installed, it checks proof that GitHub built the new version from the code of this repository.
- A plugin from a Git address is marked when it has an update, and one button looks at all of them.
- The settings take a proxy, and can let plugins download from mirrors in China.
- The page is new: a bar on the left, one line and one switch for each plugin, and a page of its own behind each line. It has a dark look and follows the system.
- Questions come in a small window at the bottom right that says which plugin wants to do what, with the code one click away. It does not take the keyboard.
- Calls to a plugin that is still starting wait for it instead of failing.
