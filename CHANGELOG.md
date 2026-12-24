# What changed / 更新了什么

The page shows the part of a version in the language of its reader, so write both.
每个版本中英文都写：软件会按界面语言显示对应的那段。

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
