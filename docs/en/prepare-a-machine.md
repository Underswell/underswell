# Prepare a machine for Underswell

[Español](../es/prepare-a-machine.md)

Use this guide when Underswell runs on one computer and you want to run your project's commands on
another. The second computer can run Linux, macOS or Windows, on your network or in the cloud.
Underswell connects over SSH using a key kept on the server.

> **Before you start**, check what the second computer can reach. Project commands there can access the
> same external servers as that computer. For remote projects, Underswell doesn't compare the tests with
> the previous commit.

## Which computer do I use?

| Steps | Where |
|---|---|
| 1 | The server running Underswell. This guide calls it “this server”. |
| 2 and 3 | The other computer. Follow just one section, [Linux](#linux), [Mac](#mac) or [Windows](#windows). Step 2 requires an administrator. |
| 4 and 5 | Back on the Underswell server. |

Each step tells you what to expect and what to do if something goes wrong. In every command block,
replace these four examples with your own values.

| Example | Replace with |
|---|---|
| `maria@192.168.1.20` | The login name and address of the other computer. “Maria” or “that user” means the account before the `@`. |
| `/home/underswell/.ssh/machines` | The full path to your key on this server. Also replace the directory `/home/underswell/.ssh` on the first line of step 1. |
| `office` | The name you choose for the machine. |
| `KEY-OF-STEP-1` | When replacing a whole line, use the full line from step 1. For this placeholder alone, use just the long second word. |

Choose values that contain no spaces or quotation marks.

### If SSH uses a different port

The blocks of step 2 turn SSH on and open its way at port 22 only, the usual one, and the Mac block reads the
fingerprint there. If that computer already answers at another port, for example 2222, skip step 2: open 2222 instead
of 22 in the cloud's rule, write -p 2222 'maria@192.168.1.20' in step 4, and maria@192.168.1.20:2222 in step 5.
The fingerprint is then the one that this shows on that computer: ssh-keyscan -p 2222 localhost | ssh-keygen -lf -

### What we tested

We tested the Linux blocks on a new Ubuntu 24.04, the Mac blocks that need no administrator on one Mac.
The Fedora, Windows and administrator blocks were written from the makers' own pages and not run yet.

## Step 1, for every system: make a key on this server

If your cloud provider gave you a .pem file to sign in by SSH, make no key: go to the next heading.

On this server (the one that runs Underswell), open a terminal with the account that runs Underswell. The command whoami says which account you are.

This makes a key pair: two matching files, one secret (it stays here, and whoever has it can enter without a password) and one public (it goes to the other computer). If either file is there already, nothing is made.

    mkdir -p -m 700 '/home/underswell/.ssh'
    if test -e '/home/underswell/.ssh/machines' || test -L '/home/underswell/.ssh/machines' || test -e '/home/underswell/.ssh/machines.pub' || test -L '/home/underswell/.ssh/machines.pub'; then
      echo 'There is already a file at that path (the key or its .pub): nothing was made or changed. If no line appears below, choose another path.'
      test -f '/home/underswell/.ssh/machines' && ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines'
    else
      ssh-keygen -t ed25519 -N '' -C 'underswell-office' -f '/home/underswell/.ssh/machines' && ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines'
    fi

- What you should see: One line that starts with ssh-ed25519 (or ssh-rsa, if there was a key before). Keep that line: step 3 needs it.
- If you do not: If it asks for a passphrase or says "incorrect passphrase", the file already there has a password: choose another path. "Permission denied" usually means another account.

### If your cloud provider gave you a .pem file

Your provider gave you a file, usually ending in .pem, when the machine was made. If your provider says that it is for signing in by SSH, it is the key and no new one is needed. The .pem of a Windows machine on AWS is not: it only reads the administrator's password, so make a key as step 1 says.

Copy that file to this server, to a path where there is no file yet and none with .pub behind it (the first line of the block of step 1 makes the folder), with the account that runs Underswell. Then run this. Never paste what is inside the file in a web page.

    if test -f '/home/underswell/.ssh/machines' && test ! -L '/home/underswell/.ssh/machines' && test -O '/home/underswell/.ssh/machines'; then
      chmod 600 '/home/underswell/.ssh/machines' && ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines'
    else
      echo 'Nothing was changed: that path is not a plain file of this account (it is missing, a folder or a link).'
    fi

- What you should see: One line that starts with ssh-rsa or ssh-ed25519. Keep that line: step 3 needs it.
- If you do not: "Nothing was changed" means the file is not at that path, or it is not yours. If it asks for a passphrase, the file has a password and cannot be used. If your provider gave you no file, make a key as step 1 says.

## Only in the cloud: open the way

In your provider's page, open the machine's firewall (AWS calls it a security group; Azure, a network security group). Add an incoming rule: TCP, port 22, from this server's address only. Never "anywhere" or 0.0.0.0/0.

Give the machine a fixed address (AWS: Elastic IP; Azure: static public IP) or a name, and use that one. To know this server's public address, run this on it. If both are in the same private network, use the private addresses instead, of this server in the rule and of the machine in the console. A rule that was there before and lets everybody in stays until you remove it.

    curl -4 https://checkip.amazonaws.com

- What you should see: One line with numbers, like 203.0.113.7. That is the address to allow in the rule.
- If you do not: If curl is not found, look for this server's public address in your router or in its own provider's page.

## Linux

### Step 2: turn on SSH

On the other computer, open a terminal and run the block for its kind of Linux. It asks for your password (nothing shows while you type it).

From now on other computers can try to sign in here, also with a password: use a good password, and do not open SSH to the whole internet.

**Debian or Ubuntu**

    sudo apt update
    sudo apt install -y openssh-server
    sudo systemctl enable --now ssh
    systemctl is-active ssh
    ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub

**Fedora or Red Hat**

    sudo dnf install -y openssh-server
    sudo systemctl enable --now sshd
    sudo firewall-cmd --add-service=ssh
    sudo firewall-cmd --permanent --add-service=ssh
    systemctl is-active sshd
    ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub

- What you should see: A line that says "active", then the machine's fingerprint (it has SHA256:), which the last step asks for.
- If you do not: If it says "command not found", use the other block. If it says you are not allowed, ask the person who manages that computer.

### Step 3: let this server in

On the other computer, in a terminal of the user maria (whoami says who you are; do not use sudo). This adds the public line to the list of keys that may enter.

    test -d ~/.ssh || mkdir -m 700 ~/.ssh
    test -e ~/.ssh/authorized_keys || (umask 077; : > ~/.ssh/authorized_keys)
    if grep -v '^[[:space:]]*#' ~/.ssh/authorized_keys | tr -s ' \t' '\n' | grep -qxF 'KEY-OF-STEP-1'; then
      echo 'This key is already there: it was not added again.'
    else
      printf '\n%s\n' 'ssh-ed25519 KEY-OF-STEP-1 underswell-office' >> ~/.ssh/authorized_keys
    fi
    grep -F 'KEY-OF-STEP-1' ~/.ssh/authorized_keys
    if test -n "$(find -H ~ ~/.ssh ~/.ssh/authorized_keys -prune \( -perm -020 -o -perm -002 \))"; then
      echo 'Warning: SSH may refuse the key, because group or others can write your home folder, .ssh or authorized_keys.'
    fi

- What you should see: The line of step 1, shown once more.
- If you do not: "No such file or directory" or "Permission denied" usually means another user's session. Start a terminal as that user and run it again.

## Mac

### Step 2: turn on SSH

On the Mac: Apple menu, System Settings, General, Sharing. Turn on "Remote Login". Press the (i) next to it, choose "Only these users" and add the user.

To check, run this in Terminal on the Mac. It asks for your password.

From now on other computers can try to sign in here, also with a password: use a good password, and do not open SSH to the whole internet.

    sudo systemsetup -getremotelogin
    ssh-keyscan -t ed25519 localhost 2>/dev/null | ssh-keygen -lf -

- What you should see: "Remote Login: On", then the machine's fingerprint (it has SHA256:), which the last step asks for.
- If you do not: On an older macOS it is in System Preferences, Sharing. In the cloud it is usually on already.

### Step 3: let this server in

The block is the same as for Linux, step 3: run it in Terminal on the Mac, signed in as that user.

### Do not let it sleep

A Mac that sleeps does not answer. In System Settings, Energy (on a laptop: Battery, Options) turn on "Prevent automatic sleeping when the display is off". Or plug the Mac in and run this.

    sudo pmset -c sleep 0
    pmset -g custom

- What you should see: Under "AC Power", the word sleep followed by 0.
- If you do not: A laptop with the lid closed still sleeps: keep it open and plugged in.

## Windows

### Step 2: turn on SSH

On the Windows computer (10, 11 or Server): open the Start menu, type PowerShell, right-click it and choose "Run as administrator". Then paste this.

It works on Windows 10 1809 or later and Server 2019 or later; an account that exists only in Microsoft Entra ID cannot sign in with a key.

From now on other computers can try to sign in here, also with a password: use a good password, and do not open SSH to the whole internet.

    Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0
    Set-Service -Name sshd -StartupType Automatic
    Start-Service sshd
    if (Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue) {
      Enable-NetFirewallRule -Name 'OpenSSH-Server-In-TCP'
    } else {
      New-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -DisplayName 'OpenSSH Server (sshd)' -Enabled True -Direction Inbound -Protocol TCP -Action Allow -LocalPort 22
    }
    Get-Service sshd | Select-Object Name, Status, StartType
    ssh-keygen -lf "$env:ProgramData\ssh\ssh_host_ed25519_key.pub"

- What you should see: sshd as "Running" and "Automatic", then the machine's fingerprint (it has SHA256:), which the last step asks for.
- If you do not: "Access denied" means PowerShell was not opened as administrator. If the download fails, run Windows Update, or add "OpenSSH Server" in Settings, System, Optional features. If it still does not answer later, check that the firewall rule covers the kind of network in use, Private or Public.

### Step 3: let this server in

First see who the administrators are. In the PowerShell of the administrator, run this.

If that user is an administrator, this key can then sign in as any administrator of that machine; a separate account without administrator rights is the better choice.

    Get-LocalGroupMember -SID S-1-5-32-544

If that user is in the list, go to "Step 3 when that user is an administrator" and leave out the next block.

Open PowerShell signed in as maria (not as administrator) and run this.

    $d = "$env:USERPROFILE\.ssh"
    New-Item -ItemType Directory -Force -Path $d | Out-Null
    $f = "$d\authorized_keys"
    if (@(Get-Content $f -ErrorAction SilentlyContinue) -notmatch '^\s*#' | Select-String -SimpleMatch -CaseSensitive -Quiet 'KEY-OF-STEP-1') {
      'This key is already there: it was not added again.'
    } else {
      Add-Content -Path $f -Value '', 'ssh-ed25519 KEY-OF-STEP-1 underswell-office' -Encoding ascii
    }
    Select-String -Path $f -SimpleMatch -CaseSensitive 'KEY-OF-STEP-1' | ForEach-Object Line

- What you should see: The line of step 1, shown once more.
- If you do not: If it says access is denied, it is probably not the right PowerShell: see the text above the block.

### Step 3 when that user is an administrator

In the same PowerShell, opened as administrator. This adds the public line to the administrators' list and lets only administrators and the system change it.

    $f = 'C:\ProgramData\ssh\administrators_authorized_keys'
    if (@(Get-Content $f -ErrorAction SilentlyContinue) -notmatch '^\s*#' | Select-String -SimpleMatch -CaseSensitive -Quiet 'KEY-OF-STEP-1') {
      'This key is already there: it was not added again.'
    } else {
      Add-Content -Path $f -Value '', 'ssh-ed25519 KEY-OF-STEP-1 underswell-office' -Encoding ascii
    }
    Select-String -Path $f -SimpleMatch -CaseSensitive 'KEY-OF-STEP-1' | ForEach-Object Line
    icacls.exe $f /inheritance:r /grant:r '*S-1-5-32-544:F' /grant:r '*S-1-5-18:F'
    icacls.exe $f

- What you should see: The line of step 1, then the file's permissions: exactly two entries, Administrators and SYSTEM.
- If you do not: If it says access is denied, it is probably not the right PowerShell: see the text above the block. If another name is listed, ask the person who manages that computer.

## Step 4, for every system: try it from this server

On this server, with the account that runs Underswell. It enters with that key only and asks the other computer who you are. The first time it shows a fingerprint: write yes only if it is the same one that "Turn on SSH" showed.

    if ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines' > /dev/null; then
      ssh -F /dev/null -i '/home/underswell/.ssh/machines' -o IdentitiesOnly=yes -o IdentityAgent=none -o PreferredAuthentications=publickey 'maria@192.168.1.20' whoami
    else
      echo 'Stopped: this server cannot read the key file. Check its path.'
    fi

- What you should see: The name of the user of the other computer (on Windows with the computer's name before it), and nothing asks for a password. Then go to step 5.
- If you do not: No answer, "timed out" or "refused": the computer is off, SSH is not on, or a firewall stops it. "Permission denied": the key was not accepted or the user is another one.

## Step 5: add your project

On this server. This writes the other computer's fingerprint, as step 4 saved it, to a file of its own:

    ssh-keygen -F '192.168.1.20' > '/home/underswell/.ssh/machines.known_hosts'

With another port, write '[192.168.1.20]:2222' instead of '192.168.1.20'. Then add the project:

    underswell project add --open --on 'maria@192.168.1.20' --key '/home/underswell/.ssh/machines' --known-hosts '/home/underswell/.ssh/machines.known_hosts' office-project /path/to/project

- What you should see: A note that the project's commands run on that machine, then "added:" and the agent's work.
- If you do not: "did not answer by ssh" means that step 4 does not work yet.

On that machine outside servers are NOT cut off: the project's commands reach whatever that machine reaches. The key is copied into a Docker volume of this server so that the agent can use it. For such a project
Underswell does not compare the tests with the earlier commit.
