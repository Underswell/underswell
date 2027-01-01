# Primeros pasos con la consola web: dos ejemplos en Python

[English](../en/first-steps-python.md)

Aquí va a pedir un cambio, revisar el código y la prueba, y encontrar el commit aprobado en su carpeta.
Si es la primera vez que usa Underswell, empiece por la tienda de ejemplo.

- **[Ejemplo A](#ejemplo-a-un-proyecto-nuevo)**. Con tres archivos pequeños, tiene lo necesario para agregar
  un descuento porcentual a una tienda.
- **[Ejemplo B](#ejemplo-b-un-proyecto-que-usted-ya-tiene)**. Trabaje con su propio proyecto, su historial de Git y sus pruebas.

## Empiece aquí: seis pasos

Primero [instale Underswell](../../README.es.md#instalación). Luego siga los seis pasos en orden. Espere a que
termine cada comando antes de continuar.

**1. Arrancar Underswell**

    underswell up

Cuando termina, su última línea es una dirección.

**2. Crear su cuenta en el navegador.** Abra esa dirección. Elija una contraseña de al menos 12 caracteres y
escríbala dos veces. Su usuario es `underswell`. Anote los dos.

La dirección sirve una sola vez, durante una hora; `underswell up` da una nueva. Si usted ya tenía una cuenta,
conserva su usuario y su contraseña. Si prefiere la terminal: `underswell enroll`.

**3. Conectar un proveedor de IA.** Elija uno de los cuatro proveedores (`claude`, `codex`, `opencode` o `copilot`). En el ejemplo usamos Claude.

    underswell login claude

**4. Crear un proyecto pequeño para probar.** Copie todo junto:

    mkdir -p ~/my-shop
    cd ~/my-shop

    cat > shop.py <<'EOF'
    def total(prices):
        return sum(prices)
    EOF

    cat > test_shop.py <<'EOF'
    from shop import total


    def test_total_adds_the_prices():
        assert total([10, 20]) == 30
    EOF

    echo pytest > requirements.txt

**5. Entregárselo a Underswell.** Tarda unos minutos. Si le pregunta algo,
responda después del signo `>`. Cuando vea `registered:`, pulse Enter y ya salió.

    underswell project add --open my-shop ~/my-shop

**6. Abrir la consola en su navegador:** `http://127.0.0.1:7421/app/`

Inicie sesión con su usuario y su contraseña. Si dejó abierta la página del paso 2, ella avanza sola cuando el
proyecto queda agregado.

¿Listo para agregar el descuento? [Vaya directamente al paso A4](#a4-pedir-el-primer-cambio).
Si quiere entender qué sucede en cada paso, siga leyendo.

## La idea de fondo: primero la prueba

Su tienda ya suma los precios. ¿Qué debería pasar si un cliente tiene un descuento? Basta con describir el
resultado esperado en una frase. «Con precios de 60 y 40 y un descuento del 10 %, el total es 90».

Usted aporta el ejemplo. Los agentes escriben la prueba y el código. Cada tarea de esta guía sigue las tres
etapas del **desarrollo guiado por pruebas (TDD)**.

1. **Red (rojo).** La prueba nueva tiene que fallar con el proyecto original. Si ya pasaba, ¿cómo sabría si
   detectaba la falta del descuento?
2. **Green (verde).** El agente agrega el descuento y la prueba tiene que pasar.
3. **Refactor (refactorización).** El agente ordena el código y las pruebas deben seguir pasando.

Underswell ejecuta las pruebas por su cuenta en cada etapa. Al revisar el resultado, podrá comparar las
ejecuciones y leer qué comprobó realmente la prueba.

## Cinco palabras para empezar

| Palabra | Qué significa aquí |
|---|---|
| Proyecto | Una carpeta con su código. |
| Agente | La inteligencia artificial que hace el trabajo. Trabaja en una copia, dentro de un contenedor. |
| Tarea | Un cambio que usted pide, con una prueba que muestra que funciona. |
| Candidato | El cambio terminado, que espera su decisión. |
| Land | Poner el cambio aprobado en su rama. Es un botón. |

## Los proveedores

El proveedor es quien pone la inteligencia artificial. Hay cuatro. La [guía de instalación](install.md) explica cada comando.

| Comando | Qué necesita | Sirve para esta guía |
|---|---|---|
| `underswell login claude` | Una cuenta de Claude | Sí |
| `underswell login codex` | Una cuenta de ChatGPT (Codex) | Sí |
| `underswell login opencode` | Una clave de OpenCode | Sí |
| `underswell login copilot` | Una cuenta de GitHub Copilot y un token | Sí |

Con uno alcanza.

**OpenCode**: elija OpenCode en la lista que aparece y pegue allí su clave. La clave queda en un volumen de Docker en su
máquina. Para elegir su modelo, vea [la guía de instalación](install.md#5-su-proveedor).

**GitHub Copilot**: le pide pegar un token. La [guía de instalación](install.md#github-copilot) muestra cómo crearlo.

La terminal se usa para agregar un proyecto. Lo demás se hace en el navegador.

## Abrir la consola

Es la web que viene con la instalación ([guía de instalación](install.md#4-la-consola-web)).

1. Abra esta dirección en su navegador: `http://127.0.0.1:7421/app/`
2. Elija su idioma, English o Español. Esta guía usa los nombres en español.
3. Escriba su **Usuario** y su **Contraseña**, los del paso 2. Pulse **Iniciar sesión**.
4. Mire el menú de la izquierda:

| Menú | Para qué sirve |
|---|---|
| **Tareas** | Pedir un cambio, seguirlo y decidir. |
| **Proyectos** | Ver sus proyectos y hablar con el agente de cada uno. |
| **Operaciones** | Ver el estado de la instalación y elegir los modelos. |
| **Reportes** | Ver tiempos y resultados. |
| **Mi perfil** | Cambiar el idioma y el tema claro u oscuro. |

---

# Ejemplo A: un proyecto nuevo

Va a hacer una tienda muy pequeña: un archivo que suma precios. Después va a pedir un descuento.

## A1. Crear la carpeta

Si siguió los seis pasos del principio, A1 y A2 ya están hechos: pase a [A3](#a3-verlo-en-la-consola).

Copie estas líneas en una terminal:

    mkdir -p ~/my-shop
    cd ~/my-shop

    cat > shop.py <<'EOF'
    def total(prices):
        return sum(prices)
    EOF

    cat > test_shop.py <<'EOF'
    from shop import total


    def test_total_adds_the_prices():
        assert total([10, 20]) == 30
    EOF

    echo pytest > requirements.txt

Ahora tiene tres archivos: el programa, su prueba y la lista de lo que necesita. No hace falta instalar paquetes de
Python ni ejecutar `git init`.

## A2. Entregar el proyecto a Underswell

    underswell project add --open my-shop ~/my-shop

El primer `my-shop` es el nombre que usted elige: letras minúsculas, cifras y guiones. Después va la carpeta.

Ahora espere. El agente lee el proyecto y anota cómo se ejecuta. Después Underswell repite esos pasos en un
contenedor nuevo para comprobarlos. Con este ejemplo tardó unos dos minutos y medio. Si el agente pregunta algo,
responda después del signo `>`. Puede preguntarle si esto es una biblioteca o una aplicación; conteste:

    Es una biblioteca de Python, sin aplicación. Lo que se ejecuta son sus pruebas, con pytest.

Ese `>` no es la terminal: lo que escriba ahí le llega al agente. Cuando ya vea `registered:`, pulse Enter con la
línea vacía para salir. Solo entonces vuelva a escribir órdenes como `underswell up`.

Salió bien si ve líneas como estas (la terminal habla en inglés):

    running: Underswell repeated the project's commands in a new container and they worked
    git: /home/you/my-shop had no repository; made one with one first commit
    registered: my-shop refs/heads/main 0591676... /home/you/my-shop

La última es la importante: `registered:` quiere decir que ya puede crear tareas.

## A3. Verlo en la consola

1. Pulse **Proyectos** en el menú.
2. Busque `my-shop`. Dice **Funciona** y, más abajo, **Las tareas trabajan aquí**.
3. Pulse su nombre. Verá la conversación con el agente y lo último que hizo Underswell.

## A4. Pedir el primer cambio

1. Pulse **Tareas** en el menú.
2. Pulse **Crear tarea**.
3. En **¿Qué quieres hacer?** elija **Crear o corregir algo**.
4. Está en el **Paso 1 de 2**. Complételo así:

| Campo | Escriba esto |
|---|---|
| **Nombre de la tarea (opcional)** | `Descuento en porcentaje` |
| **¿Qué debe cambiar?** | `Agrega a shop.py una función total_with_discount(prices, percent). Devuelve el total de los precios menos ese porcentaje. La función total queda como está.` |
| **¿Cómo sabrás que funciona?** | `Con precios 60 y 40 y un descuento de 10 por ciento, el resultado es 90.` |

5. Pulse **Continuar a configurar las pruebas**. Está en el **Paso 2 de 2**:

| Campo | Escriba esto |
|---|---|
| **Nuevo archivo de prueba** | `test_discount.py` |
| **Prueba requerida** | `test_ten_percent_off` |

6. En **¿Cómo debe empezar esta tarea?** deje **Ejecutar de forma independiente**.
7. No abra **Opciones avanzadas**.
8. Pulse **Crear tarea**.

Aquí empieza el TDD: su ejemplo, 60 y 40 con 10 por ciento da 90, se convierte en la prueba. Usted solo elige el
nombre, y el agente la escribe. En Python ese nombre empieza con `test_`,
y el del archivo también.

## A5. Esperar

La página de la tarea muestra cómo va. Puede cerrar el navegador: el trabajo sigue. Este ejemplo tardó unos tres
minutos.

| Usted ve | Qué significa |
|---|---|
| **En cola** | Espera su turno. |
| **En ejecución** | Los agentes están trabajando. |
| **En verificación** | Underswell ejecuta las pruebas por su cuenta. |
| **Pendiente de revisión** | Está lista. Ahora le toca a usted. |
| **Fallida** | No pasó las comprobaciones. En su carpeta no cambió nada. Vea [Si la tarea falla](#si-la-tarea-falla). |

Mientras tanto se dan los tres pasos. En **Red**, `test_ten_percent_off` falla, porque la función todavía no existe. En
**Green**, el agente escribe `total_with_discount` y la prueba pasa. En **Refactor**, ordena el código. Si la prueba
nueva no falla en Red, la tarea se detiene: esa prueba no demostraría nada.

### Si la tarea falla

Puede pasar, y su carpeta sigue igual: una tarea que falla no cambia nada.

1. Pulse **Tareas** y luego el nombre de la tarea. Arriba dice **Fallida**.
2. Baje hasta **Flujo de trabajo**. Ahí está cada agente con su resultado. En el último que falló, pulse **Ver ejecución**.
3. Lea el motivo, que sale junto al resultado, y búsquelo aquí. Los motivos aparecen en inglés:

| El motivo dice | Qué pasó | Qué hacer |
|---|---|---|
| `the command for the new test ends with 0 without the change` | La prueba nueva ya pasaba antes del cambio. | Pida algo que hoy falte, o elija otro nombre de prueba. |
| `the command for the new test ends with ...` | La prueba sigue fallando después del cambio. | Pida menos, o dé un ejemplo más claro con valores reales. |
| `broken by the change` | Se rompieron pruebas que antes pasaban. | Diga en el pedido qué debe quedar igual. |
| `Underswell could not run the test` | El proyecto no se pudo preparar. | Ejecute `underswell project open my-shop`, cuente al agente qué falló y espere a que termine. |
| `no candidate` | El agente no terminó su trabajo. | Ejecute `underswell status`. Si su proveedor pide iniciar sesión otra vez, hágalo. |

4. Vuelva a la tarea y pulse **Crear una tarea corregida**, arriba a la derecha. El formulario se abre con su pedido anterior. Cambie lo que
   haga falta y créela.

¿Falla otra vez? Haga el pedido más pequeño: una sola función y un solo ejemplo. Si aun así no sale,
[infórmelo](../../CONTRIBUTING.es.md) con el motivo de esa ejecución y lo que muestran `underswell version` y
`underswell status`. Quite antes contraseñas y claves.

**¿La lista de Tareas está vacía?** Entonces no falló una tarea, sino el paso A2. Ejecute `underswell project open my-shop`,
conteste al agente y espere la línea `registered:`.

## A6. Leer el cambio

1. Cuando la tarea diga **Pendiente de revisión**, ábrala.
2. Pulse **Revisar candidato**.
3. Mire **Archivos modificados**. Abra cada archivo y lea sus líneas. Aquí se esperan dos: `shop.py`, con la función
   nueva, y `test_discount.py`, con la prueba nueva.
4. Mire **Evidencia**. Es la demostración del TDD: la prueba falló en Red y pasó en Green y en Refactor.
5. Mire **Criterio de aceptación**. Es lo que usted pidió. ¿Es lo que hace el cambio?

En nuestra prueba el cambio fue este. El suyo puede usar otras palabras. Las líneas con `+` son nuevas:

       def total(prices):
           return sum(prices)
    +
    +
    +  def total_with_discount(prices, percent):
    +      subtotal = total(prices)
    +      return subtotal - subtotal * percent / 100

    +  from shop import total_with_discount
    +
    +
    +  def test_ten_percent_off():
    +      assert total_with_discount([60, 40], 10) == 90

Tres buenas preguntas antes de seguir:

- ¿Hace lo que pedí?
- ¿Toca algo que no pedí?
- ¿La prueba lo comprueba de verdad? Aquí tiene que comparar con 90.

## A7. Decidir

1. Pulse **Continuar a la decisión**.
2. Elija **Aprobar candidato** o **Rechazar candidato**. Puede escribir un motivo, pero no es obligatorio.
3. Pulse **Confirmar aprobación** o **Confirmar rechazo**.

Se decide una sola vez: una decisión no se puede deshacer. Si rechaza, su carpeta queda como estaba.

## A8. Ponerlo en su rama

Aprobar todavía no cambia su carpeta. La tarea dice ahora **Aprobada, pendiente de Land**.

1. Pulse **Solicitar Land**.
2. Espere hasta ver **Cambio incorporado**.

## A9. Encontrarlo en su carpeta

    cd ~/my-shop
    git log --oneline -3
    cat shop.py
    python3 -B -c "from shop import total_with_discount; print(total_with_discount([60, 40], 10))"

La última línea muestra 90 (o `90.0`). Ese es su primer cambio.

Si el commit nuevo no está, ejecute `underswell status`. Le dice por qué y qué comando ejecutar. Pasa, por ejemplo,
cuando usted cambió la misma carpeta mientras tanto.

---

# Ejemplo B: un proyecto que usted ya tiene

Use un proyecto suyo, o este pequeño. Saluda a las personas, y tiene historial de Git y pruebas.

## B1. Primero, mirar la carpeta

    cd ~/greeter
    git status
    git branch --show-current

- Si `git status` muestra cambios suyos, haga antes un commit con ellos. Así siempre podrá distinguir su trabajo del
  trabajo del agente.
- La rama que ve es la rama en la que va a trabajar Underswell.

Si no tiene un proyecto a mano, haga este:

    mkdir -p ~/greeter/src/greeter ~/greeter/tests
    cd ~/greeter

    cat > pyproject.toml <<'EOF'
    [build-system]
    requires = ["setuptools"]
    build-backend = "setuptools.build_meta"

    [project]
    name = "greeter"
    version = "0.1.0"

    [project.optional-dependencies]
    test = ["pytest"]

    [tool.setuptools.packages.find]
    where = ["src"]
    EOF

    echo 'from .text import greet' > src/greeter/__init__.py

    cat > src/greeter/text.py <<'EOF'
    def greet(name):
        return "Hello, " + name + "!"
    EOF

    cat > tests/test_text.py <<'EOF'
    from greeter import greet


    def test_greet_says_the_name():
        assert greet("Ana") == "Hello, Ana!"
    EOF

    printf '__pycache__/\n*.egg-info/\n' > .gitignore

    git init -b main .
    git add -A
    git commit -m "Start greeter"

## B2. Pensar en las contraseñas y los servidores

Hágalo con cada proyecto real:

- Su código se envía al proveedor que usted conectó.
- Se usan las claves y contraseñas que están en los archivos del proyecto.
- Los servidores externos que nombra la configuración del proyecto, como una base de datos, quedan desconectados. La
  opción `--real-services` deja que el proyecto llegue a ellos, y entonces lo que el agente hace allí es real.

`greeter` no tiene nada de esto.

## B3. Entregar el proyecto a Underswell

    underswell project add --open greeter ~/greeter

Sus archivos y su historial quedan como están. Usted no escribe ninguna configuración: el agente lee
`pyproject.toml` y sus pruebas para averiguar cómo se ejecuta el proyecto.

Un proyecto grande tarda más, porque hay que descargar sus paquetes. Puede pulsar Ctrl-C: el trabajo sigue. Para
volver, ejecute `underswell project status greeter`.

Espere la línea que empieza con `registered:`.

## B4. Un proyecto a la vez

Las tareas trabajan en un solo proyecto: el último que usted agregó o abrió. En **Proyectos** es el que dice
**Las tareas trabajan aquí**. Para volver al otro, ejecute esto en una terminal:

    underswell project open my-shop

Para los pasos que siguen, `greeter` tiene que ser el que dice **Las tareas trabajan aquí**.

## B5. Si no conoce bien el proyecto

Puede preguntar antes de cambiar algo. Pulse **Tareas**, **Crear tarea** y elija **Entender el proyecto**. Lee el
proyecto, ejecuta sus pruebas y escribe un informe. No cambia su código. Si dice
**No disponible en esta instalación**, siga con el paso siguiente.

## B6. Pedir un cambio

Pulse **Tareas**, **Crear tarea**, **Crear o corregir algo**.

**Paso 1 de 2**:

| Campo | Escriba esto |
|---|---|
| **Nombre de la tarea (opcional)** | `Saludo en español` |
| **¿Qué debe cambiar?** | `greet acepta un segundo valor opcional: language. Con "es" el saludo es en español. Sin él, todo queda como hoy.` |
| **¿Cómo sabrás que funciona?** | `greet("Ana", language="es") devuelve "¡Hola, Ana!" y greet("Ana") sigue devolviendo "Hello, Ana!".` |

**Paso 2 de 2**:

| Campo | Escriba esto |
|---|---|
| **Nuevo archivo de prueba** | `tests/test_language.py` |
| **Prueba requerida** | `test_greets_in_spanish` |

Pulse **Crear tarea**.

Dos cosas son distintas del Ejemplo A:

- La ruta empieza en la carpeta principal del proyecto. Sus pruebas están en `tests/`, así que se escribe
  `tests/test_language.py`.
- Se dice qué no debe cambiar. En un proyecto existente, el TDD también protege lo que ya tiene: se ejecutan además
  las pruebas que usted ya tenía. Si el cambio rompe alguna, la
  tarea no pasa.

## B7. Leer, decidir, Land

Son los mismos pasos del Ejemplo A:

1. Cuando diga **Pendiente de revisión**, abra la tarea y pulse **Revisar candidato**.
2. Lea **Archivos modificados**. Aquí se esperan dos: `src/greeter/text.py` y `tests/test_language.py`. En un proyecto
   suyo, mire también si cambió alguna prueba que ya tenía.
3. Pulse **Continuar a la decisión**, elija **Aprobar candidato** y pulse **Confirmar aprobación**.
4. Pulse **Solicitar Land** y espere **Cambio incorporado**.
5. En su carpeta, ejecute `git log --oneline -3` y `git show`.

## B8. Cuando usted hace commits

Puede seguir trabajando en la misma carpeta. Después de sus propios commits, avísele a Underswell antes de crear una
tarea:

    underswell project sync

---

# Otra manera: hablar con el agente

En **Proyectos**, abra su proyecto. En **Tu mensaje para el agente** escriba lo que quiere con sus palabras y pulse
**Enviar**. Por ejemplo:

> Agrega una función goodbye(name) que devuelva "Goodbye, NOMBRE!" con el nombre en lugar de NOMBRE, y una prueba.

El agente lo hace y responde ahí mismo. Underswell repite los comandos del proyecto para comprobar el trabajo.

**Esta manera es distinta: no hay aprobación, y la prueba no tiene que ir primero.** Cuando el trabajo pasa, Underswell lo guarda como un commit en su
carpeta. En nuestra prueba cambió tres archivos y tardó un minuto y medio.

| Use | Cuándo |
|---|---|
| Una tarea | Quiere TDD y leer el cambio antes de que entre en su proyecto. |
| La conversación | El proyecto todavía no funciona, tiene una pregunta o es algo pequeño. |

Dos reglas cuando use las dos maneras:

- Si una tarea de este proyecto espera su decisión, termínela antes: apruebe y pida Land, o rechace. Un cambio por
  conversación mueve su rama, y entonces Land puede rechazar la tarea.
- Después de un cambio por conversación, ejecute `underswell project sync` antes de crear la próxima tarea.

---

# Si algo sale mal

Nada de una tarea entra en su rama hasta que usted la aprueba y pulsa **Solicitar Land**. Una tarea que falla no
cambia su carpeta.

| Usted ve | Qué hacer |
|---|---|
| El proyecto dice **No funciona** | Ábralo en **Proyectos** y lea la conversación. Dígale al agente qué falta. |
| El proyecto dice **Te pregunta** | Ábralo y responda la pregunta. |
| No aparece la línea `registered:` | Ejecute `underswell project open my-shop` con el nombre de su proyecto y lea lo que dice. |
| La tarea dice **Fallida** | Vea [Si la tarea falla](#si-la-tarea-falla). |
| La prueba nueva ya pasaba antes del cambio | La función ya existía, o el nombre es el de una prueba vieja. Elija un nombre nuevo. |
| **Underswell está ocupado con otro trabajo** | Hay otra tarea en marcha. Su borrador sigue ahí. Inténtelo más tarde. |
| **La rama del proyecto cambió** | Pulse **Usar la base más reciente**. Si usted hizo commits, ejecute antes `underswell project sync`. |
| **Land rechazado** | Su rama cambió mientras tanto. Ejecute `underswell project sync` y cree la tarea otra vez. |
| El cambio no está en su carpeta | Ejecute `underswell status`. Muestra el comando que hace falta. |
| **Demasiados intentos de inicio de sesión** | Espere 5 minutos. |

# Cómo pedir bien

- Pida una sola cosa. Si es algo grande, haga varias tareas pequeñas, una después de otra.
- Dé un ejemplo con valores reales: "60 y 40 con 10 por ciento da 90".
- Diga qué tiene que quedar igual.
- Elija un nombre de prueba que diga qué comprueba: `test_ten_percent_off` es mejor que `test_1`.

Hay más sobre esto en [Escribir una tarea](writing-a-task.md).

# Todo en una página

1. `underswell project add --open NOMBRE CARPETA`, y espere `registered:`.
2. Consola: **Tareas**, **Crear tarea**, **Crear o corregir algo**.
3. Diga qué debe cambiar y dé un ejemplo del resultado.
4. Elija el archivo y el nombre de la prueba. **Crear tarea**.
5. Espere **Pendiente de revisión**.
6. **Revisar candidato**: léalo todo.
7. **Continuar a la decisión**, **Aprobar candidato**, **Confirmar aprobación**.
8. **Solicitar Land**, y espere **Cambio incorporado**.
9. `git log` en su carpeta: ahí está.

## Lo que sigue: Bosun

Para que las tareas salgan una tras otra por sí solas, siga con [Primeros pasos con Bosun](first-steps-bosun.md).
