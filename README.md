# UNOX

Juego de cartas en tiempo real para **2 a 12 jugadores** en el navegador. Crea una sala, comparte el enlace o juega contra bots. Cada jugador empieza con siete cartas. Gana quien vacía su mano, quien queda en pie o quien tiene la mano más pequeña cuando se acaba el tiempo.

[Cómo jugar](#cómo-jugar) · [Modos y reglas](#modos-y-reglas) · [Mesa y controles](#mesa-y-controles) · [Chat y voz](#chat-y-voz) · [Servidor y despliegue](#servidor-y-despliegue) · [Pruebas](#pruebas)

## Inicio rápido

Necesitas **Go 1.27.5 o posterior** y un navegador moderno. Desde la raíz del repositorio, en PowerShell, Linux o macOS, ejecuta lo siguiente.

```sh
go run ./cmd/avalancha -addr :8080
```

Abre [localhost:8080](http://localhost:8080), escribe tu nombre y pulsa **Jugar contra bots**. Para probar una sala con dos personas en un solo equipo, abre el enlace de invitación en otro perfil del navegador o en una ventana privada. Las pestañas del mismo perfil comparten sesión.

El primer arranque puede descargar módulos de Go. El servidor crea `avalancha.db` y aplica las migraciones de SQLite. Las plantillas, los estilos, los gráficos, los scripts y el audio van incluidos en el binario. No necesitas instalar Node.js ni un servidor de base de datos.

## Cómo jugar

### Crear una sala o unirse

1. Elige **Clásico** o **Extremo** y escribe un nombre de 1 a 16 caracteres. Se admiten letras de la A a la Z sin acentos, números, espacios, puntos, guiones y guiones bajos.
2. Abre **Más opciones de la sala** si quieres ajustar los tiempos, la capacidad o las reglas. Pulsa **Crear sala**.
3. Comparte el código de cinco caracteres o usa **Invitar amigos**. Al abrir un enlace como `/?code=ABCDE`, tus invitados ven el anfitrión, el modo, los jugadores y las plazas ocupadas. También pueden entrar desde **Unirme con código**.
4. En la sala de espera, el anfitrión puede cambiar la configuración, agregar bots y pulsar **Iniciar partida** cuando haya al menos dos jugadores. Los cambios se muestran a todos al instante.

**Jugar contra bots** crea la sala y empieza directamente con hasta tres bots. Si limitas la capacidad a dos, jugarás contra uno.

### Entrar como espectador y jugar la siguiente

Si llegas con la partida en marcha o en la pantalla de resultados, puedes mirar la mesa en vivo y leer el chat. Las manos son privadas. Mientras miras, no puedes jugar, votar, usar el micrófono ni mover los muñecos.

1. En la invitación, pulsa **Reservar plaza y entrar** o elige **Entrar a mirar**. Si ya estás mirando, pulsa **Jugar la siguiente** y confirma tu nombre y avatar.
2. Tu plaza queda reservada para el próximo reparto. Puedes usar **Cancelar reserva** antes de que la mesa alcance la mayoría.
3. Al empezar la siguiente partida, recibes tu mano y los controles de jugador en la misma sala. Las reservas se asignan en orden de llegada y se conservan si recargas la página.

El límite es de **12 plazas** entre jugadores, bots y reservas. Si se alcanza, puedes seguir mirando. Una reserva cancelada libera su plaza.

### Configuración de la sala

| Opción | Valores | Al crear la sala |
|---|---|---|
| Modo | Clásico o Extremo | Extremo |
| Capacidad inicial, incluidos los bots | De 2 a 12 | 6 |
| Duración de la partida | Sin límite, 5, 10, 15 o 20 minutos | 15 minutos |
| Tiempo por decisión | Sin límite, 15, 30 o 60 segundos | 30 segundos |
| Castigo por jugar fuera de turno | Devolver la carta y robar dos | Activado |
| 7 intercambia, 0 rota y ganar con especial | Se activan por separado en ambos modos | Desactivadas |

La sala se amplía automáticamente al entrar más personas en la espera o al incorporar reservas en el siguiente reparto. Por ejemplo, una sala configurada para cuatro pasa a seis al incorporar dos espectadores. Los bots solo ocupan plazas disponibles y la capacidad no puede bajar del número de jugadores sentados. El anfitrión puede cambiar el diseño de la mesa incluso durante la partida.

## Modos y reglas

| | Clásico | Extremo |
|---|---|---|
| Mazo | 108 cartas | 176 cartas |
| Números | 0 a 9 | 0 a 10 |
| Acciones de color | Salta, Reversa y Toma 2 | Las de Clásico más Toma 4, Tira un color y Salta a todos |
| Comodines | Cambiar color y Toma 4 | Reversa toma 4, Toma 6, Reversa toma 8, Toma 10 y Ruleta de color |
| Acumulación | Cualquier carta de robo sobre otra | Robo igual o mayor que el último apilado |
| Límite de cartas en mano | Sin límite de Piedad | Eliminación al llegar a 30 |

### Un turno normal

Juega una carta que coincida con el **color actual**, el **número** o el **tipo de acción** de la carta superior. También puedes usar un comodín. **Salta** deja sin turno al siguiente jugador. **Reversa** cambia el sentido de juego y, si solo quedan dos jugadores, te permite volver a jugar.

Si eliges **Robar**, tomas una carta. Si tu mano sigue sin tener una jugada válida, el turno pasa automáticamente. En caso contrario, puedes jugar una carta válida o pulsar **Paso**.

**Cuando hay un robo pendiente**, debes apilar otra carta de robo válida o llevarte el acumulado y perder el turno. Por ejemplo, si alguien juega un +2 y el siguiente responde con un +4, hay seis cartas pendientes. En Extremo puedes responder con otro +4 porque el mínimo lo fija la última carta. En Clásico también podrías responder con un +2. El **Historial** detalla quién aportó cada carta al acumulado.

### Cartas de Extremo

- **Tira un color** descarta también las demás cartas de ese color que tengas en la mano. Quedan debajo de la carta jugada.
- **Salta a todos** te da otro turno.
- **Reversa toma 4 y Reversa toma 8** invierten el sentido, suman al acumulado y te permiten elegir el color.
- **Ruleta de color** obliga al siguiente jugador a elegir un color y robar hasta encontrarlo. Los comodines no cuentan como coincidencia. Ese jugador conserva las cartas y pierde el turno. La ventana de resultado muestra el orden de salida y marca la última carta. Solo quien roba ve las caras. Los demás ven dorsos y pueden consultar el resumen en **Historial → Ver resultado**.
- **Piedad** se aplica con cualquier robo, incluso durante una ruleta o un castigo. Al llegar a 30 cartas sales de la ronda y tus cartas vuelven al fondo del mazo.

### Última carta y reglas opcionales

Cuando alguien queda con una carta, aparece un aviso de **¡UNO!** durante un máximo de cuatro segundos. El turno queda en espera. Los bots también participan.

- Si te queda una carta, pulsa **¡UNO!** o `U` antes que tus rivales.
- Si un rival pulsa primero, robas dos cartas. Si nadie pulsa, la partida sigue sin castigo.
- Si pulsas **¡UNO!** antes de que se abra el aviso, **tú robas dos cartas**. Este castigo es independiente del de jugar fuera de turno.

Con **7 intercambia**, quien juega un 7 elige con quién cambiar su mano completa. Con **0 rota**, todas las manos pasan al siguiente jugador en el sentido de juego. Sin esas opciones, el 7 y el 0 funcionan como números normales.

Por defecto, la última carta debe ser un número. Tampoco puedes usar **Tira un color** si dejaría tu mano vacía. Activa **Ganar con carta especial** para permitir esos finales.

### Relojes y desempates

El **tiempo por turno** se renueva con cada decisión, incluida la elección de color o de rival para un intercambio. El anillo del avatar indica el tiempo restante. En los últimos cinco segundos de tu turno suenan avisos si tienes los efectos activados.

Si se agota el plazo, pierdes el turno y robas una carta de castigo. Si había un acumulado pendiente, también lo robas. Si faltaba elegir color, el juego elige uno de los más frecuentes de tu mano. Si faltaba resolver un 7, se omite el intercambio. En la ruleta se elige un color al azar.

El **reloj de partida** se pausa durante los robos múltiples, 350 ms por carta hasta un máximo de seis segundos por robo. El plazo del turno se ajusta a esa pausa. Cuando acaba la partida por tiempo, gana quien siga en juego con menos cartas. Si hay empate, gana la menor suma de puntos. Los números valen su cifra, las acciones de color valen 20 y los comodines 50. Si persiste el empate, la victoria es compartida.

### Rendición, votación y revancha

- **Rendirse** devuelve tu mano al fondo del mazo. Puedes seguir mirando hasta la siguiente ronda.
- **Votar** permite proponer la expulsión de otro jugador humano cuando hay al menos tres humanos activos. Se necesita más de la mitad de los votos, contando al señalado en el total. Con tres humanos hacen falta dos votos y con cuatro hacen falta tres. Los bots no cuentan. Puedes retirar tu voto mientras la votación siga abierta.
- Si alguien sale de la ronda, los votos se reinician. Una persona expulsada pierde el acceso al juego, al envío de mensajes y a la voz hasta la revancha.

### Votar por otra partida

El **Salón de la victoria** muestra los ganadores, las plazas reservadas y el recuento en directo. Pulsa **Votar por otra partida** para continuar. Puedes pulsar **Retirar mi voto** hasta que se alcance la mayoría.

La revancha empieza automáticamente cuando vota a favor **más de la mitad de los humanos de la ronda anterior**, sin contar expulsados, bots ni espectadores. Con dos personas hacen falta dos votos, con tres hacen falta dos y con cuatro hacen falta tres. Si juegas solo contra bots, basta tu voto. Quienes se rindieron o quedaron fuera por Piedad pueden votar. Cerrar una pestaña no cambia el umbral.

Solo la primera partida requiere que el anfitrión la inicie. La revancha conserva la sala, el código, los jugadores y las reglas e incorpora a quienes reservaron plaza. Todos vuelven con siete cartas, sin votos, eliminaciones ni robos pendientes. El historial de jugadas empieza de nuevo.

## Mesa y controles

### Avatares y personalización

Pulsa tu nombre en la barra superior o abre **Menú → Tu avatar**. Elige uno de los **19 personajes ilustrados**, incluido el toro con aro dorado, y uno de los **10 colores**. También puedes mantener la inicial de tu nombre y el color del asiento. Los bots conservan su propia imagen.

La vista previa muestra el personaje elegido con balanceo y parpadeo. El cambio se guarda al instante y se refleja en la sala, la mesa y el chat. El navegador recuerda tu elección para futuras salas. Al unirte por invitación puedes personalizar el avatar antes de entrar.

El anfitrión puede elegir **Paño**, **Aurora**, **Nebulosa** o **Eclipse** desde el selector de mesa. Cada asiento tiene un sector de igual tamaño. Las flechas indican el sentido de la ronda y el asiento activo se ilumina. Cada modo tiene sus propias ilustraciones de cartas.

### Muñecos y reacciones

Cada jugador tiene un muñeco del color de su avatar. Su tamaño cambia con el número de cartas de su mano. Los muñecos reaccionan a robos, saltos, reversas, eliminaciones y victorias usando información pública.

Si alguien juega un **6** y la siguiente carta jugada es un **7**, los muñecos hacen el gesto **Six Seven** al mismo ritmo, aunque las cartas sean de jugadores distintos. Un +6 no activa el gesto. Con la regla de intercambio del 7, los muñecos esperan a que termine la elección.

Al apilar la segunda carta de robo aparece un meteorito en una esquina de la mesa. Crece con cada carta que se suma y cae sobre el muñeco de quien recibe el acumulado.

Puedes tocar un muñeco, levantarlo, arrastrarlo y soltarlo. Con el ratón también puedes hacerle cosquillas. Los demás ven las interacciones en vivo. **Menú → Muñecos** permite ocultarlos en tu dispositivo.

Durante la partida, pulsa la **cara sonriente junto al chat** para abrir la rueda de reacciones. Necesitas tener los muñecos visibles y seguir en juego.

| Reacciones | Cómo se usan |
|---|---|
| Reírse, aplaudir, bailar, asustarse, hacer drama y travesura del mazo | Elige la acción para animar a tu muñeco. |
| Chocar los cinco y corralito | Elige la acción y después otro jugador activo. |

Las reacciones son visuales. No cambian las cartas ni el turno. Hay una pausa de tres segundos entre reacciones para los muñecos implicados.

### Eventos de mesa

Hay **13 efectos decorativos**. En el paño pueden aparecer una erupción volcánica, niebla, un tsunami, un eclipse, una lluvia de regalos, imanes o una invasión de platillos volantes. Con **Muñecos** activado, un tiburón los persigue bajo el paño, un dinosaurio asoma la cabeza y los asusta, una nave se lleva a uno y lo devuelve, o dos muñecos se pasan una pelota o se pelean en una nube de polvo.

La mesa elige una escena por cada bloque de ocho eventos del historial público. La **siesta** se reserva para las esperas. Tras 10 segundos sin jugadas, los muñecos que esperan su turno pueden cerrar los ojos bajo la luna. La siguiente jugada interrumpe la siesta. Si arrastras a un participante de una escena, recuperas el control de inmediato.

Estos efectos son solo visuales. Las cartas, reglas, turnos, penalizaciones y temporizadores siguen igual. En **Menú → Mesa** puedes elegir una escena y pulsar **Probar efecto** para verla solo en tu pantalla, incluso como espectador. También puedes desactivar **Eventos de mesa**. El navegador recuerda esa preferencia y respeta el movimiento reducido del sistema.

### Ayuda, teclado y móvil

Abre **Ayuda y cartas** para consultar las ilustraciones y reglas por modo. Durante tu turno, pasa el puntero sobre una carta o enfócala con el teclado para ver qué haría o por qué no puedes jugarla. En móvil, mantenla pulsada para leer la explicación sin jugarla. Las manos grandes se distribuyen en varias filas.

| Tecla | Acción |
|---|---|
| `D` | Robar |
| `P` | Pasar tras un robo normal, cuando esté disponible |
| `U` | Cantar ¡UNO! o acusar durante el aviso de última carta |
| `1` a `4` | Elegir color en el selector |
| Tecla numérica indicada | Elegir rival para un intercambio |
| `?` | Abrir la ayuda |
| `M` | Activar o desactivar la música |
| `Esc` | Cerrar el historial o la ventana de la ruleta |

**Historial** muestra los últimos 24 eventos de la partida. Para reducir las animaciones de cartas, los efectos de partículas y el movimiento de los personajes, activa la preferencia de movimiento reducido del sistema.

### Sonido

La música y los efectos tienen controles independientes que el navegador recuerda. El audio empieza tras la primera interacción. Hay pistas distintas para la portada, la sala de espera, la mesa y el último minuto, además de avisos de turno, robos y mensajes. La voz se controla desde el chat.

## Chat y voz

**Chat de texto.** El panel muestra mensajes sin leer, una vista previa del último mensaje, emojis por categorías y reacciones rápidas. Cada mensaje admite hasta 200 caracteres. Al conectar se recuperan los últimos 50 mensajes de la sala. Puedes enviar hasta cinco seguidos y recuperas un envío por segundo.

**Chat de voz.** Abre el chat, pulsa **Activar voz** y concede permiso para usar el micrófono. Necesitas un navegador compatible y **HTTPS o localhost**. El chat de texto y la partida funcionan sin activar la voz.

- Cerrar el panel mantiene la llamada. Usa **Silenciar** o el botón de micrófono de la barra superior para silenciarte y **Salir de voz** para desconectarte.
- La voz intenta establecer conexiones directas mediante WebRTC con el servidor STUN de Google. Los participantes pueden conocer las direcciones IP de sus pares. Si no hay conexión directa y el navegador admite `AudioWorklet`, el servidor puede retransmitir audio cifrado.
- Para jugar desde otro dispositivo en la misma red, usa `http://IP-DE-TU-PC:8080` si el equipo permite conexiones al puerto. Para usar el micrófono desde ese dispositivo, sirve la aplicación por HTTPS.

## Servidor y despliegue

El nombre visible del juego es **UNOX**. El módulo Go y el ejecutable conservan el nombre `avalancha`. Consulta [go.mod](go.mod) y el [punto de entrada](cmd/avalancha/main.go) para comprobar los requisitos y las opciones.

| Opción | Valor predeterminado | Uso |
|---|---|---|
| `-addr` | `:8080` o `:$PORT` si se define `PORT` | Dirección de escucha. Un valor explícito tiene prioridad. |
| `-db` | `avalancha.db` | Ruta del archivo SQLite |
| `-bot-delay` | `700ms` | Espera antes de cada jugada de un bot |
| `-secure-cookie` | `false` | Marca las cookies como `Secure` para servir la aplicación por HTTPS |

### Compilar y ejecutar

El controlador SQLite es Go puro. No hace falta CGO. Para generar un binario para tu sistema y consultar sus opciones, usa los comandos de tu plataforma.

**Linux y macOS**

```sh
CGO_ENABLED=0 go build -o dist/avalancha ./cmd/avalancha
./dist/avalancha -help
```

**Windows PowerShell**

```powershell
go build -o dist/avalancha.exe ./cmd/avalancha
.\dist\avalancha.exe -help
```

Los cambios en `web/templates/` y `web/static/` requieren recompilar el binario o reiniciar `go run` porque esos archivos se incorporan al compilar.

### Docker y Render

El [Dockerfile](Dockerfile) compila el servidor y lo ejecuta con un usuario sin privilegios. Para probar la imagen **por HTTP en tu equipo**, ejecuta estos comandos desde la raíz del repositorio.

```sh
docker build -t unox .
docker run --rm -p 127.0.0.1:8080:8080 -v unox-data:/data unox avalancha -db /data/avalancha.db
```

El comando local sustituye el arranque predeterminado de la imagen para usar HTTP. En producción con HTTPS, conserva el comando predeterminado, que activa `-secure-cookie`. Monta un volumen persistente en `/data` para conservar la base al recrear el contenedor.

Para desplegar en Render, conecta [consultagrox/unex](https://github.com/consultagrox/unex) y usa [render.yaml](render.yaml) como Blueprint. El archivo define un servicio Docker llamado `avalancha`, comprobación de estado en `/` y despliegue automático. No configura un disco persistente. Si el entorno descarta el sistema de archivos, se pierden salas, partidas y mensajes.

Si usas un proxy inverso, conserva el encabezado `Host` de la solicitud y permite respuestas largas sin almacenamiento intermedio en `/r/{code}/events`. El servidor envía una señal cada 20 segundos para mantener la conexión SSE.

## Arquitectura y datos

| Ruta | Responsabilidad |
|---|---|
| [cmd/avalancha](cmd/avalancha/) | Opciones de arranque, servidor HTTP y apagado ordenado |
| [internal/engine](internal/engine/) | Mazos, jugadas, bots, relojes, ¡UNO!, votos y condiciones de victoria |
| [internal/store](internal/store/) | SQLite, transacciones, versiones de partida y [migraciones](internal/store/migrations/) |
| [internal/web](internal/web/) | Sesiones, acciones HTTP, actualizaciones por sala, chat, voz y muñecos |
| [internal/view](internal/view/) | Datos que recibe cada vista según el jugador o espectador |
| [web/templates](web/templates/) | Plantillas de Go para inicio, sala, mesa, cartas, ayuda y victoria |
| [web/static](web/static/) | CSS, JavaScript, ilustraciones SVG, música, efectos y dependencias del navegador |

El [documento de arquitectura original](docs/ARQUITECTURA.md) conserva los contratos iniciales de Avalancha. Para las reglas vigentes, consulta el [motor](internal/engine/game.go) y su [configuración de sala](internal/store/store.go).

**Flujo de una jugada.** El navegador envía la acción por HTTP mediante htmx. El servidor valida el turno, la carta y el objetivo, aplica las reglas y guarda el estado y sus eventos en una transacción. Cada conexión recibe por Server-Sent Events (SSE) un tablero personalizado. La vista de cada jugador incluye su mano y los recuentos de sus rivales. La de los espectadores omite todas las manos.

**Persistencia.** SQLite funciona en modo WAL y aplica las migraciones pendientes al arrancar. Guarda sesiones, salas, jugadores, avatares, partidas, eventos, mensajes de chat, reservas y votos de revancha. Las conexiones en vivo, la coordinación de voz y las interacciones de los muñecos se gestionan en memoria. El servidor usa los eventos SSE `board`, `chat` y `muneco` para actualizar la sala.

**Sesiones.** La cookie de sesión es `HttpOnly` y `SameSite=Lax`. La base conserva el hash del identificador. El servidor comprueba `Origin` y `Sec-Fetch-Site` en las solicitudes de escritura y limita sus cuerpos a 64 KiB. Para más detalles, consulta [session.go](internal/web/session.go) y [server.go](internal/web/server.go).

## Pruebas

Ejecuta la suite completa sin reutilizar resultados anteriores y consulta la cobertura actual por paquete.

```sh
go test ./... -count=1 -cover
```

- **Motor** — Reglas de ambos mazos, simulaciones con bots, acumulaciones, eliminaciones, relojes, avisos de última carta y votaciones.
- **Persistencia** — Migraciones, restricciones, concurrencia, transacciones, configuración y chat.
- **Web** — Partidas por HTTP, vistas privadas y de espectador, eventos SSE, invitaciones, avatares, voz, reacciones, votación, victoria, reservas de espectadores y revancha por mayoría.

Para una comprobación manual, abre una sala en dos perfiles del navegador. Cambia el avatar al toro en uno y comprueba el cambio en el otro. Inicia la partida, envía una reacción y verifica que ambas pantallas la reciben mientras cada una muestra solo su propia mano.

## Recursos y créditos

- [Mazos de UNOX](web/static/unox-decks.svg) y [avatares](web/static/avatars.svg) en SVG.
- [Muñecos de la mesa](web/static/munecos.js) adaptados de MeriendaX. Los efectos de mesa y el audio incorporan trabajo de edu-avalancha.
- [Herramientas de sonido](tools/sonidos/) para síntesis, generación de música y codificación de bucles.
- [htmx](web/static/htmx.min.js) y [extensión SSE](web/static/sse.js) incluidos localmente. Los efectos opcionales de partículas usan Three.js con WebGPU o WebGL2.
- Licencias incluidas de [Three.js](web/static/vendor/three-0.187.0/LICENSE.txt) y [Outfit](web/static/outfit-LICENSE.txt).
