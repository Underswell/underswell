# Preparar una máquina para Underswell

[English](../en/prepare-a-machine.md)

Use esta guía si tiene Underswell en una computadora y quiere ejecutar los comandos del proyecto en otra.
La segunda puede usar Linux, macOS o Windows y estar en su red o en la nube. Underswell se conecta por SSH
con una clave que se guarda en el servidor.

> **Antes de empezar**, compruebe a qué servidores externos tiene acceso la otra computadora. Los comandos
> del proyecto tendrán el mismo acceso. En los proyectos remotos, Underswell no compara las pruebas con
> el commit anterior.

## ¿En qué computadora hago cada paso?

| Pasos | Dónde |
|---|---|
| 1 | En la máquina que ejecuta Underswell. En esta guía la llamamos «este servidor». |
| 2 y 3 | En la otra computadora. Siga solo la sección de [Linux](#linux), [Mac](#mac) o [Windows](#windows). El paso 2 requiere permisos de administrador. |
| 4 y 5 | De vuelta en el servidor de Underswell. |

En cada paso verá qué resultado esperar y qué hacer si algo falla. En todos los bloques, sustituya estos
cuatro ejemplos por sus propios datos.

| Ejemplo | Qué debe usar |
|---|---|
| `maria@192.168.1.20` | El usuario y la dirección de la otra computadora. «maria» o «ese usuario» se refieren al nombre que va antes de la `@`. |
| `/home/underswell/.ssh/machines` | La ruta completa de la clave en este servidor. Cambie también la carpeta `/home/underswell/.ssh` en la primera línea del paso 1. |
| `office` | El nombre que elija para la máquina. |
| `KEY-OF-STEP-1` | Si reemplaza la línea entera, use la línea completa que muestra el paso 1. Para sustituir solo este texto, use la segunda palabra, la más larga. |

Elija valores sin espacios ni comillas. Los mensajes de los bloques están en inglés.

### Si SSH usa otro puerto

Los bloques del paso 2 activan SSH y abren el paso solo en el puerto 22, el habitual, y el bloque de Mac lee allí la huella. Si esa computadora ya responde en otro puerto, por ejemplo 2222, salte el paso 2: en la regla de la nube abra 2222 en vez de 22, escriba -p 2222 'maria@192.168.1.20' en el paso 4 y maria@192.168.1.20:2222 en el paso 5. La huella es entonces la que muestra, en esa computadora: ssh-keyscan -p 2222 localhost | ssh-keygen -lf -

### Qué hemos probado

Probamos los bloques de Linux en un Ubuntu 24.04 nuevo y los de Mac que no piden administrador en una Mac. Los de Fedora, Windows y los de administrador se escribieron a partir de las páginas de cada fabricante y todavía no se han probado.

## Paso 1, para todos los sistemas: crear una clave en este servidor

Si su proveedor de nube le dio un archivo .pem para entrar por SSH, no cree una clave: pase al título siguiente.

En este servidor, abra una terminal con la cuenta que ejecuta Underswell. El comando whoami dice en qué cuenta está.

Se crea un par de claves: dos archivos que van juntos, uno secreto (se queda aquí, y quien lo tenga puede entrar sin contraseña) y uno público (va a la otra computadora). Si alguno de los dos ya existe, no se crea nada.

    mkdir -p -m 700 '/home/underswell/.ssh'
    if test -e '/home/underswell/.ssh/machines' || test -L '/home/underswell/.ssh/machines' || test -e '/home/underswell/.ssh/machines.pub' || test -L '/home/underswell/.ssh/machines.pub'; then
      echo 'There is already a file at that path (the key or its .pub): nothing was made or changed. If no line appears below, choose another path.'
      test -f '/home/underswell/.ssh/machines' && ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines'
    else
      ssh-keygen -t ed25519 -N '' -C 'underswell-office' -f '/home/underswell/.ssh/machines' && ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines'
    fi

- Lo que debe ver: una línea que empieza con ssh-ed25519 (o ssh-rsa, si la clave ya existía). Guárdela: la necesita en el paso 3.
- Si no la ve: si pide una frase de contraseña o dice "incorrect passphrase", el archivo que ya estaba tiene contraseña: elija otra ruta. "Permission denied" casi siempre significa que está en otra cuenta.

### Si su proveedor de nube le dio un archivo .pem

El proveedor le dio un archivo, casi siempre terminado en .pem, cuando se creó la máquina. Si dice que es para entrar por SSH, esa es la clave y no hace falta otra. El .pem de una máquina Windows en AWS no sirve para esto: solo sirve para leer la contraseña del administrador; cree una clave como dice el paso 1.

Copie el archivo a este servidor, a una ruta donde no haya todavía un archivo ni otro igual terminado en .pub (la primera línea del bloque del paso 1 crea la carpeta), con la cuenta que ejecuta Underswell. Después ejecute esto. Nunca pegue el contenido del archivo en una página web.

    if test -f '/home/underswell/.ssh/machines' && test ! -L '/home/underswell/.ssh/machines' && test -O '/home/underswell/.ssh/machines'; then
      chmod 600 '/home/underswell/.ssh/machines' && ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines'
    else
      echo 'Nothing was changed: that path is not a plain file of this account (it is missing, a folder or a link).'
    fi

- Lo que debe ver: una línea que empieza con ssh-rsa o ssh-ed25519. Guárdela: la necesita en el paso 3.
- Si no la ve: "Nothing was changed" significa que el archivo no está en esa ruta o no es suyo. Si pide una frase de contraseña, el archivo tiene contraseña y no sirve. Si el proveedor no le dio ningún archivo, cree una clave como dice el paso 1.

## Solo en la nube: abrir el paso

En la página de su proveedor, abra el cortafuegos (firewall) de la máquina (AWS lo llama security group; Azure, network security group). Agregue una regla de entrada: TCP, puerto 22, solo desde la dirección de este servidor. Nunca "desde cualquier lugar" ni 0.0.0.0/0.

Dé a la máquina una dirección fija (AWS: Elastic IP; Azure: IP pública estática) o un nombre, y use ese. Para saber la dirección pública de este servidor, ejecute aquí lo siguiente. Si las dos máquinas están en la misma red privada, use las direcciones privadas. Una regla anterior que deje entrar a todos sigue valiendo hasta que la borre.

    curl -4 https://checkip.amazonaws.com

- Lo que debe ver: una línea con números, como 203.0.113.7. Esa es la dirección que se permite en la regla.
- Si no la ve: si no existe el comando curl, busque la dirección pública en su router o en la página del proveedor de este servidor.

## Linux

### Paso 2: activar SSH

En la otra computadora, abra una terminal y ejecute el bloque de su tipo de Linux. Pide su contraseña (no se ve al escribirla).

Desde ese momento otras computadoras pueden intentar entrar, también con contraseña: use una buena y no abra SSH a todo Internet.

**Debian o Ubuntu**

    sudo apt update
    sudo apt install -y openssh-server
    sudo systemctl enable --now ssh
    systemctl is-active ssh
    ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub

**Fedora o Red Hat**

    sudo dnf install -y openssh-server
    sudo systemctl enable --now sshd
    sudo firewall-cmd --add-service=ssh
    sudo firewall-cmd --permanent --add-service=ssh
    systemctl is-active sshd
    ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub

- Lo que debe ver: una línea que dice "active" y después la huella de la máquina (contiene SHA256:), que se compara en el paso 4.
- Si no la ve: si dice "command not found", use el otro bloque. Si dice que no tiene permiso, pida ayuda a quien administra esa computadora.

### Paso 3: dejar entrar a este servidor

En la otra computadora, en una terminal del usuario maria (whoami dice quién es; no use sudo). Se agrega la línea pública a la lista de claves que pueden entrar.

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

- Lo que debe ver: la línea del paso 1, mostrada otra vez.
- Si no la ve: "No such file or directory" o "Permission denied" casi siempre significan que la sesión es de otro usuario. Abra una terminal con ese usuario y ejecútelo de nuevo.

## Mac

### Paso 2: activar SSH

En la Mac: menú Apple, Configuración del Sistema, General, Compartir. Active "Sesión remota" (Remote Login). Pulse la (i) de al lado, elija "Solo estos usuarios" y agregue al usuario.

Para comprobarlo, ejecute esto en Terminal, en la Mac. Pide su contraseña.

Desde ese momento otras computadoras pueden intentar entrar, también con contraseña: use una buena y no abra SSH a todo Internet.

    sudo systemsetup -getremotelogin
    ssh-keyscan -t ed25519 localhost 2>/dev/null | ssh-keygen -lf -

- Lo que debe ver: "Remote Login: On" y después la huella de la máquina (contiene SHA256:).
- Si no la ve: en un macOS antiguo está en Preferencias del Sistema, Compartir. En la nube casi siempre ya está activado.

### Paso 3: dejar entrar a este servidor

El bloque es el mismo de Linux, paso 3: ejecútelo en Terminal, en la Mac, con la sesión de ese usuario.

### Que no se duerma

Una Mac dormida no responde. En Configuración del Sistema, Energía (en una portátil: Batería, Opciones) active la opción que impide el reposo automático cuando la pantalla está apagada. O conecte la Mac a la corriente y ejecute esto.

    sudo pmset -c sleep 0
    pmset -g custom

- Lo que debe ver: bajo "AC Power", la palabra sleep seguida de 0.
- Si no la ve: una portátil con la tapa cerrada se duerme igual: déjela abierta y enchufada.

## Windows

### Paso 2: activar SSH

En la computadora con Windows (10, 11 o Server): abra el menú Inicio, escriba PowerShell, haga clic derecho y elija "Ejecutar como administrador". Después pegue esto.

Funciona en Windows 10 1809 o posterior y en Server 2019 o posterior; una cuenta que solo existe en Microsoft Entra ID no puede entrar con clave.

Desde ese momento otras computadoras pueden intentar entrar, también con contraseña: use una buena y no abra SSH a todo Internet.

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

- Lo que debe ver: sshd como "Running" y "Automatic", y después la huella de la máquina (contiene SHA256:).
- Si no la ve: "Access denied" significa que PowerShell no se abrió como administrador. Si falla la descarga, ejecute Windows Update o agregue "Servidor OpenSSH" en Configuración, Sistema, Características opcionales. Si después sigue sin responder, revise que la regla del cortafuegos incluya el tipo de red en uso, privada o pública.

### Paso 3: dejar entrar a este servidor

Primero vea quiénes son los administradores. En el PowerShell del administrador ejecute esto.

Si ese usuario es administrador, esta clave podrá entrar como cualquier administrador de esa máquina; es mejor una cuenta aparte sin permisos de administrador.

    Get-LocalGroupMember -SID S-1-5-32-544

Si el usuario está en la lista, vaya a "Paso 3 cuando el usuario es administrador" y salte el bloque siguiente.

Abra PowerShell con la sesión de maria (no como administrador) y ejecute esto.

    $d = "$env:USERPROFILE\.ssh"
    New-Item -ItemType Directory -Force -Path $d | Out-Null
    $f = "$d\authorized_keys"
    if (@(Get-Content $f -ErrorAction SilentlyContinue) -notmatch '^\s*#' | Select-String -SimpleMatch -CaseSensitive -Quiet 'KEY-OF-STEP-1') {
      'This key is already there: it was not added again.'
    } else {
      Add-Content -Path $f -Value '', 'ssh-ed25519 KEY-OF-STEP-1 underswell-office' -Encoding ascii
    }
    Select-String -Path $f -SimpleMatch -CaseSensitive 'KEY-OF-STEP-1' | ForEach-Object Line

- Lo que debe ver: la línea del paso 1, mostrada otra vez.
- Si no la ve: si dice que el acceso fue denegado, probablemente no es el PowerShell correcto: lea el texto de arriba del bloque.

### Paso 3 cuando el usuario es administrador

En el mismo PowerShell abierto como administrador. Agrega la línea pública a la lista de los administradores y deja que solo los administradores y el sistema la cambien.

    $f = 'C:\ProgramData\ssh\administrators_authorized_keys'
    if (@(Get-Content $f -ErrorAction SilentlyContinue) -notmatch '^\s*#' | Select-String -SimpleMatch -CaseSensitive -Quiet 'KEY-OF-STEP-1') {
      'This key is already there: it was not added again.'
    } else {
      Add-Content -Path $f -Value '', 'ssh-ed25519 KEY-OF-STEP-1 underswell-office' -Encoding ascii
    }
    Select-String -Path $f -SimpleMatch -CaseSensitive 'KEY-OF-STEP-1' | ForEach-Object Line
    icacls.exe $f /inheritance:r /grant:r '*S-1-5-32-544:F' /grant:r '*S-1-5-18:F'
    icacls.exe $f

- Lo que debe ver: la línea del paso 1 y después los permisos del archivo: exactamente dos entradas, Administradores y SYSTEM.
- Si no la ve: si dice que el acceso fue denegado, probablemente no es el PowerShell correcto. Si aparece otro nombre, pida ayuda a quien administra esa computadora.

## Paso 4, para todos los sistemas: probar desde este servidor

En este servidor, con la cuenta que ejecuta Underswell. Entra solo con esa clave y pregunta a la otra computadora quién es usted. La primera vez muestra una huella: escriba yes solo si es la misma que mostró "activar SSH".

    if ssh-keygen -y -P '' -f '/home/underswell/.ssh/machines' > /dev/null; then
      ssh -F /dev/null -i '/home/underswell/.ssh/machines' -o IdentitiesOnly=yes -o IdentityAgent=none -o PreferredAuthentications=publickey 'maria@192.168.1.20' whoami
    else
      echo 'Stopped: this server cannot read the key file. Check its path.'
    fi

- Lo que debe ver: el nombre del usuario de la otra computadora (en Windows, precedido por el nombre de la computadora), sin que pida contraseña. Siga con el paso 5.
- Si no lo ve: sin respuesta, "timed out" o "refused": la computadora está apagada, SSH no está activado o un cortafuegos lo impide. "Permission denied": no se aceptó la clave o el usuario es otro.

## Paso 5: agregar su proyecto

En este servidor. Esto guarda en un archivo aparte la huella de la otra computadora, tal como quedó en el paso 4:

    ssh-keygen -F '192.168.1.20' > '/home/underswell/.ssh/machines.known_hosts'

Con otro puerto, escriba '[192.168.1.20]:2222' en vez de '192.168.1.20'. Después agregue el proyecto:

    underswell project add --open --on 'maria@192.168.1.20' --key '/home/underswell/.ssh/machines' --known-hosts '/home/underswell/.ssh/machines.known_hosts' office-project /path/to/project

- Lo que debe ver: un aviso de que los comandos del proyecto se ejecutan en esa máquina, después "added:" y el trabajo del agente.
- Si no lo ve: "did not answer by ssh" significa que el paso 4 todavía no funciona.

En esa máquina los servidores externos NO quedan aislados: los comandos del proyecto llegan a todo lo que esa máquina alcance. La clave se copia a un volumen de Docker de este servidor para que el agente pueda usarla. En un proyecto así
Underswell no compara las pruebas con el commit anterior.
