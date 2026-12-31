# More people: users, mail and who did what

[Español](../es/people.md)

You can share an Underswell installation without sharing a password. Each person signs in with their own
username and password, so you can see who did what in the console.

> **Invite only people you trust to manage this installation.** Everyone shares the same permissions, with the exceptions below. Everyone can
> invite and remove people, change settings, configure mail, request work and make decisions.

The first account has three special rules.

- Nobody can remove it.
- Only someone at the host machine or the **I forgot my password** option can generate a password reset link for it.
- Only this account can write to [Bosun](bosun.md) in the console.

If your teammate uses a different computer, [set up access to the console](#their-way-to-the-console)
before you send an invitation.

## Invite a person

1. Open **Users** in the console and select **Invite**.
2. Choose a username using lowercase letters, digits, periods, underscores or hyphens. An email address is optional.
3. Enter **your own password** and select **Create link**.

**Copy the link now.** You'll only see it once. It expires after 24 hours and works only once. Send it to
the person you invited. If you configured mail and entered an address, Underswell also emails the link and
tells you whether it was sent.

When your teammate opens the link, they'll see their name and who invited them. They choose a password
and can start working. If mail is set up and they have an address, a second link lets them confirm it.

## Their way to the console

### On your teammate’s computer

The console only listens on the machine running Underswell. Once the host is set up as described below,
replace `ADDRESS` with its address. Open the SSH tunnel, leave it running and then open the invitation link.

    ssh -N -L 7421:127.0.0.1:7421 uwpeople@ADDRESS

Use the console port shown by `underswell status` in both places where the example says `7421`.
That port must also be free on your teammate's computer.

### On the Linux host

Keep your own login private. Anyone using it has the same access to the machine as you do.
On Linux with OpenSSH, create a separate account limited to forwarding the console port.

    sudo useradd --create-home --shell /usr/sbin/nologin uwpeople
    sudo install -d -m 0700 -o uwpeople -g uwpeople /home/uwpeople/.ssh
    sudo tee /etc/ssh/sshd_config.d/underswell-people.conf <<'END'
    Match User uwpeople
        AuthenticationMethods publickey
        AllowTcpForwarding local
        PermitOpen 127.0.0.1:7421
        PermitListen none
        AllowStreamLocalForwarding no
        AllowAgentForwarding no
        X11Forwarding no
        PermitTunnel no
        PermitTTY no
        PermitUserRC no
        ForceCommand /usr/sbin/nologin
    END
    sudo sshd -t && sudo systemctl reload ssh

Then add each person's public key, one line each, with their own key in place of this one:

    echo 'ssh-ed25519 (their public key) ana' | sudo tee -a /home/uwpeople/.ssh/authorized_keys

## Somebody forgot the password

- **Without mail**, open **Users** and select **Link for another password** next to the person's name.
  Send them the link. It works once and expires after an hour.
- **With mail**, the person selects **I forgot my password** on the sign-in page. Only a confirmed address
  can receive the link. The page gives the same response whether the account exists or not.
- **On the host machine**, run `underswell password-link` for the first account or
  `underswell password-link --user NAME` for another account.

## Set up mail

Mail is optional. If you skip this step, you can still share invitation and password links yourself.

For Gmail, enable 2-Step Verification in your Google account and create an app password. In the Underswell
console, go to **Operations**, open **Mail** and choose **User and password**. Use the following settings.

| Field | Value |
|---|---|
| Server | `smtp.gmail.com` |
| Port | `587` |
| Encryption | `STARTTLS` |
| User | your full Gmail address |
| Password | `(your app password)` |
| From | the same address |

Enter your **Underswell password** and select **Save**. Under **Send a test**, enter a recipient address,
send a message and check that inbox. If sending fails, the page shows which step failed.

You can also use Microsoft 365, other mail services or your company's own mail server.
**Your mail provider receives the full message, including any links.**

To use **I forgot my password** yourself, add your email address in **My profile**. Open the link you
receive and select **Confirm**.

## Who did what

Open **Users** and select **Who did what**. Search the record or filter it by person. Nobody can edit or
delete entries through the console.

The record leaves out messages sent to a project and work stopped by a command on the host machine.

## Remove a person

In **Users**, select **Remove**. Underswell ends the person's sessions and invalidates their links and access
keys. Their activity stays on record and their username cannot be reused.

**SSH access is separate.** Remove their public key from `authorized_keys` as well.
