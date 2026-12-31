# Más personas: usuarios, correo y quién hizo qué

[English](../en/people.md)

Puede compartir una instalación de Underswell sin compartir su contraseña. Cada persona entra con su propio
usuario y contraseña. Así puede consultar quién hizo cada cambio en la consola.

> **Invite solo a personas de confianza que puedan administrar la instalación.** No hay roles de usuario.
> Todos pueden invitar y quitar personas, cambiar los ajustes, configurar el correo, pedir trabajo y tomar decisiones.

La primera cuenta tiene tres particularidades.

- Nadie puede quitarla.
- Solo se puede generar un enlace para cambiar su contraseña desde la máquina de Underswell o mediante
  **Olvidé mi contraseña**.
- Es la única que puede escribirle a [Bosun](bosun.md) en la consola.

Si la otra persona usa una computadora distinta, [prepare el acceso a la consola](#cómo-llega-a-la-consola)
antes de enviarle la invitación.

## Invitar a una persona

1. Abra **Usuarios** en la consola y pulse **Invitar**.
2. Elija un nombre de usuario con letras minúsculas, números, puntos, guiones bajos o guiones. El correo es opcional.
3. Escriba **su propia contraseña** y pulse **Crear enlace**.

**Copie el enlace ahora.** Solo se muestra una vez, caduca a las 24 horas y se puede usar una sola vez.
Envíeselo a la persona que invitó. Si configuró el correo e indicó una dirección, Underswell también le envía
el enlace por correo y le informa si pudo enviarlo.

Al abrir el enlace, la persona verá su nombre y quién la invitó. En cuanto elija su contraseña, podrá entrar.
Si tiene una dirección y el correo está configurado, recibirá un segundo enlace para confirmarla.

## Cómo llega a la consola

### En la computadora de la persona invitada

La consola solo escucha en la máquina donde se ejecuta Underswell. Una vez preparado el servidor como se
explica más abajo, sustituya `DIRECCION` por su dirección. Abra el túnel SSH, déjelo abierto y luego abra
el enlace de invitación.

    ssh -N -L 7421:127.0.0.1:7421 uwpeople@DIRECCION

Los números son el puerto de su consola (`underswell status` lo muestra), y debe estar libre en la otra computadora.

### En el servidor Linux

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

- **Sin correo**, abra **Usuarios** y pulse **Enlace para otra contraseña** junto al nombre de la persona.
  Envíele el enlace. Solo funciona una vez y caduca en una hora.
- **Con correo**, la persona pulsa **Olvidé mi contraseña** en la página de entrada. Solo recibirá el enlace
  si ya confirmó su dirección. La página responde lo mismo exista o no la cuenta.
- **Desde la máquina de Underswell**, ejecute `underswell password-link` para la primera cuenta o
  `underswell password-link --user NOMBRE` para otra.

## Configurar el correo

El correo es opcional. Si omite este paso, podrá copiar y enviar usted mismo los enlaces de invitación
y de cambio de contraseña.

Para usar Gmail, active la verificación en dos pasos en su cuenta de Google y cree una contraseña de aplicación.
En la consola de Underswell, abra **Operaciones**, entre en **Correo** y elija **Usuario y contraseña**.
Complete los campos con los siguientes valores.

| Campo | Valor |
|---|---|
| Servidor | `smtp.gmail.com` |
| Puerto | `587` |
| Cifrado | `STARTTLS` |
| Usuario | su dirección de Gmail completa |
| Contraseña | `(su contraseña de aplicación)` |
| De | la misma dirección |

Escriba **su contraseña de Underswell** y pulse **Guardar**. En **Enviar una prueba**, indique la dirección
de destino, envíe el mensaje y revise ese buzón. Si el envío falla, la página indica en qué paso se detuvo.

También puede usar Microsoft 365, otros servicios de correo o el servidor de su empresa.
**Su proveedor de correo recibe el mensaje completo, incluidos los enlaces.**

Para usar **Olvidé mi contraseña** con su propia cuenta, agregue su dirección en **Mi perfil**. Abra el enlace
que reciba y pulse **Confirmar**.

## Quién hizo qué

Abra **Usuarios** y pulse **Quién hizo qué**. Puede buscar en el registro o filtrarlo por persona. Desde la
consola nadie puede modificar ni borrar las entradas.

Quedan fuera del registro los mensajes enviados a un proyecto y las operaciones que se detienen mediante un
comando en la máquina.

## Quitar a una persona

En **Usuarios**, pulse **Quitar**. Underswell cierra las sesiones de esa persona e invalida sus enlaces y
llaves de acceso. Su actividad queda en el registro y su nombre de usuario no se puede volver a usar.

**El acceso por SSH se administra por separado.** Quite también su llave pública de `authorized_keys`.
