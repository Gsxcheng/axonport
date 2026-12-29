# Using another computer of yours

Hand renders, code and command-line work to another computer of yours, and use its power. The AI stays connected to the computer you sit at (the **main computer** below); the work runs on the other one (the **helper**). Windows, Mac and Linux pair with each other in any way.

## Pairing, once

1. Install AxonPort on the **helper** too. Open "Other computer" on the left of its page, switch on "Let another computer use this one", choose a folder only for this work, and press "Show a pairing code".
   The first time, Windows asks whether AxonPort may use the network: choose private networks. A Mac asks whether it may find devices on the local network: allow it.
2. On the **main computer**, open the same page. Under "Pair a new one", enter the helper's address (its page shows it) and the six-digit code, and choose the project folder on this computer: files go from it and results come back to it. Press "Connect".
3. Back on the **helper**, make sure it is your own computer and press "Allow".

The main computer now has a plugin called "帮手 · <name of the other computer>". Connect your AI to it as to any other plugin.

A code is good for 5 minutes, once, and stops working after 3 wrong tries.

### A Linux helper without a screen

Unpack `axonport-linux-amd64.tar.gz` (`arm64` for ARM), then in a terminal:

```
./axonport --headless &
./axonport helper on ~/work      # switch it on, with its folder
./axonport helper code           # show a code and this computer's address
./axonport helper yes            # allow the main computer once it has entered the code
./axonport helper status         # how it stands: who uses it, what runs
./axonport helper stop           # stop everything
./axonport helper forget <id>    # cut a computer off
./axonport helper off            # switch it off
```

Linux can be the main computer too: `./axonport helper pair <address> <code> <folder>`. Questions for you show on the page.

## What the AI can do

| Tool | What it does | Asks you? |
| --- | --- | --- |
| `about_computer` | the helper's system, its shell, graphics, memory, free space | no |
| `send_files` | copies files from the project folder on the main computer over | no |
| `run_command` | runs a command in the helper's folder: cmd (or PowerShell) on Windows, sh on Mac and Linux | mostly not, see below |
| `job_status`, `list_jobs`, `list_files` | how a job stands, its output, the files | no |
| `stop_job` | stops a job | no |
| `fetch_files` | copies results back into the project folder on the main computer; a file of the same name is never replaced, the new one gets a number | no |

Jobs run in the background and go on when the AI disconnects. Quitting AxonPort on the helper stops them.

## What holds it

- **The folder**: the system keeps commands in the folder that you chose on the helper: Windows as with project folders, the Mac with its own sandbox, Linux with Landlock, which the kernel has. They cannot change files outside, nor read your own folders such as the desktop and documents. A trial runs before it is switched on; where the folder does not hold, it stays off.
- **What is asked about**: going online to download, installing (pip, npm, winget, apt…), changing the system, running as an administrator, reading where passwords are kept, and commands that hide what they run are asked about first, on the **main** computer. The rules read the text of a command and can be got round; they are no lock.
- **Who can connect**: only a computer that entered the right code and that you allowed on the helper. What goes between them is encrypted, and each knows the other only by the key it had when they paired: another computer at the same address cannot connect.
- **From where**: the helper lets in computers of a home or office network and of Tailscale, nobody from the internet. AxonPort opens no port on the router and uses no server in between.
- **Cut off any time**: "Cut off" on either side makes both forget each other; the helper's tray has "Stop everything".

## Not in the same network

Install [Tailscale](https://tailscale.com) on both (free for personal use), sign in with the same account, and enter the helper's Tailscale address (starting with 100.) on the main computer. Nothing changes in AxonPort.

## What it does not hold

- **The network**: as with project folders, the system does not keep it off the network; only the rules above read the commands.
- **Files that every user may read**: on Windows a command in the folder can read them too (common on a second drive).
- **Programs in your own folders**: on Linux and the Mac, a program installed in your home folder (such as `~/blender`) cannot be run from inside. Install it where the system keeps programs, or put it into the work folder.
- **Graphics cards**: on Windows NVIDIA's OptiX and CUDA work in the folder (tried on an RTX 4070 Ti). On the Mac and Linux nobody has tried a real graphics card yet.
