# Limite de tiempo por turno: diseno

## Intencion

Que un jugador ausente o indeciso no congele la partida. Pedido del usuario:
"haz que los jugadores tengan un limite de tiempo en su turno"; al vencer,
"robas y pasas automaticamente".

## Decisiones

- **Por sala**, elegido por el host en el formulario: Sin limite / 15 s /
  30 s / 60 s. Salas nuevas: 30 s. Salas existentes (migracion): sin limite.
- **Al vencer** (lo aplica el servidor, nunca el cliente):
  - Turno normal: si aun no robo, roba (con las reglas de robo del modo) y
    pasa; si ya robo, pasa.
  - Con acumulado pendiente: roba el acumulado (pierde el turno, como siempre).
  - Eligiendo color (comodin o ruleta): se elige el color que mas tiene.
  - Eligiendo con quien intercambiar (regla 7): el rival con menos cartas
    (misma eleccion que un bot).
- **El plazo se reinicia** cuando cambia quien debe actuar o la fase, y cuando
  el propio jugador del turno actua (robar le da un plazo nuevo para jugar o
  pasar; actuar demuestra que no esta ausente). Las acciones de otros
  (acusar, cantar, tirar fuera de turno) no lo reinician. El plazo empieza
  despues de la pausa de animacion de robo.
- **Convive con el reloj de partida**: son independientes; si se acaba el
  reloj de partida, gana el fin por tiempo.
- **Aviso**: nuevo evento "timeout" con su texto por jugador ("Se acabo tu
  tiempo: robaste 2" / "Ana se quedo sin tiempo: roba 2"). Si el robo
  elimina al jugador (Piedad), gana el aviso de eliminado.
- **Mesa**: cuenta atras en la linea de turno (segundos y barra que se
  vacia), en rojo los ultimos 10 s; para todos, no solo para quien juega.

## Enfoques considerados

1. **Plazo en el estado del engine + vigilante existente** (elegido): el
   engine guarda limite y plazo; el vigilante de reloj (cada 1 s) tambien
   revisa los plazos y aplica el vencimiento en una transaccion como
   cualquier accion. Sobrevive a reinicios del servidor.
2. Temporizador en memoria por sala: mas simple pero se pierde al reiniciar
   y duplica la logica de concurrencia.
3. Vencimiento en el cliente: un cliente ausente es justo el caso a cubrir.

## Fuera de alcance

Avisos sonoros, tiempo extra acumulable, expulsar jugadores que vencen
varias veces seguidas.
