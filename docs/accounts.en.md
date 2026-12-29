# Plugins that need a sign-in or a key

[中文](accounts.md) · [Back to the front page](../README.en.md)

These plugins use accounts of yours, so each needs one thing first: a key, or a sign-in. A key goes into the settings of the plugin and stays on this computer.

All of them start or connect to an MCP server that somebody else made. Their code is not in AxonPort, and Google, Microsoft and the others have nothing to do with it. Mail, files and messages that the AI looks at go to the AI that you use.

| Plugin | Who makes it | What it needs first |
| --- | --- | --- |
| [Google Workspace](#google-workspace) | Taylor Wilsdon | A Google client of your own, then a sign-in |
| [Google Maps](#google-maps) | Google | A key; there is a free one |
| [GitHub](#github) | GitHub | An access token |
| [Notion](#notion) | Notion | An integration secret |
| [Figma](#figma) | GLips | An access token |
| [Microsoft 365](#microsoft-365) | Softeria | A sign-in |
| [Slack](#slack) | Dmitrii Korotovskii | A user token |
| [Feishu or Lark](#feishu-or-lark) | Lark | An app of your own |

Chrome DevTools, Playwright and Photoshop need none of this, only Chrome or Photoshop on the computer.

Google Workspace needs [uv](https://docs.astral.sh/uv/). Google Maps and GitHub need nothing installed. The others need [Node.js](https://nodejs.org) 24 or newer. The page of the plugin says what is missing.

## Google Workspace

Gmail, Calendar, Drive, Docs, Sheets, Slides, Forms, Tasks and Contacts are all in this one plugin. It starts [google_workspace_mcp](https://github.com/taylorwilsdon/google_workspace_mcp).

Google does not let a program into your account just like that: you first make a “client” of your own in Google Cloud. It is free, and done once:

1. Sign your browser in to the Google account that you want to use, and no other, and open [Google's page for personal mode](https://console.cloud.google.com/auth/overview/personal?apis=ws,wsmcp,tasksmcp&clientType=desktop&isAgent=true).
2. Make a new project. Leave the type at “Desktop app” and the box for an AI-powered agent ticked, read Google's terms, and go on.
3. Copy the client ID and the secret when they appear. The secret is shown only this once.
4. Install Google Workspace from the market in AxonPort, and fill in the client ID, the secret and your Google address.
5. Ask the AI what is in your calendar today. The browser opens Google's sign-in; once you have allowed it, let the AI try again.

A client in personal mode works only for the account that made it. With an older project that is still in “Testing”, Google asks you to sign in again [every 7 days](https://support.google.com/cloud/answer/15549945).

If something says that an API is not enabled, open the link that it gives and enable it in the same project. With an account from work or school, the administrator may not allow a client.

- **To give it less:** take out what you do not need under “Which apps”. There are fewer tools then, and the sign-in asks for less.
- **To let it only look:** put `true` under “Only look”.
- **When you are done with it:** remove it from the [third-party connections of your Google account](https://myaccount.google.com/connections).

After a change to “Which apps” or “Only look” you may have to sign in once more. The sign-in is kept in the data folder of AxonPort and is not encrypted, so give that folder to nobody.

## Google Maps

Finds places, routes and the weather, through [Google's own service](https://developers.google.com/maps/ai/grounding-lite).

- **A free demo key:** one click on [Google's page](https://developers.google.com/maps/demo-key), without a card. It gives 100 calls a day for each service, and then waits for the next day. Only for personal accounts.
- **A full key:** turn on billing and Maps Experience agent tools in Google Cloud. The first 10,000 calls of a month are free (5,000 for places along a route), then 1,000 cost 7 to 14 US dollars.

Google asks two things: say that a result comes from Google Maps wherever you use it, and do not give results to an AI that trains on them.

## GitHub

Connects to [GitHub's own service](https://github.com/github/github-mcp-server).

Make a fine-grained token on [GitHub's page for tokens](https://github.com/settings/personal-access-tokens/new), only for the repositories that it needs. For looking, Read-only on Contents, Issues and Pull requests is enough.

## Notion

Starts [Notion's own notion-mcp-server](https://github.com/makenotion/notion-mcp-server). Notion now recommends its online version, which signs in on the web and which AxonPort cannot connect to yet. This one works, but Notion says that it may end some day.

1. Make an internal integration on [Notion's page for integrations](https://www.notion.so/profile/integrations) and copy the secret, which starts with `ntn_`. If the AI is only to look, tick nothing but reading content.
2. On the Access tab of the integration, choose the pages that it may use. It sees no others.

## Figma

Starts [Figma-Context-MCP](https://github.com/GLips/Figma-Context-MCP), with its usage statistics off.

Make an access token as [Figma describes](https://help.figma.com/hc/en-us/articles/8085703771159-Manage-personal-access-tokens); reading file content is enough. Then choose a folder for pictures. To use it, give the AI a link to the design.

## Microsoft 365

Outlook mail and calendar, OneDrive, Excel, OneNote, To Do and contacts. Starts [ms-365-mcp-server](https://github.com/softeria/ms-365-mcp-server).

It needs no key. Ask the AI to sign in to Microsoft: it gives you an address and a code, which you enter in the browser yourself, where you also see what it asks for. The app that asks is registered by Softeria; the sign-in stays on your computer. With an account from work or school, an administrator may have to agree.

## Slack

Starts [slack-mcp-server](https://github.com/korotovsky/slack-mcp-server).

1. Make an app at [api.slack.com/apps](https://api.slack.com/apps).
2. Under “OAuth & Permissions”, add the “User Token Scopes” that [its guide](https://github.com/korotovsky/slack-mcp-server/blob/master/docs/01-authentication-setup.md) lists.
3. Install it to your workspace and copy the token, which starts with `xoxp-`.

In a workspace of a company, an administrator may have to agree.

## Feishu or Lark

Starts [lark-openapi-mcp by Lark](https://github.com/larksuite/lark-openapi-mcp), which is still a beta.

1. Make a custom app on the [Lark open platform](https://open.larksuite.com/) (or [Feishu's](https://open.feishu.cn/)) and copy the App ID and App Secret.
2. Give it the rights that it needs (messages, Base, documents, calendar, tasks) and release it.
3. Add the app to the chats that it is to use, and share documents and Base tables with it.

It works as this app and not as you. So it sees only what is shared with the app, and messages come from the app. For Lark, set the address in the settings to `https://open.larksuite.com`.

## Good to know

- Tools that look pass. Sending, changing, deleting and sharing ask you first. You can change that on the page of the plugin.
- Web pages, mail and messages can hide instructions meant for the AI, to make it do something else. When you do not understand what a window asks, refuse.
- So far we have only tried whether they start and list their tools, not with real accounts. Google Maps and GitHub are online services, which update by themselves.
