# Más personas: usuarios, correo y quién hizo qué

[English](../en/people.md)

Varias personas pueden usar una misma instalación, cada una con su nombre y su contraseña. No hay roles: todos pueden
invitar, quitar, cambiar los ajustes, configurar el correo, pedir trabajo y decidir. La primera cuenta tiene tres
diferencias: no se puede quitar, el enlace para darle otra contraseña solo lo hacen la máquina u "Olvidé mi
contraseña", y solo ella puede escribir en el chat de la consola que le planifica el trabajo. Invite solo a personas
a quienes usted les confíe todo eso.

## Invitar a una persona

En la consola abra **Usuarios**, pulse **Invitar**, escriba un nombre de usuario (minúsculas, números, ".", "_" y
"-"), el correo de la persona si quiere, y la contraseña de usted. Pulse **Crear enlace**.

El enlace sirve una sola vez, durante 24 horas, y se muestra una sola vez: cópielo y envíelo usted. Con el correo
configurado y una dirección escrita, Underswell además lo envía por correo y le dice cómo terminó el envío.

**Lo que ve la persona:** una página que la saluda por su nombre, dice quién la invitó y le pide elegir su
contraseña. Con eso ya está dentro. Si hay correo configurado y tiene dirección, un segundo enlace le pide
confirmarla.

## Cómo llega a la consola

La consola escucha solo en la máquina donde corre Underswell. Quien está en otra computadora abre primero un túnel
SSH, lo deja abierto y después abre el enlace:

    ssh -N -L 7421:127.0.0.1:7421 uwpeople@DIRECCION

Los números son el puerto de su consola (`underswell status` lo muestra), y debe estar libre en la otra computadora.

No le dé su propia cuenta de la máquina: con ella puede hacer todo lo que usted puede. En Linux con OpenSSH, cree una
cuenta que solo abre el puerto de la consola:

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

Después agregue la llave pública de cada persona, una línea por persona, con la llave de ella en lugar de esta:

    echo 'ssh-ed25519 (su llave pública) ana' | sudo tee -a /home/uwpeople/.ssh/authorized_keys

## Alguien olvidó su contraseña

- **Sin correo:** en **Usuarios**, **Enlace para otra contraseña** junto a su nombre. Sirve una sola vez, durante
  1 hora.
- **Con correo:** la persona pulsa **Olvidé mi contraseña** en la página de entrada. El enlace llega solo si su correo
  está confirmado. La página responde lo mismo exista o no la cuenta.
- **La primera cuenta**, en la máquina: `underswell password-link`. Para otra cuenta:
  `underswell password-link --user NOMBRE`.

## Configurar el correo

El correo es opcional: todo lo demás funciona sin él. Como ejemplo, con una cuenta de Gmail: en su cuenta de Google
active la verificación en dos pasos y cree una contraseña de aplicación. Después, en la consola, abra
**Operaciones**, **Correo**, elija **Usuario y contraseña** y escriba:

| Campo | Valor |
|---|---|
| Servidor | `smtp.gmail.com` |
| Puerto | `587` |
| Cifrado | `STARTTLS` |
| Usuario | su dirección de Gmail completa |
| Contraseña | `(su contraseña de aplicación)` |
| De | la misma dirección |

Escriba su contraseña de Underswell y pulse **Guardar**. Luego, en **Enviar una prueba**, escriba una dirección y
envíela; revise ese buzón. Si no sale, la página dice en qué paso se detuvo. Hay otras opciones para servicios de
correo, Microsoft 365 y el servidor de una empresa. El servicio que lleva su correo recibe cada mensaje entero, con
los enlaces.

Para que "Olvidé mi contraseña" le sirva a usted, agregue su correo en **Mi perfil**, abra el enlace que le llegue y
pulse **Confirmar**.

**Sin correo configurado,** no se envía nada: usted copia cada enlace de invitación o de contraseña y lo envía.

## Quién hizo qué

En **Usuarios**, abra **Quién hizo qué**. Muestra lo que se hizo aquí y quién lo hizo; puede elegir una persona o
buscar. Desde la consola nadie puede cambiarlo ni borrarlo. Lo que se dice a un proyecto y lo que se detiene con un
comando en la máquina no aparece.

## Quitar a una persona

En **Usuarios**, **Quitar**. Se cierran sus sesiones, sus enlaces y sus llaves de acceso dejan de servir, y lo que
hizo queda en el registro. Su nombre de usuario no se puede volver a usar. Quitarla no cierra la entrada por SSH:
quite también su línea de `authorized_keys`.
