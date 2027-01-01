# Primeros pasos con Bosun

[English](../en/first-steps-bosun.md)

En [Primeros pasos con la consola web](first-steps-python.md) usted pidió un cambio y lo revisó.
Ahora le pedirá a Bosun dos cambios en un solo mensaje y comprobará ambos commits en `my-shop`.
No hace falta instalar nada más. Si comparte la instalación, use la primera cuenta para escribirle a Bosun.

## Qué es Bosun

Bosun se ocupa de las tareas de su lista una por una. Puede cerrar el navegador y volver más tarde a leer el informe.

- **Por defecto**, Bosun inicia la siguiente tarea, comprueba el cambio y lo incorpora si pasa las pruebas y se
  puede deshacer. Mientras haya actividad, recibirá un informe cada 30 minutos.
- **Antes de una acción irreversible**, Bosun siempre le pregunta. Nunca lee, muestra ni copia sus contraseñas.

## Empiece aquí: seis pasos

Siga los pasos en orden. Puede copiar los mensajes de ejemplo tal como aparecen.

**1. Abrir la página.** Entre a `http://127.0.0.1:7421/app/`, inicie sesión y pulse **Bosun** en el menú de la izquierda.

*Verá:* una conversación y, debajo, un cuadro que dice **Dígale a Bosun qué hacer o cómo trabajar**.

**2. Saludar.** Escriba esto y pulse Enter:

    ¿Qué hacemos?

*Verá:* Bosun le contesta. Las palabras pueden variar.

**3. Pedir dos cambios pequeños en un solo mensaje.** Copie todo junto:

    Agregue a shop.py una función count(prices) que devuelve cuántos precios hay, con la prueba nueva test_count.py::test_count_gives_how_many_prices. Después agregue una función cheapest(prices) que devuelve el precio más bajo, con la prueba nueva test_cheapest.py::test_cheapest_gives_the_lowest_price.

*Verá:* una respuesta corta y, por cada tarea anotada, una línea que empieza con `Agregado a la lista:`.

**4. Mirar cómo las hace, una tras otra.** No tiene que pulsar nada. Arriba de la página se ve en qué trabaja. Puede
cerrar el navegador: el trabajo sigue.

*Verá:* primero una tarea **En curso** y, cuando termina, empieza la otra.

**5. Leer su informe.** Está en **Último informe**, con tres columnas: **Trabajo**, **Estado** y **Resultado**.

*Verá:* cada tarea **Incorporado**, con un resultado como `31 correctas` (el número depende de sus pruebas). También puede
ver `Sin revisar: el disco (no se lee en esta versión).` Bosun le dice así lo que no revisó.

**6. Ver el cambio en su carpeta.** En la terminal:

    cd ~/my-shop
    git log --oneline -5
    cat shop.py

*Verá:* los commits nuevos, y en `shop.py` las funciones `count` y `cheapest`.

Si no están, ejecute `underswell status`: le dice por qué y qué comando ejecutar.

## Siete frases para probar

Escriba una a la vez en la conversación.

| Escriba | Qué pasa |
|---|---|
| `Informe cada hora.` | Pregunta si lo anota. Con `sí`, el informe pasa de cada 30 minutos a cada hora. |
| `Pregúnteme antes de incorporar algo.` | Desde ahí deja cada cambio listo y espera. Usted lo aprueba o lo rechaza en la página de esa tarea. |
| `Quite la regla de preguntarme antes de incorporar.` | Pregunta si lo anota. Con `sí`, vuelve a incorporar solo. |
| `Nunca toque la carpeta de pagos sin preguntarme.` | Anota una regla suya. |
| `¿Qué cambié?` | Le dice qué reglas cambió usted. |
| `pare` y luego `siga` | No empieza ni incorpora nada, hasta que usted diga que siga. |
| `¿Qué espera por mí?` | Le dice qué falta de su parte. Mire también **Esperando su respuesta**: ahí están todas. |

Cuando Bosun anota un cambio de regla, debajo de su respuesta aparece una línea que empieza con `Anotado:`.
Para quitar o cambiar una regla, dígale cuál. Si solo dice `Déjelo como estaba.`, le pregunta a qué se refiere.

## Cuando le pregunta algo

La pregunta aparece en la conversación y en **Esperando su respuesta**. Conteste `sí` o `no`, o explíquele con sus
palabras. Mientras espera, no se pierde nada.

Si aparta una tarea, la pregunta se ve así:

> Aparté «...»: (el motivo). ¿Vuelvo a escribir la tarea? Con «sí» la escribo de nuevo como una tarea nueva al final de
> la lista; con «no» queda así. Puede ver lo que pasó en la consola.

## Detenerlo

Escriba solo esta palabra:

    pare

*Verá:* `Me detengo: no empiezo ni incorporo nada hasta que usted diga que siga.`

¿Qué pasa con el trabajo?

- La tarea que ya está en marcha **no se corta**: llega a su fin.
- No empieza tareas nuevas ni incorpora nada nuevo.
- Si una incorporación ya se estaba escribiendo, no la interrumpe.
- La lista queda guardada.

Para seguir, escriba `siga`.

## Si algo sale mal

**"Todavía no está anotado: primero le pregunté."** No entendió todo de su mensaje y no adivina. Por ejemplo:

> Su mensaje no dice todo esto, así que pregunto antes. Lo anoto?

Lea la regla que le muestra. Si es la que usted quiere, conteste `sí`. Si no, conteste `no` y escríbala de nuevo.

**"No logré responder: la respuesta no tenía la forma pedida. No se cambió nada."** Escriba el mensaje otra vez,
más corto y con una sola cosa.

**"I got no answer for this message and its attempts are used up. Look at the sign-in and the limit of the role
"sounder", then write again. Nothing was changed."** (Lo vimos en inglés.) La inteligencia artificial no contestó.
Revise que su cuenta siga conectada (`underswell login claude`, `codex`, `opencode` o `copilot`) y que no haya llegado al límite
de su plan. Después escriba otra vez.

**"I see no record here of anything landed, so I can't tell you what landed last."** (En inglés.) No tiene el dato y
lo dice. Mire **Último informe**, o ejecute `git log --oneline -5` en su carpeta.

## Todo en una página

1. `http://127.0.0.1:7421/app/`, menú **Bosun**.
2. Escriba lo que quiere, con un ejemplo o el nombre de la prueba. Pueden ser varias cosas en un mensaje.
3. Las tareas salen una tras otra.
4. Lea **Último informe**.
5. `cd ~/my-shop` y `git log`: ahí está.
6. `pare` lo detiene; `siga` lo continúa.
7. Si le pregunta, conteste `sí` o `no`.
8. Para cambiar su manera de trabajar, dígaselo.
