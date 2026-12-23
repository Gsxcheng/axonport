# What changed / 更新了什么

The page shows the part of a version in the language of its reader, so write both.
每个版本中英文都写：软件会按界面语言显示对应的那段。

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
