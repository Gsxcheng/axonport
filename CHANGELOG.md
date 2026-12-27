# What changed / 更新了什么

The page shows the part of a version in the language of its reader, so write both.
每个版本中英文都写：软件会按界面语言显示对应的那段。

## Next / 下一版

### 中文
- 市场里能搜整个官方 MCP 目录了：近三万个能在电脑上跑的现成 MCP，看过登记的人、许可证和命令，确认了才装。没有人审核过它们，每个工具默认先问你。有新版会提示。
- 插件分成三页：「发现」有今日推荐、下载排行、分类、来源和排序，每张卡片写着来源仓库、星数和上周下载量；「已安装」能一键全部更新，停用和移除就在那一行；「内置」是软件自带的插件和可以关掉的功能。
- 「发现」底下直接填 npm 包名、GitHub 仓库或一条命令就能装。
- 改了一处：插件的环境变量没填的，不再传一个空值，当作没有。
- 有 Mac 版了，苹果芯片和 Intel 的都行，macOS 13 以上。菜单栏图标、管理页面、说人话的弹窗、开机启动、点一下就更新，和 Windows 上一样。没有花钱买苹果的签名，第一次打开要多点一下，步骤写在说明里。
- Mac 上也能把插件关进项目文件夹，包括 Blender：由 macOS 自带的沙箱管住，不用管理员权限。
- 项目文件夹选一次就不用再管：AI 要用 Blender 而它没开着时，软件自己在文件夹里打开它，并带上你上次打开的文件。「调用记录」里能看到。
- 市场里多了 Premiere Pro 和 After Effects，启动的是别人做的开源 MCP。看项目直接放行，改动、导出、存盘先问你。
- 免安装的 Blender 也找得到：见过一次就记住；找不到时在页面上选一次位置。
- 能放一个快捷方式到桌面，双击打开的就是关在文件夹里的 Blender。
- 你自己打开的 Blender，页面会写明它没被关住，点一下能搬进项目文件夹：没保存的话 Blender 会先问你；文件在别处就复制一份进来，原来的不动。
- 别的插件也能关进项目文件夹，一个插件一个，或者几个用同一个：文件夹、Git、Excel、记事本、时间在里面做事不再弹窗；读网页能关，但每个网址还是问你。选一次就行，关不住就不启动。
- 关不了的会写明原因：OpenChatCut 和 App Sandbox 是你自己打开的软件，Telegram 要在自己的文件夹里运行。
- 修正：第二块硬盘（比如 D 盘）上的文件夹选不了，报「Access is denied」。仍然不需要管理员权限。真用不了的文件夹，页面会用大白话写明原因和该选哪种。
- 修正：Blender 开着时，打开那一行会消失。现在一直在，并写明为什么这会儿不能点。
- 修正：关在文件夹里的 Python 建不了临时文件夹，用到它的脚本会报「Permission denied」。
- 修正：用 npx 的插件，参数里有空格（比如文件夹名）就启动不了。
- 修正：从文件夹里打开 Blender 的那一瞬间，AI 的调用会报「没有在运行」。现在会等它。
- 关在项目文件夹里的程序要是看得到你的桌面、文档这类文件夹，页面会列出来，点「别让它看」就挡住，你自己和别的软件照旧。「谁在管住它」那段话现在只写试出来的结果。
- 修正：Windows 上，关在文件夹里的 Node.js 插件开别的程序会报「EPERM」。
- 修正：Windows 的任务栏还没出来时启动（比如刚开机），托盘图标可能没有菜单，软件退不出，也换不上新版。
- 关在文件夹里的 Blender 多了一个给显卡驱动存东西的文件夹，新一些的 NVIDIA 驱动可能要用它；少了它，每次打开后头一次 EEVEE 渲染都会慢。
- 修正：插件那一页的提示被挤到右边。

### English
- The market searches the whole Official MCP Registry: nearly thirty thousand servers that run on a computer. You see who registered one, its license and the command before it is installed. Nobody has reviewed them, and every tool asks first. New versions are pointed out.
- Plugins have three pages now. Discover has a pick of the day, the most downloaded, categories, sources and sorting, and each card names the repository, its stars and last week's downloads. Installed updates everything with one click and has the buttons to turn off and remove in each row. Built in holds the plugins that come with the program and the features you can switch off.
- At the bottom of Discover, the name of an npm package, a GitHub repository or a whole command is enough to install.
- Changed: an environment variable of a plugin that you leave empty is no longer passed on as an empty value, but not at all.
- There is a version for the Mac, for Apple silicon and Intel, from macOS 13. The icon in the menu bar, the page, the window that asks in plain words, starting at login and updating with one click are the same as on Windows. It has no paid signature from Apple, so the first opening takes one more step; the guide shows it.
- Plugins can be kept in a project folder on a Mac as well, Blender among them: the sandbox of macOS holds them, without an administrator.
- Choose the project folder once, and that is all: when an AI needs Blender and none is open, it opens in the folder by itself, with the file that you had open last. The record of calls shows it.
- The market has Premiere Pro and After Effects, which start open source servers by other people. Looking at a project passes; changes, exports and saving ask first.
- A portable Blender is found too. It is remembered once it has been seen, and you can point to it on the page.
- A shortcut on the desktop opens the Blender that is kept in the folder.
- The page says when the Blender that you opened yourself is not held, and one button moves it into the project folder. Blender asks about unsaved work first; a file that lies elsewhere is copied, and the original stays as it is.
- Other plugins can be kept in a project folder as well, each in its own or several in the same: files, Git, Excel, notes and time work in it without a window; fetch can be kept too, but still asks about each address. You choose the folder once, and a plugin that cannot be held is not started.
- The page says why some cannot: OpenChatCut and App Sandbox are programs that you open yourself, and Telegram runs in a folder of its own.
- Fixed: folders on a second drive, such as D:, were refused with “Access is denied”. Administrator rights are still not needed. Where a folder cannot be used, the page says why and what to choose instead.
- Fixed: the row that opens Blender vanished while Blender was open. It stays now and says why it cannot be used at the moment.
- Fixed: Python in the folder could not make temporary folders, so scripts that need one failed with “Permission denied”.
- Fixed: plugins that use npx did not start when an argument had a space in it, such as the name of a folder.
- Fixed: calls that came at the very moment in which Blender opened in the folder were told that it was not running. They wait now.
- When a program that is kept in a project folder can see folders such as your desktop or documents, the page lists them, and one button closes them to it. For you and all other programs nothing changes. "What holds it" now only says what the trial has shown.
- Fixed: on Windows, plugins for Node.js that are kept in a folder could not start other programs and failed with “EPERM”.
- Fixed: when the program started before the taskbar was there, as right after signing in, its icon could be without a menu, and the program could neither quit nor update itself.
- Blender in the folder has one more place in which graphics drivers can keep things. Newer NVIDIA drivers may need it; without it, the first EEVEE render after each start is slow.
- Fixed: hints on the page of a plugin were pushed to the right.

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
