# Underswell on Windows

[Español](../es/windows.md)

You'll install Underswell from PowerShell and work in your browser. Windows Subsystem for Linux (WSL)
runs the Linux environment for you. You can start with a single command even if you've never used Linux.

## What you need

- Windows 11, or Windows 10 version 22H2, on a 64-bit Intel or AMD computer.
- 8 GB of memory (16 GB is better) and 20 GB of free disk space.
- The right to install programs: Windows asks for an administrator once.
- An account at Claude or ChatGPT, an OpenCode key or a GitHub Copilot account.

## 1. Install

1. Open the Start menu, write **PowerShell** and open **Windows PowerShell**. A normal window, not "as administrator".
2. Paste this line and press Enter:

       irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

3. If your computer has no WSL yet, Windows asks for your permission. Say **Yes**. When it ends, **restart the
   computer**, open PowerShell again and paste the same line again.
4. Wait for `underswell: installed`. The first time takes 10 to 20 minutes, most of it downloads.

If something stops, read the last lines, and paste the same line again: what is already there is kept.

## 2. Your password and your provider

In the same window:

    underswell up

Open the address on the last line in your browser and choose a password for the `underswell` account.
The link works once and expires after an hour. If you need another one, run `underswell up` again.
The page shows the remaining steps and the commands to run. You can also create the account from the
terminal with `underswell enroll`.

Choose the login command for your provider. For Claude, run the following command.

    underswell login claude

