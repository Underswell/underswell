# Install Underswell

- English: [en/install.md](en/install.md)
- Español: [es/install.md](es/install.md)
- Windows: [en/windows.md](en/windows.md), [es/windows.md](es/windows.md)
- Mac: [en/mac.md](en/mac.md), [es/mac.md](es/mac.md)

Some messages of the program name this file. What they mean:

## Another port

When another program holds the port and you want to keep that program:

    underswell down
    docker ps -aq --filter label=com.docker.compose.project=uwinstall | xargs -r docker rm
    underswell port PORT
    underswell up

This removes only Underswell's containers. Your data stays: it is in Docker volumes.

## Upgrade and roll back

The steps are in [en/install.md](en/install.md#upgrade-and-go-back) and [es/install.md](es/install.md).

"The current model assignment has no entry for ...": the newer release has a role that your stored choice of models
does not name yet. The upgrade stopped before it changed anything, and the release you have goes on working. Please
report it with the text of the message; the notes of the newer release say how to add the entry.
