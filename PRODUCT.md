# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Grupos de amigos que juegan juntos a distancia o en la misma casa. Una
persona crea la sala y pasa el codigo (o el enlace) por chat; las demas
solo entran. Tambien se rellena la mesa con bots cuando faltan jugadores.

## Product Purpose

Avalancha es un juego de cartas de descarte original, multijugador y en
tiempo real, que se juega desde el navegador sin cuentas ni instalacion:
vaciar la mano antes de que "la nieve te entierre". El exito es que un
grupo pase de "juguemos" a estar en la mesa en segundos, y que cada
partida tenga momentos de tension y celebracion.

## Positioning

Juego propio (no una copia de uno existente) con modo Extremo de reglas
duras (acumulados, ruleta de color, eliminacion a 30 cartas), servido por
una sola aplicacion Go autoalojable, en tiempo real sin recargar.

## Operating Context

- Entrada: portada (crear sala o unirse con codigo) -> sala de espera
  (anfitrion agrega bots e inicia) -> mesa -> fin y revancha.
- Se comparte el codigo de sala por chat; el enlace /r/CODIGO tambien sirve.
- Se juega en PC y en movil (vertical y horizontal), a menudo en la misma
  red local.

## Capabilities and Constraints

- Prioridad de la portada (confirmado): jugar en un clic; la
  configuracion detallada puede quedar plegada, pero todas las opciones
  actuales siguen disponibles en la portada (modo, tiempo de partida,
  tiempo por turno, castigo por precoz, reglas opcionales).
- Unirse con codigo debe ser rapido: es el camino de la mayoria de
  jugadores (los invitados).
- Sin cuentas: el nombre se escribe al crear o unirse.
- Stack: Go + plantillas HTML + htmx/SSE; sin paso de build; CSP estricta
  (solo archivos propios, sin scripts inline). Todo el codigo y los textos
  de la interfaz en ASCII de 7 bits (sin tildes ni enie).
- Sonido y musica propios (sintetizados/generados), animaciones con
  respeto a movimiento reducido.

## Brand Commitments

- Nombre: Avalancha. Tono en espanol, directo y con humor de nieve
  ("la avalancha te sepulto").
- La mesa del juego ya tiene identidad: tapete verde con remolino, colores
  por asiento, rafagas y celebraciones estilo "juego de cartas con jugo".

## Evidence on Hand

- Sin testimonios, cifras de jugadores ni prensa: no inventarlos.
- Reglas completas en README.md (seccion "Como se juega").

## Product Principles

1. De la invitacion a la mesa en segundos: menos pasos para el invitado.
2. Valores por defecto buenos: se puede jugar sin tocar ningun ajuste.
3. Todo ajuste sigue a mano, pero no estorba.
4. Cada partida debe sentirse viva: tension, sonido y celebracion.
