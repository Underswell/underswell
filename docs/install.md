# Install Underswell

Choose your system and language. / Elija su sistema e idioma.

| System / Sistema | English | Español |
|---|---|---|
| Linux | [Install on Linux](en/install.md) | [Instalar en Linux](es/install.md) |
| Windows | [Install on Windows](en/windows.md) | [Instalar en Windows](es/windows.md) |
| Mac | [Install on Mac](en/mac.md) | [Instalar en Mac](es/mac.md) |

If a message in the terminal brought you here, see the two cases below.

## Another port

If another program needs the current port, choose a free one and replace `PORT` below with its number.

    underswell down
    docker ps -aq --filter label=com.docker.compose.project=uwinstall | xargs -r docker rm
    underswell port PORT
    underswell up

This removes only Underswell's containers. Docker keeps your data in volumes.

## Upgrade and roll back

Follow the upgrade guide in [English](en/install.md#upgrade-and-go-back) or
[español](es/install.md#actualizar-y-volver-atrás).

**“The current model assignment has no entry for ...”** means the new release adds a role that your saved
model assignments don't cover. The upgrade stopped before making any changes. Your current release keeps
running. Please report the exact message and check the new release notes for instructions on adding the entry.
