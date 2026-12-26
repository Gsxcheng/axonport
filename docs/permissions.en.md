# Permissions and the project folder

[中文](permissions.md) · [Front page](../README.en.md)

- [Four levels](#four-levels)
- [Auto](#auto)
- [Project folder](#project-folder)
- [Leaving it to the other side](#leaving-it-to-the-other-side)
- [What this does not stop](#what-this-does-not-stop)

## Four levels

Under "Permissions", or on a plugin's own page, every tool has one of four levels:

| Level | What happens |
| --- | --- |
| Allow | It runs at once |
| Auto | Fixed rules read the code first. Ordinary modelling runs, everything else asks you, see below |
| Ask | A small window at the bottom right says in everyday words what is about to happen, what becomes of your files and whether it goes online. The full arguments are one click away. Allow once, always allow, or refuse. No answer within 2 minutes means no |
| Off | The AI can neither see nor use it |

The window never takes the keyboard, so typing in another program cannot answer it. Several calls at once stand in line in one window.

- Plugins come with levels. A tool that neither the plugin nor you said anything about is always asked about, also one that is added later.
- Some tools are allowed for ordinary use only. Blender's `look` shows the scene at once, but asks before it opens a picture from your disk.
- With the Blender plugin, reading the state and the scene and searching for assets are allowed; running code is on auto; importing assets and AI generation, which may cost money and upload files, ask.
- The levels can only be changed on this computer's page, never through MCP.
- "Calls" lists the last 200: when, which tool, with what, which AI, who let it through, and what came of it. The full record is `logs/calls.jsonl` in the data folder and stays on this computer.

## Auto

For tools that run Python code. There is nothing to set up, no model is called, and the code is sent nowhere. Before each call, fixed rules read the code:

- **Ordinary modelling runs at once**: objects, materials, lights, cameras, and Blender operators and modules that the rules know. That includes deleting objects in the scene, so keep a copy of files that matter.
- **Everything else opens a window**, in words for people who do not read code: what it does, what becomes of your files, whether it goes online, and whether that is ordinary, worth a look or dangerous. All of that comes from the rules. The reason that the AI gives is shown apart, as unchecked. What the rules cannot judge counts as dangerous, and the window says so.

"Always allow" remembers **that kind of action**, not the whole tool: making new files in one folder, reaching one site, using one module. The window says what would be remembered.

- Code that does several kinds of things only runs at once when each of them is remembered.
- **These are asked about every time**: deleting or overwriting files that exist, starting programs, installing, reading passwords or environment variables, code put together at run time, and files whose place cannot be told.
- "New files in a folder" covers new files and those the AI wrote itself. Overwriting one that was there before, or that someone else changed, still asks.
- What was remembered is listed under "Permissions" and can be taken back there.

## Project folder

> In 0.8 this is for Blender only, and you open Blender from the page yourself. Opening by itself, and other plugins, come with the next version.

To end most of the questions, choose a project folder on the plugin's page (Windows only). In there the AI may make, change and delete files without asking, and what it saves goes there. Blender first, [other plugins](#other-plugins) after that.

Press "Choose a folder…" and pick one for this project. That is all there is to do. From then on:

- **When an AI needs Blender**, Blender opens in this folder by itself, with the file that you had open last. Only an AI with a valid token can cause that, and the record of calls shows it.
- **To open it yourself**, choose a file on the page and press the button there, or put a shortcut on the desktop.
- **A Blender that you open in the usual way is not held** and still asks. The page says so, and one button moves it into the folder. Blender asks about unsaved work first, and a file that lies elsewhere is copied, never moved.

This does not rest on reading code. That Blender runs under a restricted Windows identity to which only this folder is open. Before each start a trial has to show that this holds, or it is not used.

| Held by | What |
| --- | --- |
| Windows | It cannot make, change or delete any file outside the folder. Your desktop, documents, downloads and browser data are usually out of sight too; a trial before each start finds out, and the page lists what can be seen. It cannot start with Windows or put itself into other programs. The same goes for whatever it starts, and for hidden code |
| The rules, which ask you | Going online, installing, reading passwords, writing files that can be run, and tools that you set to ask. Rules only read the text of the code, so **hidden network use goes unseen** |
| Nobody | It can read files on other drives that everyone on this computer may read, close other programs and read the clipboard. What was not saved in the open scene cannot be had back |

**Files that were changed or deleted can be had back.** Before each call the program looks at the folder and copies what changed to a place that the AI cannot reach. "Restore" on the same page brings it back. Copies are kept for 30 days, up to 20 GB in all; files over 4 GB are not copied, and the page says how many. Of several changes between two calls, only the state before the call is kept.

- This Blender uses a copy of your settings and add-ons. Settings changed in it are gone when it closes.
- It cannot save elsewhere: "Save as" to the desktop fails.
- Any local NTFS drive will do, and administrator rights are not needed. The folder gets one more entry in its permissions, which "Stop using it" takes away again.
- Files that you did not make, such as those of an administrator, cannot be opened to it. The page lists them; make a copy of your own.

### Other plugins

Choose a folder on the plugin's page, or the same one as Blender's. Here it is the plugin's own program that is held. This program starts it, so there is nothing else to do, and one that cannot be held is not started.

| Plugin | Can it be held |
| --- | --- |
| Filesystem, Git, Excel, Memory, Time | Yes, and it works in there without asking. Each was tried on real Windows, on C: and on a second drive |
| Fetch | Yes, but it still asks about each address, because Windows does not hold the network |
| Other people's plugins | Any that this program starts. They still ask about what they want to ask, until you tick "It need not ask me in there" |
| OpenChatCut, App Sandbox | No. You open those programs yourself |
| Telegram | No. It runs in a folder of its own, where its sign-in is too |

- A plugin with a "folder" setting, such as Git, uses the project folder while it is held.
- What it uses (Python, packages) is downloaded once more into a folder under `C:\ProgramData\axonport-…` that only you and it can open. "Stop using it" removes that.
- **Nobody holds the network.** A held plugin can go online, and direct other programs that are open on this computer.
- Programs that it needs, such as Node.js, have to be installed for all users. The page says when one is out of reach. uv needs nothing: it gets a copy.
- A held plugin written for Node.js cannot start another program and read what it prints. Windows does not allow it, and the plugin reports "EPERM".

## Leaving it to the other side

Some AI programs review tool calls themselves, such as auto mode in Claude Code and "Approve for me" in Codex. If you trust that, AxonPort can ask less. It calls no model and needs no API key for this.

1. On the plugin's page, give that AI a token of its own and paste it there.
2. Tick "Its own side reviews" in its row. It is off by default and can only be ticked on this page.

With that token, new files, reading files, opening a model, baking and rendering run without a window and are kept in the record. Deleting or overwriting, installs, programs, network, credentials, unknown features and code that cannot be read still ask.

- **AxonPort cannot see whether the other side really reviews.**
- **A token is all that tells callers apart.** Behind a gateway such as Cloudflare's MCP portal, it goes for everyone there.
- Tools that run code are always announced as destructive and open to the network, whatever their server says, because the other side may decide by that.

## What this does not stop

**The rules can be got round.** They read the text of Python code, and code can hide what it does. They save you clicks; they are not a security boundary. What really holds files is the [project folder](#project-folder).

- **Code that you allow has all the rights of your account**: files, programs, network, and this program's own settings. If you cannot tell what it does, refuse.
- Only calls that come through this program's port are seen. Other adapters, and programs that talk to Blender's port directly, are not.
- To keep the network out as well, run Blender in a virtual machine.