For ChatGPT, run `underswell login codex`. For OpenCode, run `underswell login opencode`.
For GitHub Copilot, run `underswell login copilot`: it asks you to paste a token. See
[GitHub Copilot](install.md#github-copilot).
Open the address shown by `login` in your browser and follow the instructions.

## 3. Your project

One command adds it, with the full path of its folder in quotes:

    underswell project add --open shop "C:\Users\you\projects\shop"

The folder can be on a fixed disk of the computer that Ubuntu shows under `/mnt`, such as C: or D:. From a USB
stick or a network drive, copy the folder to C: first. Its path must not hold a comma or any of $ & % ^ !. If it
is not a Git repository yet, one is made with a first commit. If it lies inside a Git repository, give the top folder
of that repository (the one that holds `.git`).

When `>` appears, you are no longer in PowerShell: what you type goes to the agent. Read the lines above it. A question: write your answer. An error: write what to try, or an empty
line to stop. A line that begins with `registered:` says that your project is there: write what you want done. An empty line ends; to go on later, write `underswell project open shop`.

## 4. The console

Open the link **Underswell** on your desktop, or the address that the installer printed last, usually
http://127.0.0.1:7421/app/ (it ends in `/console/sign-in` when the release brought no console). Write
`127.0.0.1`, not `localhost`.
The user name is `underswell`, with the password of step 2.

## Good to know

- To upgrade, run the line of step 1 again. It places the newer release beside yours and, at the end, says what
  to type: `underswell upgrade VERSION`.
- Once you have 0.60, `underswell upgrade` alone upgrades to the newest version.
- After a restart, sign in to Windows and wait about two minutes: Underswell comes back by itself.
- It runs while you are signed in to Windows.
- Each run of the installer writes its own files again: changes that you made in them are lost.
- It lives in an Ubuntu of its own, named Underswell. Another Ubuntu that you have is not touched. If you
  already have one with that name, the installer stops and leaves it as it is.
- Large projects are faster inside Linux: open `\\wsl.localhost\Underswell\home\underswell` in the Explorer, keep
  the project there, and add it with its full path:
  `underswell project add --open shop "\\wsl.localhost\Underswell\home\underswell\shop"`
- By default WSL takes up to half of your memory. To change it: https://learn.microsoft.com/windows/wsl/wsl-config

## If something does not work

| You see | Do this |
|---|---|
| Ubuntu could not be installed; virtualization | Restart the computer. If it says it again, turn on virtualization in the BIOS (Intel VT-x, AMD SVM). |
| WSL is too old, or the script asks for WSL again after the restart | Run `wsl --update` in PowerShell, then the line of step 1. |
| The port is in use, at the first installation | Run `wsl -d Underswell -u underswell --exec bash -lc "underswell port 7431"`, then the line of step 1. |
| A program of Windows listens on the port | Close that program, then run the line of step 1. For an Underswell that is installed, you can change its port: see under this table. |
| `underswell` is not recognized | Close PowerShell and open it again. |
| The page does not open | Write `underswell up` in PowerShell and read what it says. |
| 403 Forbidden | Write `127.0.0.1` in the address, not `localhost`. |

To change the port of an installed Underswell (7431 is an example), paste these two lines. The second one, the
line of step 1, also renews the link on your desktop.

    wsl -d Underswell -u underswell --exec bash -lc "underswell down && docker ps -aq --filter label=com.docker.compose.project=uwinstall | xargs -r docker rm && underswell port 7431 && underswell up"
    irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

## Remove it

This removes Underswell **with the projects, tasks and sessions that are kept in it**. Your folders on the Windows
disk stay. Paste the whole block: it removes only what this installer made, and says what it keeps. As long as an Ubuntu
named Underswell is left, it removes no file of yours or of the installer.

    & {
    $dir = "$env:LOCALAPPDATA\Underswell"
    function Ours($f, $mark) { (Test-Path -LiteralPath $f -PathType Leaf) -and [IO.File]::ReadAllText($f).Contains($mark) }
    function Distro { try {
      $r = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Software\Microsoft\Windows\CurrentVersion\Lxss')
      if ($r) { foreach ($k in $r.GetSubKeyNames() -match '^\{[0-9a-f-]{36}\}$') {
        $n = $r.OpenSubKey($k).GetValue('DistributionName'); if ($null -eq $n) { throw "no name in $k" }
        if ($n -eq 'Underswell') { $k } } }
    } catch { throw "nothing more removed, the Linux list is unread: $_" } }
    $id = Distro; $task = $null
    try { $task = Get-ScheduledTask -TaskName "Underswell ($env:USERNAME)" -TaskPath '\' -ErrorAction Stop } catch { if ($_.FullyQualifiedErrorId -notlike 'CmdletizationQuery_NotFound*') { 'kept: all; Windows could not say whether the task is there. Paste the block again.'; return } }
    if ($task) { $a = @($task.Actions); if ($a.Count -eq 1 -and $a[0].Execute -eq 'conhost.exe' -and $a[0].Arguments -ceq '--headless wsl.exe -d Underswell -u underswell --exec sleep infinity') { $task | Unregister-ScheduledTask -Confirm:$false } else { "kept: the task $($task.TaskName) is not ours" } }
    if ($id -and (Ours "$dir\ubuntu.txt" 'The Ubuntu named Underswell was made by the Underswell installer.') -and (Ours "$dir\ubuntu.txt" $id)) { wsl --unregister Underswell }
    if (Distro) { "kept: the Ubuntu Underswell is still there (its removal failed, or ubuntu.txt does not name it): nothing more was removed"; return }
    foreach ($f in "$dir\underswell.cmd", "$dir\ubuntu.txt", "$([Environment]::GetFolderPath('Desktop'))\Underswell.url") { $mark = if ($f -like '*.cmd') { '/usr/local/bin/underswell-from-windows' } else { 'made by the Underswell installer' }; if (Test-Path -LiteralPath $f) { if (Ours $f $mark) { Remove-Item -LiteralPath $f } else { "kept: $f is not ours" } } }
    if ((Test-Path $dir) -and -not (Get-ChildItem -Force $dir)) { Remove-Item $dir }
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    $old = $key.GetValue('Path', $null, 'DoNotExpandEnvironmentNames')
    $rest = "$old" -split ';' | Where-Object { $_ -ne $dir }
    if ($null -eq $old -and @($key.GetValueNames()) -contains 'Path') { "kept: your personal Path, it could not be read. Paste the block again." }
    elseif (Test-Path $dir) { "kept: $dir and its Path entry, it is not empty" } elseif ($null -ne $old) { $key.SetValue('Path', ($rest -join ';'), $key.GetValueKind('Path')) }
    $key.Close()
    }
