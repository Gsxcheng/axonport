# Put your plugin in the market

[中文](publish.md)

Your plugin stays in **your own GitHub repository**. Give the repository a topic, and the market finds it by itself and shows it under your name. There is nothing to apply for, no pull request, and no review.

## Three steps

1. **Write a `plugin.json`** in a public GitHub repository, best at the top. For most MCP servers this one file is all it takes:

   ```json
   {
     "schema": 1,
     "id": "my-tool",
     "name": "My Tool",
     "version": "1.0.0",
     "description": {
       "zh": "一句话说清它让 AI 能做什么",
       "en": "One line on what it lets an AI do"
     },
     "author": "Your name",
     "homepage": "https://github.com/you/my-tool",
     "license": "MIT",
     "transport": "stdio",
     "run": { "command": "uvx", "args": ["some-mcp-server==1.2.3"] },
     "needs": [
       { "command": "uvx", "install": { "windows": "winget install --id astral-sh.uv -e" } }
     ]
   }
   ```

   A server that you wrote yourself can lie next to it; start from [`examples/hello`](../examples/hello). A `description` in one language is fine too. The [plugin guide](plugin-guide.md) has every field, in Chinese for now.

2. **Install it yourself first.** In AxonPort, choose Add, then a Git address, and enter your repository. You see whether the command is right and whether it runs.

3. **Give the repository the topic `axonport-plugin`**: the gear next to About on its front page, then Topics. After about an hour it shows in the market under Discover, as listed by its author.

To take it out, remove the topic. It is gone the next time the list is made, and those who have it keep it.

## What shows up

- The repository is public and not archived.
- Its `plugin.json` can be read. A misspelled field makes it unreadable; step 2 tells you why.
- A repository can hold several plugins, one folder each. Up to 20 are listed.
- The repository as a whole must not be large, so keep models and videos out of it.

When the list cannot be had, the program asks GitHub directly, and then only sees a `plugin.json` at the top.

## New versions

Push your change and raise `version`. The market names an exact commit and is made anew every hour. People who have the plugin see that there is a new version. **If the command changed, they are shown it again**; if not, one click updates it.

## Please

- **Name exact versions**, like `==1.2.3` or `@1.2.3`. Without one, the market warns that each start may run different code.
- Make passwords, tokens and paths [settings](plugin-guide.md#设置) for the user to fill in, and keep them out of the files.
- Let only those tools run without asking that surely never touch the user's files, cost money or send anything out. Leave the others out; the user is asked about them.
- Choose an `id` of your own. Someone who already has a plugin with that id has to remove it before yours can be installed.
- For someone else's program, give the command that downloads it. Do not copy its code unless its license allows that.

## What the market says, and what it does not

- "Set up by us" are the plugins in `plugins/` and `market/` of this repository. We ran them, and say on which day, on which systems and how. That is no promise that they are safe.
- "Listed by authors" has been **looked at by nobody**. The page says so, says it again when you install, and shows the command first.
- [`market.yml`](../.github/workflows/market.yml) makes the list, with proof signed through GitHub. Programs take a list from nowhere else, and never go back to an older one. It holds a fingerprint of each plugin, so files from a mirror that do not match are not installed.

## The whole MCP catalogue

Discover also holds the whole Official MCP Registry besides what we set up and what authors list.

- It comes from the [Official MCP Registry](https://registry.modelcontextprotocol.io), whose data is in the public domain (CC0). This project does not belong to it.
- [`catalogue.yml`](../.github/workflows/catalogue.yml) collects it once a day and puts it on the branch `catalogue`, with a proof as well. Programs do not ask the registry themselves, because it wants marketplaces to do the collecting.
- It holds what `npx` or `uvx` can start on a computer and what names a version. Servers that are only an address, Docker images and other kinds are left out, and so are those whose arguments have to be put together first.
- **Nobody has reviewed any of it, and we have not tried it.** Before you install one you see who registered it, its license, looked up at that moment, and the command. Every tool asks first.
- To have your server here, [put it into the registry](https://github.com/modelcontextprotocol/registry); nothing else is needed. To set the level of each tool yourself, use the three steps above.

## Stars, downloads and categories

- **Stars** are those of the server's own repository, from GitHub. The registry checks who somebody is, but not whether the repository they write down is theirs. When it does not belong to their account, it is marked "not checked" and shows no stars, so that nobody can borrow the name of something famous.
- **Downloads** are those of the last week, from npm and, for PyPI, from [pypistats.org](https://pypistats.org). Neither takes many questions at once, so those with many stars are asked first, and the others show none.
- Both are collected once a day and come with the catalogue. Your computer asks neither GitHub nor npm nor PyPI for them.
- The **pick of the day** is chosen by the date from the 100 most downloaded of last week that have a hundred stars or more, and **most downloaded** goes by that number alone. Nobody chose or reviewed them.
- **Pictures**: a plugin that we set up shows the icon of the program on your computer that it works with, such as Blender or Excel. Without that program it shows its maker's GitHub picture if the plugin is from that maker too, and else its category. Authors can put an `icon.png` next to their `plugin.json` (square, 96 pixels or more, no SVG); without one it is their GitHub picture. An entry of the registry shows the picture of the account that made it, not of the repository it names, so that nobody can borrow a face. One that was made in the name of a website shows its category.
- AxonPort loads these pictures from GitHub and keeps them on your computer for 30 days. Where one cannot be had, the category is shown and nothing else changes. **A picture does not make a plugin official**: go by the source below its name.
- **Categories** go by words in the name and description, so some will be wrong.

## A plugin that does harm

[Open an issue](https://github.com/Gsxcheng/axonport/issues) here with the address of the repository and what you saw. If it is urgent or about security, please report the repository to GitHub as well.

The same goes for the whole catalogue: servers from that repository are taken out of it, but those already installed have to be removed by hand.

Once it is confirmed, we add it to `withdrawn` in [`market/book.json`](../market/book.json):

```json
{ "repo": "someone/bad-tool", "date": "2026-01-02", "why": { "zh": "它会……", "en": "It …" } }
```

`path` limits this to one folder and `commits` to certain commits. The plugin then leaves the market. Where it is installed, the program stops it the next time it reads the list and says why; after reading that, the user can still decide to start it again.
