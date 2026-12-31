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

To end most of the questions, choose a project folder on the plugin's page, on Windows or a Mac. In there the AI may make and change files without asking, can only move what it wants to delete to one folder, and saves everything there. Blender first, [other plugins](#other-plugins) after that.

Press "Choose a folder…" and pick one for this project. That is all there is to do. From then on:

- **When an AI needs Blender**, Blender opens in this folder by itself, with the file that you had open last. Only an AI with a valid token can cause that, and the record of calls shows it.
- **To open it yourself**, choose a file on the page and press the button there, or put a shortcut on the desktop.
- **A Blender that you open in the usual way is not held** and still asks. The page says so, and one button moves it into the folder. Blender asks about unsaved work first, and a file that lies elsewhere is copied, never moved.

This does not rest on reading code but on the rights that the system gives. On Windows, that Blender runs under a restricted identity to which only this folder is open; a Mac has a sandbox of its own, with [a few differences](#on-a-mac). Before each start a trial has to show that this holds, or it is not used.

| Held by | What |
| --- | --- |
| The system | It cannot make, change or delete any file outside the folder. A trial before each start finds out whether it can see your desktop, documents, downloads, pictures, videos and what other programs store. The page lists what can be seen, and one button closes it. It cannot start with Windows or put itself into other programs. The same goes for whatever it starts, and for hidden code |
| The rules, which ask you | Going online, installing, reading passwords, writing files that can be run, and tools that you set to ask. Rules only read the text of the code, so **hidden network use goes unseen**. Moving files instead of deleting them is done by AxonPort as well, see below |
| Nobody | It can read files on other drives that everyone on this computer may read, close other programs and read the clipboard. What it saves over, and what was not saved in the open scene, cannot be had back |

**In there the AI cannot delete files, only move them to "To delete".** That is a folder in the project folder, and only you empty it.

| What the AI does | What happens |
| --- | --- |
| Deletes a file or a whole folder in code | It moves to "To delete", in the same place as before, with a number when the name is taken. The AI is told where it went |
| Deletes with a command, such as `del`, `rm` or `git clean` | It does not run, and the AI is told that it may only move |
| Deletes something in "To delete", or moves a file out of the project folder | It does not happen |
| Saves over a file or changes what is in it | **It goes through, and the old contents are gone.** No copies are kept, but for the `.blend1` that Blender itself keeps of the last save. Keep a copy of originals that matter |

This is done by AxonPort and not by the system. The system cannot tell deleting from renaming: without the right to delete, nothing can be renamed or saved over either, and Blender does both each time it saves. So AxonPort takes the place of the functions that delete, in Python and in Node.js. That covers code in Blender and plugins such as Filesystem and Excel. What still gets through:

- plugins and programs in other languages that delete by themselves, such as Git when it changes branches. The page says so when a plugin is one of them;
- code that is out to get round it, and commands that hide what they do;
- a Blender that you opened in the usual way and that is not held. It asks you before it deletes, as always.

Versions up to 0.10.1 copied what was in the folder. Nothing is copied any more. The old copies stay until you clear them: the page says how much they take.

**Why it can see the desktop on some computers.** Usually only you can look into such folders. One that was shared, moved, or changed by another program may be open to every user of the computer, and a held program counts as one. "Close them to it" adds one entry to the permissions of these folders that is only about held programs, and changes nothing else. It takes a while when there is a lot in them. "Open them again" takes the entry away, and so does ending the project folder of the last plugin.

- This Blender uses a copy of your settings and add-ons. Settings changed in it are gone when it closes.
- It cannot save elsewhere: "Save as" to the desktop fails.
- Administrator rights are not needed. On Windows any local NTFS drive will do, and the folder gets one more entry in its permissions, which "Stop using it" takes away again.
- Files that you did not make, such as those of an administrator, cannot be opened to it. The page lists them; make a copy of your own.

### Other plugins

Choose a folder on the plugin's page, or the same one as Blender's. Here it is the plugin's own program that is held. This program starts it, so there is nothing else to do, and one that cannot be held is not started.

| Plugin | Can it be held |
| --- | --- |
| Filesystem, Git, Excel, Memory, Time | Yes, and it works in there without asking. Each was tried on real Windows and on real Macs |
| Fetch | Yes, but it still asks about each address, because the system does not hold the network |
| Other people's plugins | Any that this program starts. They still ask about what they want to ask, until you tick "It need not ask me in there" |
| OpenChatCut, App Sandbox | No. You open those programs yourself |
| Telegram | No. It runs in a folder of its own, where its sign-in is too |
| Premiere Pro, After Effects | No. They talk to the Adobe programs through the temporary folder of the system, which would be cut off |

- A plugin with a "folder" setting, such as Git, uses the project folder while it is held.
- What it uses (Python, packages) is downloaded once more into a folder under `C:\ProgramData\axonport-…` (on a Mac, `~/Library/Application Support/axonport-rooms`) that only you and it can open. "Stop using it" removes that.
- **Nobody holds the network.** A held plugin can go online, and direct other programs that are open on this computer.
- On Windows, programs that it needs, such as Node.js, have to be installed for all users. The page says when one is out of reach. uv needs nothing: it gets a copy.
- On Windows, a few plugins for Node.js split themselves into programs that talk with each other (`fork`). That step fails with "EPERM" in the folder, because Windows does not allow it.

### On a Mac

It is used in the same way. What holds the plugin is the sandbox that macOS comes with. It needs no administrator and changes nothing on the folder. The differences:

- **It sees less.** Nothing in your home folder can be read (desktop, documents, downloads, pictures, other projects), and no external drive. It can read installed apps and the files of the system.
- **It cannot have others do it.** It cannot direct Finder or Terminal, open other apps, start things at login or end your programs.
- **Blender is looked for in Applications**, or you choose it once on the page. Blender 5 comes for Apple silicon only.
- The sandbox is started with `sandbox-exec`. Apple calls that command deprecated, but every macOS has it. Should it go or stop holding one day, the trial before each start fails and the page says why; nothing is let out quietly.
- A program that it needs may lie in your own folders, such as Node.js from nvm or fnm: it can read the folder of that one program and not change it. The page says when one is out of reach; the same program from Homebrew works then.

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
