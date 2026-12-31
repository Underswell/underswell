# More people: users, mail and who did what

[Español](../es/people.md)

Several people can use one installation, each with a name and password of their own. There are no roles: everyone
can invite, remove, change the settings, set the mail, ask for work and decide. The first account has three
differences: it cannot be removed, only the machine or "I forgot my password" can make it a new password link, and
only it can write in the chat of the console that plans work for you. Invite only people you trust with all of that.

## Invite a person

In the console open **Users**, press **Invite**, write a user name (small letters, numbers, ".", "_" and "-"), their
email if you want, and your own password. Press **Create link**.

The link works once, for 24 hours, and is shown only once: copy it and send it yourself. With mail set up and an
email written, Underswell also mails it and tells you how that went.

**What they see:** a page that greets them by name, says who invited them, and asks them to choose their password.
Then they are in. If mail is set up and they have an email, a second link asks them to confirm the address.

## Their way to the console

The console listens only on the machine where Underswell runs. A person at another computer first opens an SSH
tunnel, leaves it open, and then opens the link:

    ssh -N -L 7421:127.0.0.1:7421 uwpeople@ADDRESS

The numbers are your console's port (`underswell status` shows it), and it must be free on their computer.

Do not give them your own account of the machine: with it they can do all that you can. On Linux with OpenSSH, make
an account that only opens the console's port:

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

- **Without mail:** in **Users**, **Link for another password** next to their name. It works once, for 1 hour.
- **With mail:** they press **I forgot my password** on the sign-in page. A link arrives only if their address is
  confirmed. The page answers the same whether the account exists or not.
- **The first account**, on the machine: `underswell password-link`. For another account:
  `underswell password-link --user NAME`.

## Set up mail

Mail is optional: everything else works without it. As an example, with a Gmail account: in your Google account turn
on 2-Step Verification and create an app password. Then, in the console, open **Operations**, **Mail**, choose
**User and password** and write:

| Field | Value |
|---|---|
| Server | `smtp.gmail.com` |
| Port | `587` |
| Encryption | `STARTTLS` |
| User | your whole Gmail address |
| Password | `(your app password)` |
| From | the same address |

Write your own Underswell password and press **Save**. Then, under **Send a test**, write an address and send it; look
in that mailbox. If it does not go, the page says at which step it stopped. There are other choices for mail services,
Microsoft 365 and a company server. The service that carries your mail receives each message whole, links included.

So that "I forgot my password" works for you, add your email in **My profile**, open the link that arrives and press
**Confirm**.

**With no mail set up,** nothing is sent: you copy each invitation or password link and send it yourself.

## Who did what

In **Users**, open **Who did what**. It lists what was done here and by whom; you can choose a person or search.
From the console nobody can change or delete it. Words said to a project and stops made with a command on the
machine are not listed.

## Remove a person

In **Users**, **Remove**. Their sessions, links and access keys end, and what they did stays on record. Their user
name cannot be used again. Removing them does not close the SSH way in: take their line out of `authorized_keys` too.
