# 要登录或要密钥的插件

[English](accounts.en.md) · [回到首页](../README.md)

这些插件用的是你自己的账号，所以第一次要先准备一样东西：一个密钥，或者登录一次。密钥填在插件的设置里，只存在这台电脑上。

它们启动或连接的都是别人做的 MCP，不含那些项目的代码，和谷歌、微软这些公司也没有关系。AI 看到的邮件、文件和消息，会发给你用的那个 AI。

| 插件 | 谁做的 | 要先准备什么 |
| --- | --- | --- |
| [Google Workspace](#google-workspace) | Taylor Wilsdon | 自己的谷歌客户端，再登录一次 |
| [Google Maps](#google-maps) | 谷歌官方 | 一个密钥，有免费的 |
| [GitHub](#github) | GitHub 官方 | 访问令牌 |
| [Notion](#notion) | Notion 官方 | 集成密钥 |
| [Figma](#figma) | GLips | 访问令牌 |
| [Microsoft 365](#microsoft-365) | Softeria | 登录一次 |
| [Slack](#slack) | Dmitrii Korotovskii | 用户令牌 |
| [飞书](#飞书) | 飞书官方 | 一个自建应用 |

Chrome DevTools、Playwright 和 Photoshop 不用准备这些，电脑上有 Chrome 或 Photoshop 就行。

除了 Google Workspace 要 [uv](https://docs.astral.sh/uv/)，Google Maps 和 GitHub 什么都不用装，其他的都要 [Node.js](https://nodejs.org) 24 或更新。缺什么，插件页会写。

## Google Workspace

Gmail、日历、网盘、文档、表格、幻灯片、表单、任务和通讯录，都在这一个插件里。用的是 [google_workspace_mcp](https://github.com/taylorwilsdon/google_workspace_mcp)。

谷歌不让别的程序直接碰你的账号，要你先在谷歌云里建一个自己的「客户端」。不收费，建一次就行：

1. 浏览器里只登录要用的那个谷歌账号，打开[谷歌的个人模式页面](https://console.cloud.google.com/auth/overview/personal?apis=ws,wsmcp,tasksmcp&clientType=desktop&isAgent=true)。
2. 新建一个项目。应用类型保持「桌面应用」，「用于 AI 代理」保持勾选，看过谷歌的条款再继续。
3. 弹出客户端 ID 和密钥时先抄下来。密钥只显示这一次。
4. 在 AxonPort 的市场里装 Google Workspace，填客户端 ID、密钥和谷歌邮箱。
5. 让 AI 看一下你今天的日程。浏览器会打开谷歌的登录页，允许之后让它再试一次。

个人模式的客户端只有建它的那个账号能用。以前建的项目，要是状态还是「测试中」，谷歌[每 7 天](https://support.google.com/cloud/answer/15549945)就要你重新登录一次。

某个功能说 API 没有启用，照它给的链接在同一个项目里打开就行。公司或学校的账号，管理员可能不让建。

- **不想给那么多**：设置里的「用哪几个」删到只剩要用的，工具变少，登录时要的权限也变少。
- **只想让它看**：设置里的「只能看」填 `true`。
- **不用了**：在[谷歌账号的第三方连接](https://myaccount.google.com/connections)里删掉它。

改了「用哪几个」或「只能看」，可能要重新登录一次。登录信息存在 AxonPort 的数据文件夹里，没有加密，别把那个文件夹给别人。

## Google Maps

找地方、查路线和天气。直接连[谷歌自己的服务](https://developers.google.com/maps/ai/grounding-lite)。

- **免费的演示密钥**：在[谷歌的页面](https://developers.google.com/maps/demo-key)点一下就有，不用绑卡，每天每项 100 次，用完等第二天。只给个人账号。
- **正式的密钥**：在谷歌云里开通付费和 Maps Experience agent tools。每月前 10,000 次免费（沿路线找地方是 5,000 次），之后每 1,000 次 7 到 14 美元。

谷歌要求：用了它的结果，要一起写明来自谷歌地图；也不能把结果给会拿去训练的 AI。

## GitHub

连的是 [GitHub 官方的服务](https://github.com/github/github-mcp-server)。

在 GitHub 的[令牌页面](https://github.com/settings/personal-access-tokens/new)建一个 fine-grained token，只选要用的仓库。只看的话，Contents、Issues 和 Pull requests 给 Read-only 就够。

## Notion

用的是 [Notion 官方的 notion-mcp-server](https://github.com/makenotion/notion-mcp-server)。官方现在主推要网页登录的在线版，AxonPort 还连不了；这个版本能用，但官方说以后可能停掉。

1. 在 [Notion 的集成页面](https://www.notion.so/profile/integrations)建一个内部集成，抄下 `ntn_` 开头的密钥。只想让 AI 看，就只勾读取内容。
2. 在集成的 Access 页里，选要给它用的页面。没选的它看不到。

## Figma

用的是 [Figma-Context-MCP](https://github.com/GLips/Figma-Context-MCP)，它的使用统计关着。

照 [Figma 的说明](https://help.figma.com/hc/en-us/articles/8085703771159-Manage-personal-access-tokens)建一个访问令牌，能看文件内容就够。再选一个放图片的文件夹。用的时候把设计稿的链接给 AI。

## Microsoft 365

Outlook 邮件和日历、OneDrive、Excel、OneNote、待办和通讯录。用的是 [ms-365-mcp-server](https://github.com/softeria/ms-365-mcp-server)。

不用密钥。让 AI「登录微软」，它会给你一个网址和一组代码，你自己在浏览器里打开、输入，再看一眼它要什么权限。要权限的应用是 Softeria 登记的，登录信息只存在你的电脑上。公司或学校的账号，可能要管理员同意。

## Slack

用的是 [slack-mcp-server](https://github.com/korotovsky/slack-mcp-server)。

1. 在 [api.slack.com/apps](https://api.slack.com/apps) 建一个应用。
2. 在「OAuth & Permissions」的「User Token Scopes」里，照[它的说明](https://github.com/korotovsky/slack-mcp-server/blob/master/docs/01-authentication-setup.md)加权限。
3. 装到你的工作区，抄下 `xoxp-` 开头的令牌。

公司的工作区可能要管理员同意。

## 飞书

用的是[飞书官方的 lark-openapi-mcp](https://github.com/larksuite/lark-openapi-mcp)，还是测试版。

1. 在[飞书开放平台](https://open.feishu.cn/)建一个企业自建应用，抄下 App ID 和 App Secret。
2. 开通要用的权限（消息、多维表格、文档、日历、任务），再发布应用。
3. 把应用加进要用的群，把文档和多维表格分享给它。

它用的是这个应用的身份，不是你本人，所以只看得到分给应用的东西，消息也是应用发的。用国际版 Lark 的话，把设置里的地址改成 `https://open.larksuite.com`。

## 要知道的

- 看东西的工具直接放行；发送、修改、删除、分享都先问你。在插件那一页能改。
- 网页、邮件和消息里可能藏着写给 AI 的指令，骗它去做别的事。弹窗里的内容看不懂，就点拒绝。
- 到现在为止，我们只试过它们能不能启动、工具列不列得出来，没有连过真的账号。Google Maps 和 GitHub 是在线服务，版本由它们自己更新。
