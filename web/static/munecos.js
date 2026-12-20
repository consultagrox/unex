'use strict';
// Munecos de la mesa (idea y dibujo adaptados de MeriendaX).
//
// Cada jugador tiene un muneco que pasea por el pano, entre los asientos y
// el pozo. Engorda con la cantidad de cartas que tiene en la mano (dato
// publico: el mismo numero que muestra su asiento) y reacciona solo a lo que
// todos ven en el historial: jugadas, robos, saltos, reversas, ULTIMA,
// acusaciones, eliminaciones y victorias. Nunca muestra ni sugiere cartas
// ocultas: las cartas que vuelan son dorsos.
//
// En vivo: todos ven lo mismo. El paseo es una funcion de la hora del
// servidor y de la partida, las reacciones y frases salen de semillas comunes
// (numero de evento, tramo de tiempo) y lo que hace cada jugador con un
// muneco (tocarlo, hacerle cosquillas, levantarlo, moverlo y soltarlo) va al
// servidor, que lo reparte a toda la sala por SSE (evento "muneco"). Como cada
// pantalla ve la mesa girada, las posiciones viajan relativas a los asientos.
//
// La capa (.munecos) vive dentro de .felt, debajo de los asientos y del
// pozo, asi no tapa nada que haga falta para jugar. htmx reemplaza #board en
// cada jugada: despues de cada swap la capa se vuelve a colgar del .felt
// nuevo y los munecos siguen donde estaban (el estado vive en este script).
//
// El interruptor "Munecos" del menu los oculta; la eleccion queda en este
// dispositivo. Los espectadores miran pero no tocan. Con movimiento reducido
// quedan quietos frente a su asiento.
(() => {
  const KEY = 'unox-munecos';
  const motion = matchMedia('(prefers-reduced-motion: reduce)');
  let reduce = motion.matches;
  const X = 150, FL = 183;
  // Cartas en la mano -> tamano (0 flaco ... 9 planeta con satelites).
  const T = [3, 5, 7, 9, 11, 14, 17, 21, 26];
  const stageOf = n => { let s = 0; while (s < T.length && n >= T[s]) s++; return s; };
  const R = 0.72; // radio del paseo en unidades del borde de la mesa
  const pick = (a, r = Math.random) => a[Math.floor(r() * a.length)];
  const rnd = (a, b) => a + Math.random() * (b - a);
  const hash = s => { let h = 2166136261; for (const ch of String(s).toLowerCase()) { h ^= ch.codePointAt(0); h = Math.imul(h, 16777619); } return h >>> 0; };
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));

  // ---------- Dibujo ----------
  const RX = s => 10 + s * 13.5, RY = s => 15 + s * 7.6;
  function geo(s) {
    const rx = RX(s), ry = RY(s), cy = FL - ry, hr = 11 + s * 1.1, hy = cy - ry - hr * .4 + s * 3.1;
    return { rx, ry, cy, hr, hy, ey: hy - 1, my: hy + hr * .45, fx: X + rx - 3, fy: cy - ry * .25, bx: X - rx + 3, fl: FL, lt: 179, lh: 11, ly: 180 };
  }
  const topOf = s => { const g = geo(s); return g.hy - g.hr * 1.9; };
  const shade = (c, k) => '#' + [0, 1, 2].map(i => clamp(Math.round(parseInt(c.slice(1 + i * 2, 3 + i * 2), 16) * k), 0, 255).toString(16).padStart(2, '0')).join('');
  const SKINS = ['#f6d2b3', '#eec19a', '#d9a37a', '#b9825a', '#8d5a3b', '#f3c9a5'];
  const HAIRS = ['#5a3b2a', '#2b2220', '#a0522d', '#e0b44a', '#c94f3a', '#7a7a7a', '#3d2a5c', '#e8e2d0'];
  const STYLES = ['corto', 'largo', 'rizado', 'cresta', 'rapado', 'cola', 'trenzas', 'afro'];
  const EYES = ['clasicos', 'almendrados', 'rimel', 'ojeras', 'clasicos'];
  const ACCS = ['ninguno', 'ninguno', 'anteojos', 'gorro', 'mono', 'vincha', 'auriculares', 'estrella'];
  const ACC_COLORS = ['#222222', '#e03131', '#1971c2', '#f08c00', '#2f9e44', '#ae3ec9', '#ffffff'];

  // Apariencia estable por nombre: el mismo jugador se ve igual en cada partida.
  function lookOf(name, color, bot) {
    const h = hash(name), at = (a, k) => a[(h >>> k) % a.length];
    return {
      skin: at(SKINS, 0), hair: at(HAIRS, 3), style: at(STYLES, 6), eyes: at(EYES, 9),
      acc: bot ? 'antena' : at(ACCS, 12), accColor: at(ACC_COLORS, 15), cloth: color || '#4f8fd9'
    };
  }

  function eyes(style, g, skin) {
    const { ey } = g, narrow = style === 'almendrados', ry = narrow ? 2.6 : 4.6;
    const whites = [-4.5, 4.5].map(x => `<ellipse cx="${X + x}" cy="${ey}" rx="4.6" ry="${ry}" fill="#fff" stroke="#222" stroke-width=".7"/>`).join('');
    const pupils = [-4.5, 4.5].map(x => `<ellipse class="pup" cx="${X + x + 1}" cy="${ey}" rx="${narrow ? 1.6 : 2.1}" ry="${narrow ? ry * .67 : 2.1}" fill="#222"/>`).join('');
    const circles = style === 'ojeras' ? [-4.5, 4.5].map(x => `<path d="M${X + x - 4} ${ey + 4.4} Q${X + x} ${ey + 8.5} ${X + x + 4} ${ey + 4.4}" stroke="#665173" stroke-width="2.1" opacity=".65" fill="none" stroke-linecap="round"/>`).join('') : '';
    const lashes = style === 'rimel' ? [-4.5, 4.5].map(x => `<g fill="none" stroke="#222" stroke-width="1.3" stroke-linecap="round"><path d="M${X + x - 4.6} ${ey - 1} Q${X + x} ${ey - 8} ${X + x + 4.6} ${ey - 1}"/></g>`).join('') : '';
    const lids = `<g class="lids" opacity="0">${[-4.5, 4.5].map(x => `<ellipse cx="${X + x}" cy="${ey}" rx="5.1" ry="${ry + .5}" fill="${skin}"/><path d="M${X + x - 4} ${ey + .5} Q${X + x} ${ey + 3} ${X + x + 4} ${ey + .5}" stroke="#222" stroke-width="1" fill="none"/>`).join('')}</g>`;
    return `<g class="eyes">${circles}${whites}${pupils}${lids}${lashes}</g>`;
  }

  function accessory(shape, ac, g) {
    const { hr, hy, ey } = g;
    if (shape === 'corona') return `<path d="M${X - hr} ${hy - hr * .6} l-2 -12 8 5 5 -9 5 9 8 -5 -2 12Z" fill="#ffd43b" stroke="#9b7420" stroke-width=".8"/><circle cx="${X}" cy="${hy - hr * .6 - 7}" r="1.8" fill="#e03131"/>`;
    if (shape === 'antena') return `<path d="M${X} ${hy - hr} v-9" stroke="#adb5bd" stroke-width="2"/><circle class="blip" cx="${X}" cy="${hy - hr - 10}" r="3.2" fill="#ff6b6b" stroke="#fff" stroke-width=".8"/><rect x="${X - hr - 3}" y="${hy - 3}" width="4" height="8" rx="1.5" fill="#adb5bd"/><rect x="${X + hr - 1}" y="${hy - 3}" width="4" height="8" rx="1.5" fill="#adb5bd"/>`;
    if (shape === 'auriculares') return `<path d="M${X - hr - 2} ${hy} a${hr + 2} ${hr + 2} 0 0 1 ${hr * 2 + 4} 0" fill="none" stroke="${ac}" stroke-width="3"/><g fill="${ac}"><rect x="${X - hr - 4}" y="${hy - 3}" width="5" height="10" rx="2"/><rect x="${X + hr - 1}" y="${hy - 3}" width="5" height="10" rx="2"/></g>`;
    if (shape === 'estrella') return `<path d="M${X + hr - 2} ${hy + 1} l2 4 4 .5 -3 3 .5 4 -3.5 -2 -3.5 2 .5 -4 -3 -3 4 -.5Z" fill="#ffd43b"/>`;
    if (shape === 'gorro') return `<path d="M${X - hr} ${hy - hr * .4} Q${X} ${hy - hr * 2.3} ${X + hr} ${hy - hr * .4}Z" fill="${ac}"/><circle cx="${X}" cy="${hy - hr * 1.75}" r="3.2" fill="#fff"/>`;
    if (shape === 'mono') return `<path d="M${X + 2} ${hy - hr} l10 -7 v11z M${X + 2} ${hy - hr} l-9 -7 v11z" fill="${ac}"/>`;
    if (shape === 'vincha') return `<rect x="${X - hr}" y="${hy - hr * .75}" width="${hr * 2}" height="4" rx="2" fill="${ac}"/>`;
    if (shape === 'anteojos') return `<g fill="none" stroke="${ac === '#ffffff' ? '#222222' : ac}" stroke-width="1.4"><circle cx="${X - 5}" cy="${ey}" r="5.7"/><circle cx="${X + 5}" cy="${ey}" r="5.7"/><path d="M${X - 1} ${ey - 2} Q${X} ${ey - 4} ${X + 1} ${ey - 2}"/></g>`;
    return '';
  }

  // Dorso de carta chiquito (lo que llevan en la mano y sus satelites).
  const BACK = '<rect x="-5" y="-7" width="10" height="14" rx="2" fill="#5b3cc4" stroke="#fff" stroke-width="1.3"/><path d="M-3 4 L3 -4" stroke="#ab76ff" stroke-width="2.2" stroke-linecap="round"/>';

  function draw(look, s, crown) {
    const c = look.cloth, hc = look.hair, SK = look.skin, SKD = shade(SK, .86);
    const g = geo(s), { rx, ry, cy, hr, hy, my, fx, fy, bx } = g;
    let h = '', back = '';
    const st = look.style;
    if (st === 'largo') back = `<path d="M${X - hr * 1.1} ${hy} Q${X - hr * 1.2} ${hy - hr * 1.5} ${X} ${hy - hr * 1.15} Q${X + hr * 1.2} ${hy - hr * 1.5} ${X + hr * 1.1} ${hy} L${X + hr * 1.35} ${hy + hr * 1.5} Q${X} ${hy + hr * 1.1} ${X - hr * 1.35} ${hy + hr * 1.5}Z" fill="${hc}"/>`;
    if (['corto', 'largo', 'cola', 'trenzas'].includes(st)) h = `<path d="M${X - hr} ${hy - 2} Q${X - hr * .6} ${hy - hr * 1.4} ${X} ${hy - hr * 1.1} Q${X + hr * .6} ${hy - hr * 1.5} ${X + hr} ${hy - 2} Q${X + hr * .2} ${hy - hr * .6} ${X} ${hy - hr * .55} Q${X - hr * .3} ${hy - hr * .7} ${X - hr} ${hy - 2}Z" fill="${hc}"/>`;
    if (st === 'rizado') h = Array.from({ length: 7 }, (_, k) => { const a = Math.PI + k * Math.PI / 6; return `<circle cx="${X + Math.cos(a) * hr * .85}" cy="${hy + Math.sin(a) * hr * .85 - hr * .15}" r="${hr * .34}" fill="${hc}"/>`; }).join('');
    if (st === 'cresta') h = `<path d="M${X - hr * .55} ${hy - hr * .65} L${X - hr * .45} ${hy - hr * 1.5} L${X - hr * .1} ${hy - hr * 1.15} L${X + hr * .15} ${hy - hr * 1.8} L${X + hr * .45} ${hy - hr * .6}Z" fill="${hc}"/>`;
    if (st === 'rapado') h = `<path d="M${X - hr * .95} ${hy - hr * .3} Q${X} ${hy - hr * 1.35} ${X + hr * .95} ${hy - hr * .3}" stroke="${hc}" stroke-width="3" fill="none" opacity=".7"/>`;
    if (st === 'cola') back += `<ellipse cx="${X - hr}" cy="${hy + hr * .1}" rx="${hr * .65}" ry="${hr * 1.3}" fill="${hc}"/>`;
    if (st === 'trenzas') back += [-1, 1].map(side => Array.from({ length: 4 }, (_, k) => `<ellipse cx="${X + side * hr * (.9 + k * .06)}" cy="${hy + hr * (.15 + k * .33)}" rx="${hr * .25}" ry="${hr * .25}" fill="${hc}"/>`).join('')).join('');
    if (st === 'afro') back = `<circle cx="${X}" cy="${hy - hr * .4}" r="${hr * 1.5}" fill="${hc}"/>`;
    const acc = accessory(crown ? 'corona' : look.acc, look.accColor, g) + (crown && look.acc === 'anteojos' ? accessory('anteojos', look.accColor, g) : '');
    const nr = Math.max(0, Math.min(s - 2, 6));
    const rolls = Array.from({ length: nr }, (_, k) => {
      const yy = cy - ry * .25 + k * ry * .17, w = rx * Math.sqrt(Math.max(0, 1 - Math.pow((yy - cy) / ry, 2))) * .99;
      return `<path d="M${X - w} ${yy} q${rx * .16} ${ry * .06} ${rx * .32} 0 M${X + w} ${yy} q${-rx * .16} ${ry * .06} ${-rx * .32} 0" stroke="rgba(0,0,0,.2)" stroke-width="1.6" fill="none" stroke-linecap="round"/>`;
    }).join('');
    const crop = s >= 6 ? .48 : .3;
    const belly = s >= 3 ? `<ellipse cx="${X}" cy="${cy + ry * (.9 - crop)}" rx="${rx * (s >= 6 ? .86 : .66)}" ry="${ry * crop}" fill="${SK}"/><circle cx="${X}" cy="${cy + ry * .55}" r="${1.4 + s * .45}" fill="${SKD}"/>` : '';
    const chin = s >= 3 ? Array.from({ length: s >= 7 ? 3 : s >= 5 ? 2 : 1 }, (_, k) => `<path d="M${X - hr * (.55 + k * .15)} ${hy + hr * (.92 + k * .25)} Q${X} ${hy + hr * (1.45 + k * .3)} ${X + hr * (.55 + k * .15)} ${hy + hr * (.92 + k * .25)}" stroke="${SKD}" stroke-width="1.5" fill="none"/>`).join('') : '';
    const mouth = `<g class="mN">${s < 2
      ? `<path d="M${X - 5} ${my} Q${X} ${my + 4} ${X + 5} ${my}" stroke="#222" stroke-width="1.4" fill="none" stroke-linecap="round"/>`
      : `<path d="M${X - 6} ${my - 1} Q${X} ${my + 8} ${X + 6} ${my - 1}Z" fill="#7a2b2b"/><ellipse cx="${X + 1}" cy="${my + 3.5}" rx="2.6" ry="1.6" fill="#F28C9A"/>`}</g><ellipse class="mO" cx="${X}" cy="${my + 2}" rx="4.2" ry="4.6" fill="#7a2b2b" opacity="0"/>`;
    const moons = s >= 8 ? Array.from({ length: s - 7 }, (_, k) => `<g class="orbit" data-k="${k}"><g transform="translate(${X + rx + 16 + k * 10} ${cy})">${BACK}</g></g>`).join('') : '';
    const sweat = s >= 4 ? `<path class="drip" d="M${X + hr + 2} ${hy - 4} q2 4 0 6 q-2 -2 0 -6Z" fill="#7cc4f2"/>` + (s >= 6 ? `<path class="drip late" d="M${X - hr - 3} ${hy - 2} q2 4 0 6 q-2 -2 0 -6Z" fill="#7cc4f2"/>` : '') : '';
    const btn = s >= 5 ? `<circle cx="${X}" cy="${cy - ry * .3}" r="2.8" fill="#fff" stroke="#888" stroke-width=".7"/>` : `<circle cx="${X}" cy="${cy - ry * .3}" r="1.6" fill="#fff" opacity=".85"/>`;
    const cheeks = s >= 2 ? `<circle cx="${X - hr * .7}" cy="${my - 1}" r="${2 + s * .6}" fill="#F29A9A" opacity=".75"/><circle cx="${X + hr * .7}" cy="${my - 1}" r="${2 + s * .6}" fill="#F29A9A" opacity=".75"/>` : '';
    const halo = `<ellipse class="halo" cx="${X}" cy="${hy - hr * 1.45}" rx="${hr * .8}" ry="${hr * .22}" fill="none" stroke="#ffe066" stroke-width="2.4" opacity="0"/>`;
    return `<svg viewBox="0 0 300 200" width="100%" height="100%" focusable="false" aria-hidden="true">
<ellipse class="shadow" cx="${X}" cy="192" rx="${rx + 6}" ry="4" fill="rgba(0,0,0,.28)"/>
<g class="lgL hit"><rect x="143" y="${g.lt}" width="4" height="${g.lh}" rx="2" fill="#3a3a3a"/><ellipse cx="144" cy="191" rx="4.5" ry="2.4" fill="#222"/></g>
<g class="lgR hit"><rect x="153" y="${g.lt}" width="4" height="${g.lh}" rx="2" fill="#3a3a3a"/><ellipse cx="156" cy="191" rx="4.5" ry="2.4" fill="#222"/></g>
<g class="bodyG hit">
<g class="hairBack">${back}</g>
<g class="armB"><path d="M${bx} ${fy} q-8 4 -8 12" stroke="${SK}" stroke-width="3.5" fill="none" stroke-linecap="round"/></g>
<g class="bellyG"><ellipse cx="${X}" cy="${cy}" rx="${rx}" ry="${ry}" fill="${c}"/><ellipse cx="${X - rx * .38}" cy="${cy - ry * .45}" rx="${rx * .22}" ry="${ry * .16}" fill="#fff" opacity=".25"/>${belly}${rolls}${btn}</g>
<g class="armF"><path d="M${fx} ${fy} q5 -1 7 -5" stroke="${SK}" stroke-width="3.5" fill="none" stroke-linecap="round"/><g class="held" opacity="0" transform="translate(${fx + 8} ${fy - 8}) rotate(-15)">${BACK}</g></g>
<g class="head"><circle cx="${X}" cy="${hy}" r="${hr}" fill="${SK}"/><circle class="rage" cx="${X}" cy="${hy}" r="${hr}" fill="#ff2d2d" opacity="0"/>${chin}${h}
${eyes(look.eyes, g, SK)}<g class="brows" opacity="0" stroke="#222" stroke-width="2.4" stroke-linecap="round"><path d="M${X - 10} ${g.ey - 9} L${X - 2} ${g.ey - 5}"/><path d="M${X + 10} ${g.ey - 9} L${X + 2} ${g.ey - 5}"/></g>${acc}${cheeks}${mouth}${sweat}${halo}</g>
</g>${moons}</svg>`;
  }

  // ---------- Frases (sin tildes en el codigo: van con escapes al final) ----------
  const IDLE = [
    ['Liviano como una pluma', 'Ya casi, ya casi', 'Corro porque puedo', 'Me sobra mano', 'Que nadie me mire las manos... que no tengo'],
    ['Vengo tranqui', '\u00bfA qui\u00e9n le toca?', 'Esta mesa est\u00e1 buen\u00edsima', 'Hoy gano, lo presiento', 'Shh, estoy concentrado'],
    ['Tengo cartas hasta en los bolsillos', 'Me pesa la mano', 'Ma\u00f1ana empiezo la dieta de cartas', 'No es panza, son cartas', '\u00bfQui\u00e9n baraj\u00f3 esto?'],
    ['No paso por la puerta', 'Rodar es m\u00e1s f\u00e1cil', 'Mis pies... \u00bfd\u00f3nde est\u00e1n?', 'Soy un mazo con patas', 'Esto ya no es una mano, es una biblioteca'],
    ['Tengo mi propia gravedad', 'Ya tengo sat\u00e9lites', '\u00bfAlguien vio el piso?', 'Perd\u00f3n por el temblor', 'La mesa cruje cuando paso']
  ];
  const idleTier = s => s < 1 ? 0 : s < 3 ? 1 : s < 5 ? 2 : s < 8 ? 3 : 4;
  const J = {
    bot: ['Bip bup', 'Calculando...', 'Soy un bot, pero con sentimientos', '01001000 01101111 01101100 01100001'],
    play: ['\u00a1Ah\u00ed va!', '\u00a1Tom\u00e1!', 'Jugada maestra', '\u00a1Pum!', 'Mir\u00e1 y aprend\u00e9'],
    stack: ['\u00a1Sumale!', '\u00a1Que siga la fiesta!', 'Jejeje', '\u00a1Pasala!', 'Esto va para vos'],
    draw: ['Una m\u00e1s...', '*suspiro*', 'Ya fue', 'Robo y no lloro', 'Que sea buena, que sea buena'],
    buried: ['\u00a1Nooo!', '\u00bfPor qu\u00e9 a m\u00ed?', 'Esto es personal', '\u00a1Me sepultaron!', 'Necesito una mesa m\u00e1s grande', 'Voy a necesitar una mochila'],
    laugh: ['\u00a1Jajaja!', '\u00a1Cobr\u00f3!', 'Pobre...', 'No me r\u00edo, no me r\u00edo... \u00a1jaja!', '\u00a1Tom\u00e1 mate!'],
    skipped: ['\u00bfMe saltearon?', '\u00a1Ey, yo estaba!', '\u00bfY mi turno?', 'Me qued\u00e9 con las ganas'],
    skipAll: ['\u00a1Todos quietos!', '\u00a1Me toca de nuevo!', '\u00a1Nadie se mueve!'],
    reverse: ['\u00a1Media vuelta!', '\u00a1Para el otro lado!', '\u00a1Marcha atr\u00e1s!', 'Me mareo...'],
    swap: ['\u00a1Cambiamos!', '\u00a1Dame eso!', 'Trato hecho'],
    swapped: ['\u00a1Eso era m\u00edo!', 'Ey, \u00bfqu\u00e9 me diste?', '\u00a1Devolv\u00e9!'],
    rotate: ['\u00a1Todos rotan!', '\u00a1A correr!', '\u00a1Ronda!'],
    roulette: ['\u00a1Gira, gira!', 'Me mareo...', '\u00bfQu\u00e9 color sali\u00f3?'],
    discardAll: ['\u00a1Afuera todo!', '\u00a1Limpieza!', 'Me siento m\u00e1s liviano'],
    accuse: ['\u00a1Te vi!', '\u00a1No cantaste!', '\u00a1Acusado!'],
    accused: ['\u00a1Me olvid\u00e9!', '\u00a1Iba a cantar!', 'Ups'],
    elim: ['Me voy al m\u00e1s all\u00e1...', '\u00a1Demasiadas cartas!', 'Adi\u00f3s, mundo cruel'],
    mourn: ['Descans\u00e1 en paz', 'Era un buen mu\u00f1eco', 'Lo vamos a extra\u00f1ar... un poco'],
    ghost: ['Buuu', 'Los fantasmas no roban cartas', 'Desde ac\u00e1 se ve todo... mentira, no se ve nada', 'Buuu... \u00bfya termina?'],
    win: ['\u00a1GAN\u00c9!', '\u00a1Campe\u00f3n!', 'Se lo dedico a mi mazo', '\u00a1Gracias, gracias!'],
    clap: ['\u00a1Bravo!', '\u00a1Revancha!', 'La pr\u00f3xima es m\u00eda', 'Bien jugado'],
    oot: ['\u00a1Precoz!', 'Me apur\u00e9...', 'Era de pr\u00e1ctica'],
    timeout: ['\u00bfEh? \u00a1No dorm\u00eda!', 'Cinco minutos m\u00e1s...', '\u00bfYa me tocaba?'],
    timeUp: ['\u00a1Se acab\u00f3 el tiempo!', '\u00bfYa?', 'Justo ahora...'],
    start: ['\u00a1A jugar!', '\u00a1Hola, mesa!', 'Barajen bien, eh', 'Hoy gano yo'],
    bonk: ['\u00a1Ay!', '\u00a1Eso duele!', '\u00bfMe tiraste una carta?', '\u00a1Ey!', 'No me la des, que engordo', 'Esa no cuenta'],
    tickle: ['\u00a1Jajaja!', '\u00a1Basta, basta!', '\u00a1Cosquillas no!', '\u00a1Jijiji!'],
    grab: ['\u00a1Wiii!', '\u00a1Bajame!', '\u00a1Puedo volar!', 'Cuidado con la panza'],
    land: ['\u00a1Aterrizaje perfecto!', '\u00a1Uf!', '\u00a1Boing!', '\u00a1PUM!'],
    fatter: ['\u00a1Uf!', 'Se me achic\u00f3 la remera', '*burp*', 'Una m\u00e1s y exploto'],
    thinner: ['\u00a1Menos peso!', 'Me siento m\u00e1s liviano', '\u00a1Adi\u00f3s, carta!'],
    turn: ['\u00a1Me toca!', 'A ver, a ver...', 'Mmm...', 'Ahora ver\u00e1n'],
    danger: ['\u00a1Estoy por explotar!', 'Socorro', 'Una m\u00e1s y me eliminan'],
    self: ['\u00bfMe pego solo?', 'Autogolpe', '\u00a1Ay! Fui yo', 'Esto me pasa por tocarme'],
    wake: ['\u00bfEh?', '\u00a1Estaba pensando!', 'Cinco minutos m\u00e1s...']
  };
  // Tocar a un muneco ajeno: a veces se la agarra con quien le tiro la carta.
  const NAMED = [n => '\u00a1Ey, ' + n + '!', n => n + ', \u00bfqu\u00e9 te hice?', n => '\u00a1Ya vas a ver, ' + n + '!', n => '\u00a1Te vi, ' + n + '!', n => '\u00a1' + n + ' me tir\u00f3 una carta!'];
  // Presentacion: cada muneco dice su nombre al empezar la partida.
  const INTRO = [n => `\u00a1Hola, soy ${n}!`, n => `${n}, presente`, n => `\u00a1Lleg\u00f3 ${n}!`, n => `Soy ${n} y vengo a ganar`, n => `${n} en la mesa, tiemblen`];
  const SELFNAME = [n => `\u00a1Soy ${n}, no me toques!`, n => `\u00a1Respeten a ${n}!`, n => `${n} no se toca`];
  // Burlas y enojo entre munecos (el nombre es el del otro).
  const TAUNT = [n => `\u00a1Tom\u00e1, ${n}!`, n => `\u00a1Jajaja, ${n}!`, n => `\u00a1And\u00e1 juntando, ${n}!`, n => `Saludos, ${n}`, n => `\u00a1Eso te pasa, ${n}!`, n => `\u00bfTe ayudo con esas cartas, ${n}?`, n => `\u00a1Que lo disfrutes, ${n}!`];
  const ANGRY = [n => `\u00a1${n}, me las vas a pagar!`, n => `\u00a1Esto no queda as\u00ed, ${n}!`, n => `\u00a1${n}, sos lo peor!`, n => `\u00a1Grrr, ${n}!`, n => `\u00a1${n}, te estoy mirando!`, n => `\u00a1Vas a ver, ${n}!`];
  const SKIPT = [n => `\u00a1Saltado, ${n}!`, n => `\u00a1Chau turno, ${n}!`, n => `Esper\u00e1 sentado, ${n}`, n => `\u00a1Otra vez ser\u00e1, ${n}!`];
  const LASTCALL = [n => `\u00a1Que alguien pare a ${n}!`, n => `\u00a1${n} se escapa!`, n => `\u00a1Atrapen a ${n}!`];
  const DANGERO = [n => `\u00a1${n} est\u00e1 por explotar!`, n => `\u00a1Cuidado, ${n} revienta!`, n => `${n}, respir\u00e1 hondo`];
  const FATO = [n => `\u00a1${n}, est\u00e1s redondo!`, n => `${n} ya parece un planeta`, n => `\u00a1${n}, dej\u00e1 algo para el resto!`];
  const FATA = ['\u00a1Es todo m\u00fasculo!', '\u00a1Callate!', 'Son cartas de reserva', '\u00a1No me mires la panza!'];
  const LITTLE = [n => `\u00a1Ojo con ${n}, le quedan poquitas!`, n => `${n} est\u00e1 por ganar, \u00a1hagan algo!`];
  const LITTLEA = ['Shh, no digas nada', '\u00a1No me delates!', 'Je je je'];
  // Eliminado: se enoja, rompe la mesa y despues alguien la arregla.
  const RAGE = ['\u00a1ESTO EST\u00c1 ARREGLADO!', '\u00a1Me voy, mesa tramposa!', '\u00a1ROMPO TODO!', '\u00a1No es justo!', '\u00a1A la porra esta mesa!'];
  const GLOAT = [n => `\u00a1Uno menos! Chau, ${n}`, n => `\u00a1${n} rompi\u00f3 la mesa!`, n => `Tranqui, ${n}...`, n => `\u00a1${n}, eso no se hace!`];
  const REPAIR = ['Yo lo arreglo', 'Cinta y listo', '\u00a1Como nueva!', 'Nadie vio nada', 'Clavo por ac\u00e1, clavo por all\u00e1'];
  const LOSER = [n => `\u00a1Revancha, ${n}!`, n => `\u00a1Hiciste trampa, ${n}!`, n => `Suerte de principiante, ${n}`];
  // Charlas de a dos con nombres: [pregunta, respuesta]; a veces terminan a los cartazos.
  const BANTER = [
    (a, b) => [`${b}, \u00bfcu\u00e1ntas ten\u00e9s?`, `M\u00e1s que vos no, ${a}`],
    (a, b) => [`${b}, te veo con miedo`, '\u00bfYo? Para nada'],
    (a, b) => [`\u00a1${b}, devolveme mi carta!`, `Nunca fue tuya, ${a}`],
    (a, b) => [`${b}, \u00bfhacemos equipo?`, `Ni loco, ${a}`],
    (a, b) => [`Te voy a ganar, ${b}`, 'Eso dijiste la \u00faltima vez'],
    (a, b) => [`${b}, \u00bfme prest\u00e1s una carta?`, '\u00a1Pedile al mazo!'],
    (a, b) => [`${b}, jug\u00e1s como mi abuela`, `\u00a1Tu abuela me ense\u00f1\u00f3, ${a}!`],
    (a, b) => [`\u00a1${b}, dej\u00e1 de mirarme!`, `\u00bfQui\u00e9n te mira, ${a}?`]
  ];
  const FIGHT = ['\u00a1Ahora vas a ver!', '\u00a1Tom\u00e1 esta!', '\u00a1Basta!', '\u00a1Ya me cansaste!'];
  const CHATS = [
    ['\u00bfCu\u00e1ntas ten\u00e9s?', 'Secreto profesional'], ['\u00bfMe pas\u00e1s una carta?', 'Ni en sue\u00f1os'],
    ['\u00bfViste esa jugada?', 'La vi y me doli\u00f3'], ['\u00bfQui\u00e9n va ganando?', 'Yo, obvio'],
    ['\u00bfHacemos dieta de cartas?', 'Dale, despu\u00e9s de esta mano'], ['\u00bfVos barajaste?', 'Ni me mires']
  ];

  // ---------- Estado ----------
  let on = true, stage = null, talk = null, felt = null, ro = null, ws = new Map(), K = .5, geom = null;
  let lastSeq = -1, game = '', finished = false, running = false, last = 0, canTouch = false;
  let order = [], A = [], G = [], chatSlot = null;
  try { on = localStorage.getItem(KEY) !== '0'; } catch (e) { /* modo privado */ }

  // ---------- Reloj comun y azar con semilla ----------
  // off: diferencia entre el reloj del servidor y el de este dispositivo. Cada
  // mensaje "muneco" trae la hora del servidor; el mayor desfase visto es el
  // que menos demora de red arrastra.
  let off = 0, synced = false;
  const now = () => Date.now() + off;
  const mixi = (a, b) => { let x = (a ^ Math.imul(b | 0, 0x9e3779b1)) >>> 0; x ^= x >>> 16; x = Math.imul(x, 0x85ebca6b); x ^= x >>> 13; x = Math.imul(x, 0xc2b2ae35); x ^= x >>> 16; return x >>> 0; };
  const r01 = (a, b) => mixi(a, b) / 4294967296;
  // Generador con semilla: con la misma semilla todas las pantallas eligen
  // la misma frase y la misma reaccion.
  const rng = seed => { let s = (seed >>> 0) || 1; return () => { s ^= s << 13; s >>>= 0; s ^= s >>> 17; s ^= s << 5; s >>>= 0; return s / 4294967296; }; };
  const seeded = (...parts) => rng(hash(game + ':' + parts.join(':')));
  const mod = (v, n) => ((v % n) + n) % n;
  const ease = u => u * u * (3 - 2 * u);
  const cid = (Math.random().toString(36).slice(2, 10) || 'x').replace(/[^a-z0-9]/g, '') || 'x';
  const codeM = /^\/r\/([^/]+)/.exec(location.pathname);
  const code = codeM ? codeM[1] : '';

  const toHex = rgb => { const m = /rgba?\((\d+),\s*(\d+),\s*(\d+)/.exec(rgb || ''); return m ? '#' + [m[1], m[2], m[3]].map(v => (+v).toString(16).padStart(2, '0')).join('') : ''; };

  // Lee de la mesa solo lo publico: nombre, cantidad de cartas y estados del asiento.
  function readSeats(root) {
    const out = [];
    root.querySelectorAll('.opps .opp[data-seat]').forEach(el => {
      const av = el.querySelector('.seat-av');
      out.push({
        seat: +el.dataset.seat, el, me: false, name: (el.querySelector('.opp-name') || {}).textContent || '?',
        count: parseInt((el.querySelector('.opp-count') || {}).textContent, 10) || 0,
        bot: !!el.querySelector('.bot-ico'), color: av ? toHex(getComputedStyle(av).backgroundColor) : '',
        out: el.classList.contains('is-out'), win: el.classList.contains('is-winner'),
        actor: el.classList.contains('is-actor'), danger: el.classList.contains('is-danger')
      });
    });
    const me = root.querySelector('#me-seat[data-seat]');
    if (me) {
      const av = me.querySelector('.seat-av'), n = me.querySelector('.me-count strong');
      out.push({
        seat: +me.dataset.seat, el: me, me: true, name: (me.querySelector('.me-name') || {}).textContent || '?',
        count: n ? parseInt(n.textContent, 10) || 0 : 0, bot: false,
        color: av ? toHex(getComputedStyle(av).backgroundColor) : '',
        out: me.classList.contains('is-out'), win: me.classList.contains('is-winner'),
        actor: me.classList.contains('is-actor'), danger: me.classList.contains('is-danger')
      });
    }
    return out;
  }

  function measure() {
    if (!felt || !felt.isConnected) { geom = null; return; }
    const svg = felt.querySelector('.table-svg');
    const fr = felt.getBoundingClientRect();
    if (!svg || !fr.width) { geom = null; return; }
    const sr = svg.getBoundingClientRect();
    geom = { cx: sr.left - fr.left + sr.width / 2, cy: sr.top - fr.top + sr.height / 2, a: sr.width / 2.12 * R, b: sr.height / 2.12 * R, w: fr.width, h: fr.height };
    K = clamp(Math.min(fr.width, fr.height * 1.6) / 1500, .3, .55);
    ws.forEach(size);
    angles();
  }
  const thetaOf = (x, y) => Math.atan2((y - geom.cy) / geom.b, (x - geom.cx) / geom.a);
  const norm = t => { t %= 2 * Math.PI; return t < 0 ? t + 2 * Math.PI : t; };

  // ---------- Coordenadas de mesa ----------
  // Cada pantalla ve la mesa girada (uno mismo siempre abajo), asi que las
  // posiciones viajan relativas a los asientos: phi = k + f es el asiento k
  // (por orden de asiento) mas la fraccion f del camino hacia el siguiente.
  // En pantalla, los asientos van en orden en sentido horario; aca se mide el
  // angulo de cada uno y phi se interpola entre ellos.
  function angles() {
    order = [...ws.keys()].sort((x, y) => x - y);
    const n = order.length;
    A = []; G = [];
    if (!geom || !felt || !n) return;
    const fr = felt.getBoundingClientRect();
    order.forEach((seat, k) => {
      const w = ws.get(seat);
      w.k = k;
      const r = w.seatEl && w.seatEl.isConnected ? w.seatEl.getBoundingClientRect() : null;
      if (r && r.width) { w.sx = r.left - fr.left + r.width / 2; w.sy = r.top - fr.top + r.height / 2; } else { w.sx = geom.cx; w.sy = geom.cy; }
      A.push(norm(thetaOf(w.sx, w.sy)));
    });
    for (let k = 0; k < n; k++) G.push(n === 1 ? 2 * Math.PI : norm(A[(k + 1) % n] - A[k]) || 2 * Math.PI / n);
    // Si el orden en pantalla no da una sola vuelta, reparto parejo.
    if (Math.abs(G.reduce((s, g) => s + g, 0) - 2 * Math.PI) > .01) {
      for (let k = 0; k < n; k++) { A[k] = norm(A[0] + k * 2 * Math.PI / n); G[k] = 2 * Math.PI / n; }
    }
  }
  const N = () => order.length;
  function thetaAt(phi) {
    const n = N(); if (!n) return 0;
    phi = mod(phi, n);
    const k = Math.min(n - 1, Math.floor(phi));
    return A[k] + (phi - k) * G[k];
  }
  function phiAt(t) {
    const n = N(); if (!n) return 0;
    for (let k = 0; k < n; k++) { const d = norm(t - A[k]); if (d <= G[k] + 1e-9) return mod(k + d / G[k], n); }
    return 0;
  }
  // (phi, rho) -> pantalla; rho es la distancia al centro (1 = sobre el paseo).
  function scr(phi, rho) {
    const t = thetaAt(phi);
    return [clamp(geom.cx + rho * geom.a * Math.cos(t), 0, geom.w), clamp(geom.cy + rho * geom.b * Math.sin(t), 0, geom.h)];
  }
  function tableOf(x, y) {
    const t = thetaOf(x, y);
    return { phi: phiAt(norm(t)), rho: clamp(Math.hypot((x - geom.cx) / geom.a, (y - geom.cy) / geom.b), 0, 3) };
  }
  const lerpPhi = (a, b, u) => { const n = N() || 1, d = mod(b - a + n / 2, n) - n / 2; return mod(a + d * u, n); };

  // ---------- Paseo comun ----------
  // El paseo es una funcion de la hora del servidor: en cada ciclo de Q
  // segundos el muneco camina un tramo (70% del ciclo) y se queda parado el
  // resto. Tramos, pausas y sentido salen de la partida y del asiento, asi
  // que todas las pantallas lo ven en el mismo lugar sin mandar posiciones.
  const LAP = 75000; // ms que tarda en dar la vuelta a la mesa
  function walkPhi(w, T) {
    const n = N(); if (!n) return 0;
    const h = w.h, Q = (14 + h % 7) * 1000, stepLen = n * Q / LAP, dir = (h >>> 9) & 1 ? 1 : -1;
    const x = T + (h >>> 4) % Q, c = Math.floor(x / Q), u = (x - c * Q) / Q;
    const jit = j => (r01(h, j) - .5) * .3 * Math.min(1, stepLen);
    const m = u < .7 ? ease(u / .7) : 1;
    const p0 = w.base + dir * c * stepLen + jit(c), p1 = p0 + dir * stepLen + jit(c + 1) - jit(c);
    return mod(p0 + (p1 - p0) * m, n);
  }
  // Ancla: corta el paseo. Va de (f0, r0) a (f1, r1) entre t0 y t1, se queda
  // hasta hold y vuelve al paseo en back ms.
  function pos(w, T) {
    const base = { phi: walkPhi(w, T), rho: 1 }, a = w.anc;
    if (!a) return base;
    if (T < a.t1) {
      const u = clamp((T - a.t0) / Math.max(1, a.t1 - a.t0), 0, 1);
      return { phi: lerpPhi(a.f0, a.f1, a.fall ? u : ease(u)), rho: a.r0 + (a.r1 - a.r0) * (a.fall ? u * u : ease(u)) };
    }
    if (T < a.hold) return { phi: a.f1, rho: a.r1 };
    if (T < a.hold + a.back) { const u = ease((T - a.hold) / a.back); return { phi: lerpPhi(a.f1, base.phi, u), rho: a.r1 + (1 - a.r1) * u }; }
    w.anc = null;
    return base;
  }
  // Frena al muneco donde esta durante ms (Infinity: hasta nuevo aviso).
  function pin(w, ms, back = 1500) {
    if (!N()) return;
    const T = now(), p = pos(w, T);
    w.anc = { f0: p.phi, r0: p.rho, f1: p.phi, r1: p.rho, t0: T, t1: T, hold: T + ms, back };
  }
  // Lo lleva a (phi, rho) en ms y lo deja ahi.
  function travel(w, phi, rho, ms, hold = Infinity) {
    if (!N()) return;
    const T = now(), p = w.state === 'drag' && geom ? tableOf(w.x, w.y) : pos(w, T);
    w.anc = { f0: p.phi, r0: p.rho, f1: mod(phi, N()), r1: rho, t0: T, t1: T + ms, hold: Math.max(T + ms, hold), back: 7000 };
  }

  // ---------- Munecos ----------
  function mk(p) {
    const el = document.createElement('div');
    el.className = 'mn' + (p.me ? ' is-me' : '');
    el.innerHTML = '<div class="mn-fig"></div><div class="mn-tag"></div>';
    // Globo y flecha de turno van en otra capa, encima de los asientos.
    const bub = document.createElement('div'), mark = document.createElement('div');
    bub.className = 'mn-bub'; mark.className = 'mn-mark';
    const h = hash(game + ':' + p.seat);
    const w = {
      seat: p.seat, name: p.name, me: p.me, el, fig: el.querySelector('.mn-fig'), bub, h, base: p.seat + r01(h, 7), k: 0,
      tag: el.querySelector('.mn-tag'), mark, face: 1, depth: 1, x: NaN, y: NaN, vel: 0, p: 0, jump: 0, jv: 0,
      rot: 0, rv: 0, state: 'walk', st: 0, dur: 0, next: null, talkT: 0, blink: rnd(60, 240), lids: 0,
      count: -1, s: -1, key: '', tickleT: 0, tickleAt: 0, anc: null
    };
    w.tag.textContent = p.name;
    if (p.me) w.tag.title = 'Tu muneco';
    el.addEventListener('pointerdown', e => grab(w, e));
    el.addEventListener('pointermove', e => tickle(w, e));
    return w;
  }

  function rebuild(w) {
    const crown = w.win, look = lookOf(w.name, w.color, w.bot);
    w.g = geo(w.s);
    w.fig.innerHTML = draw(look, w.s, crown);
    const q = k => w.fig.querySelector('.' + k);
    w.r = { body: q('bodyG'), lL: q('lgL'), lR: q('lgR'), belly: q('bellyG'), head: q('head'), hairBack: q('hairBack'), aB: q('armB'), aF: q('armF'), lids: q('lids'), held: q('held'), halo: q('halo'), mN: q('mN'), mO: q('mO'), shadow: q('shadow'), rage: q('rage'), brows: q('brows') };
    w.fig.querySelectorAll('.orbit').forEach(o => { const k = +o.dataset.k; Object.assign(o.style, { transformOrigin: `${X}px ${w.g.cy}px`, animationDuration: `${3.5 + k * 1.7}s`, animationDelay: `-${k}s` }); });
    w.fig.querySelectorAll('.hit').forEach(n => n.addEventListener('click', e => e.stopPropagation()));
    size(w);
  }
  function size(w) {
    if (w.s < 0) return;
    Object.assign(w.fig.style, { width: `${300 * K}px`, height: `${200 * K}px`, left: `${-150 * K}px`, top: `${-191 * K}px`, transformOrigin: `${150 * K}px ${191 * K}px` });
    w.top = (191 - topOf(w.s)) * K;
  }

  // Sincroniza los munecos con los asientos de la mesa recien pintada.
  // seq: ultimo evento del historial (semilla comun para las frases).
  function sync(root, seq) {
    const seats = readSeats(root);
    const keep = new Set();
    seats.forEach(p => {
      keep.add(p.seat);
      let w = ws.get(p.seat), fresh = false;
      if (!w || w.name !== p.name) {
        if (w) drop(w);
        w = mk(p); ws.set(p.seat, w); fresh = true;
        if (!reduce) { w.jump = 40 + Math.random() * 40; set(w, 'land', 40, 'walk'); }
      }
      w.seatEl = p.el;
      const s = stageOf(p.count), key = [s, p.bot, p.win, p.color].join('|');
      Object.assign(w, { count: p.count, bot: p.bot, win: p.win, color: p.color, danger: p.danger });
      if (key !== w.key) { const old = w.s; w.s = s; w.key = key; rebuild(w); if (!fresh && old >= 0 && s !== old) grow(w, s > old); }
      if (p.out && !w.out) { w.out = true; if (!fresh) die(w); else set(w, 'ghost'); }
      if (!p.out && w.out) { w.out = false; set(w, 'walk'); }
      if (p.actor && !w.actor && !fresh && !p.out) { const r = seeded('turn', p.seat, seq); if (r() < .12) say(w, pick(J.turn, r)); }
      if (p.danger && !w.dangerSaid && !fresh) {
        w.dangerSaid = true;
        const r = seeded('danger', p.seat, p.count), o = pick(alive().filter(x => x !== w), r), line = pick(DANGERO, r)(w.name);
        say(w, pick(J.danger, r));
        if (o) setTimeout(() => taunt(o, w, line), 1400);
      }
      if (!p.danger) w.dangerSaid = false;
      w.actor = p.actor;
      w.mark.classList.toggle('on', p.actor && !finished && !p.out);
      if (stage && w.el.parentNode !== stage) stage.appendChild(w.el);
      if (talk && w.bub.parentNode !== talk) talk.append(w.bub, w.mark);
    });
    ws.forEach((w, seat) => { if (!keep.has(seat)) { drop(w); ws.delete(seat); } });
    angles();
    // Si alguien lo solto hace poco, aparece donde lo dejaron.
    ws.forEach(w => { const d = drops.get(w.seat); if (d && !w.dropSeen) { w.dropSeen = true; if (now() - d.t < 9500) landAt(w, d, false); } });
  }

  function drop(w) { w.meteor?.el.remove(); w.el.remove(); w.bub.remove(); w.mark.remove(); }

  // Estados que frenan el paseo mientras duran.
  const PIN = new Set(['idle', 'cower', 'flat', 'trip', 'dizzy', 'sleep', 'laugh', 'clap', 'dance', 'cheer', 'shout', 'catch', 'angry', 'rage', 'smash', 'fix']);
  const MAD = new Set(['angry', 'rage', 'smash']);
  function set(w, state, dur = 0, next = null) {
    if (w.out && !w.dying && !['ghost', 'drag', 'fall', 'goto'].includes(state)) state = 'ghost';
    if (w.state === 'drag' && state !== 'drag' && state !== 'fall') return; // en el aire no se distrae
    w.state = state; w.st = 0; w.dur = dur; w.next = next; w.kick = true;
    if (PIN.has(state) && dur) pin(w, dur >= 99999 ? Infinity : dur * 1000 / 60);
  }

  // Globo de texto: uno por muneco, se borra solo.
  function say(w, txt, ms = 2400, big = false) {
    if (!on || !txt) return;
    w.bub.textContent = txt;
    w.bub.classList.toggle('is-big', big);
    w.bub.classList.add('on');
    clearTimeout(w.talkTimer);
    w.talkTimer = setTimeout(() => w.bub.classList.remove('on'), ms);
    w.talkT = 30;
  }

  function grow(w, fatter) {
    w.jv += fatter ? 2.5 : 3.5; w.squash = 10;
    const r = seeded('grow', w.seat, w.count);
    if (r() < .18) say(w, pick(fatter ? J.fatter : J.thinner, r));
  }
  // Eliminado: rabieta, salta y rompe la mesa de un golpe; queda como
  // fantasma y a los pocos segundos otro muneco la arregla. Todo sale de la
  // semilla del asiento: igual en todas las pantallas.
  function die(w) {
    const r = seeded('die', w.seat);
    if (reduce || !geom) { say(w, pick(J.elim, r), 2600); set(w, 'ghost'); return; }
    if (drag && drag.w === w) drag = null;
    if (w.state === 'drag') { w.state = 'walk'; w.remote = false; }
    w.dying = true;
    set(w, 'rage', 80, 'smash');
    // Sale al pano libre junto a su asiento, asi el berrinche se ve.
    travel(w, w.k + .5, .9, 900);
    say(w, pick(RAGE, r), 2200, true);
  }
  function impact(w) {
    const r = seeded('smash', w.seat);
    w.dying = false; w.squash = 12;
    set(w, 'ghost'); w.rise = 1;
    const x = w.x, y = w.y;
    crack(x, y, r);
    if (window.AvSound) window.AvSound.play('estallido', { rate: .8, gain: .5 });
    if (felt) felt.animate([{ translate: '0 0' }, { translate: '-7px 4px' }, { translate: '6px -3px' }, { translate: '-4px 2px' }, { translate: '2px -1px' }, { translate: '0 0' }], { duration: 480, easing: 'ease-out' });
    // La mesa salta: todos rebotan y alguien comenta.
    const o = alive().filter(x => x !== w);
    o.forEach(x => { x.jv += 4; x.squash = 8; });
    const a = pick(o, r), line = r() < .5 ? pick(GLOAT, r)(w.name) : pick(J.mourn, r);
    if (a) setTimeout(() => { set(a, r() < .5 ? 'laugh' : 'cower', 60, 'walk'); say(a, line); }, 700);
    const fixer = pick(o, r), fixLine = pick(REPAIR, r);
    setTimeout(() => { if (fixer && !fixer.out) { set(fixer, 'fix', 110, 'hop'); say(fixer, fixLine); } }, 4200);
  }
  // Grietas en el pano donde cayo el golpe; a los 5 s se cierran solas.
  function crack(x, y, r) {
    if (!stage) return;
    const R0 = 95, el = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    const size = Math.round(300 * K * 2);
    el.setAttribute('viewBox', `${-R0} ${-R0} ${R0 * 2} ${R0 * 2}`);
    el.setAttribute('class', 'mn-crack');
    Object.assign(el.style, { width: size + 'px', height: size + 'px', transform: `translate(${x - size / 2}px, ${y - size / 2}px) scale(1, .55)` });
    let hole = '', lines = '';
    const H = 9;
    for (let i = 0; i < H; i++) { const a = i / H * 2 * Math.PI, rr = 9 + r() * 9; hole += (i ? 'L' : 'M') + (Math.cos(a) * rr).toFixed(1) + ' ' + (Math.sin(a) * rr).toFixed(1); }
    const n = 7 + Math.floor(r() * 3);
    for (let i = 0; i < n; i++) {
      let a = i / n * 2 * Math.PI + r() * .5, px = Math.cos(a) * 12, py = Math.sin(a) * 12, d = `M${px.toFixed(1)} ${py.toFixed(1)}`;
      const len = 45 + r() * 45, segs = 4;
      for (let k = 1; k <= segs; k++) {
        a += (r() - .5) * .7;
        const rr = 12 + len * k / segs; px = Math.cos(a) * rr; py = Math.sin(a) * rr;
        d += `L${px.toFixed(1)} ${py.toFixed(1)}`;
        if (k === 2 && r() < .6) { const b = a + (r() < .5 ? -1 : 1) * (.5 + r() * .4), l2 = 14 + r() * 16; lines += `<path d="M${px.toFixed(1)} ${py.toFixed(1)}L${(px + Math.cos(b) * l2).toFixed(1)} ${(py + Math.sin(b) * l2).toFixed(1)}" pathLength="1"/>`; }
      }
      lines = `<path d="${d}" pathLength="1"/>` + lines;
    }
    el.innerHTML = `<path class="mn-hole" d="${hole}Z"/><g class="mn-lines">${lines}</g><g class="mn-shine" transform="translate(1 1.5)">${lines}</g>`;
    stage.appendChild(el);
    const paths = [...el.querySelectorAll('[pathLength]')], hl = el.querySelector('.mn-hole');
    paths.forEach(p => p.animate([{ strokeDashoffset: 1 }, { strokeDashoffset: 0 }], { duration: 220, easing: 'ease-out', fill: 'both' }));
    hl.animate([{ transform: 'scale(0)' }, { transform: 'scale(1.15)' }, { transform: 'scale(1)' }], { duration: 260, fill: 'both' });
    chips(x, y);
    setTimeout(() => {
      paths.forEach(p => p.animate([{ strokeDashoffset: 0 }, { strokeDashoffset: 1 }], { duration: 900, easing: 'ease-in', fill: 'both' }));
      hl.animate([{ transform: 'scale(1)' }, { transform: 'scale(0)' }], { duration: 900, easing: 'ease-in', fill: 'both' }).onfinish = () => el.remove();
      sparks(x, y);
    }, 5200);
  }
  // Astillas que vuelan al romperse la mesa.
  function chips(x, y) {
    for (let i = 0; i < 12; i++) {
      const c = document.createElement('span');
      c.className = 'mn-chip' + (i % 3 ? '' : ' is-wood');
      stage.appendChild(c);
      const dx = rnd(-120, 120) * K * 2, up = rnd(40, 130) * K * 2;
      c.animate([
        { transform: `translate(${x}px, ${y}px) rotate(0)`, opacity: 1 },
        { transform: `translate(${x + dx * .6}px, ${y - up}px) rotate(${rnd(-400, 400)}deg)`, opacity: 1, offset: .45 },
        { transform: `translate(${x + dx}px, ${y + rnd(5, 25)}px) rotate(${rnd(-800, 800)}deg)`, opacity: 0 }
      ], { duration: rnd(700, 1100), easing: 'ease-out' }).onfinish = () => c.remove();
    }
  }
  // Brillitos cuando la mesa queda arreglada.
  function sparks(x, y) {
    for (let i = 0; i < 8; i++) {
      const c = document.createElement('span');
      c.className = 'mn-spark'; c.textContent = '\u2726';
      stage.appendChild(c);
      const a = i / 8 * 2 * Math.PI, d = rnd(30, 70) * K * 2, sx = x + Math.cos(a) * d, sy = y + Math.sin(a) * d * .55;
      c.animate([{ transform: `translate(${sx}px, ${sy}px) scale(0)`, opacity: 0 }, { transform: `translate(${sx}px, ${sy - 10}px) scale(1.2)`, opacity: 1, offset: .4 }, { transform: `translate(${sx}px, ${sy - 22}px) scale(.4)`, opacity: 0 }], { duration: 1000, delay: i * 60, fill: 'both' }).onfinish = () => c.remove();
    }
  }
  // Enojarse con alguien: mira hacia el, patalea y lo nombra.
  function angryAt(w, o, line, ms = 2400) {
    if (!w || w.out) return;
    if (o && isFinite(o.x)) w.face = o.x > w.x ? 1 : -1;
    set(w, 'angry', 90, 'walk');
    say(w, line, ms);
  }
  function taunt(w, o, line) {
    if (!w || w.out) return;
    if (o && isFinite(o.x)) w.face = o.x > w.x ? 1 : -1;
    set(w, 'laugh', 70, 'walk');
    say(w, line);
  }
  // Orden por asiento: igual en todas las pantallas.
  const alive = () => [...ws.values()].filter(w => !w.out).sort((x, y) => x.seat - y.seat);
  const bySeat = seat => ws.get(+seat);
  const byName = name => [...ws.values()].find(w => w.name === name);

  // El acumulado se mide en cartas, no en puntos: un +10 solo no lo activa.
  // La capa sobrevive a los reemplazos de #board y queda debajo de los controles.
  let meteor = null, stackDepth = 0;
  const addsToStack = ev => ev.type === 'play' && /acumulo \+/.test(ev.text);

  function showMeteor(depth) {
    if (!meteor) {
      meteor = document.createElement('div');
      meteor.className = 'mn-meteor';
      meteor.innerHTML = `<svg viewBox="-50 -50 100 100" focusable="false">
        <g class="mn-tail">
          <path fill="#ff4b19" d="M-25 2Q-29-16-14-48L-12-30Q-4-42 1-70Q17-48 14-28L23-40Q30-9 23 6Z"/>
          <path fill="#ffb51d" d="M-21 0Q-21-15-10-31L-7-20L3-50Q10-33 9-18L18-26L22 2Z"/>
          <path fill="#fff59a" d="M-12 0L-3-32L3-18L10-23L15 0Z"/>
          <path stroke="#ffcb45" stroke-width="4" stroke-linecap="round" d="M-21-49l2-6M16-53l-1-4"/>
        </g>
        <path fill="#683344" stroke="#ffdf63" stroke-width="4" d="M-21-5L-13-19L2-23L17-15L23 1L15 17L1 23L-16 16Z"/>
        <path fill="#32243e" d="M-19 1L-9 8L5 11L17 3L17 11L2 20L-13 14Z"/>
        <path fill="#d66339" d="M-17-7L-11-17L1-20L13-14L-1-13Z"/>
        <path fill="#30233c" d="M-13-5L-6-10L0-4L-4 3L-12 2ZM6 1L11-3L15 3L10 7Z"/>
        <path fill="none" stroke="#ff922d" stroke-width="3" d="M5-19L2-10L8-8L4-3M-16 12L-8 8L-3 13"/>
      </svg>`;
      stage.appendChild(meteor);
    }
    meteor.style.setProperty('--growth', Math.min(1, .58 + (depth - 2) * .07));
  }

  function syncMeteor(table, events) {
    // Si varias jugadas llegaron juntas, incluir las anteriores al robo.
    let depth = stackDepth;
    stackDepth = Number(table.querySelector('#anim-meta')?.dataset.stackDepth) || 0;
    for (const ev of events) {
      if (addsToStack(ev)) depth++;
      if (ev.type !== 'stack_taken') continue;
      const w = bySeat(ev.seat);
      if (depth >= 2 && w && geom && !document.hidden) {
        showMeteor(depth);
        const origin = { x: meteor.offsetLeft, y: meteor.offsetTop };
        // Durante el vuelo debe verse incluso si el muneco pasa detras del mazo.
        talk.appendChild(meteor);
        w.meteor?.el.remove();
        w.meteor = { el: meteor, start: performance.now(), ...origin };
        meteor = null;
        ev.meteor = true;
        if (!w.out && !finished) set(w, 'cower', 48, 'walk');
      }
      depth = 0;
    }
    if (stackDepth >= 2 && !finished) showMeteor(stackDepth);
    else { meteor?.remove(); meteor = null; }
  }

  // Seguir la cabeza real en cada cuadro, aun durante saltos o arrastres.
  function fallMeteor(w, x, y) {
    const m = w.meteor;
    const t = clamp((performance.now() - m.start) / 620, 0, 1);
    const dx = x - m.x, dy = y - m.y;
    const angle = -Math.atan2(dx, dy * (.4 + 1.2 * t));
    m.el.style.transform = `translate(${m.x + dx * t}px, ${m.y + dy * t * (.4 + .6 * t)}px) rotate(${angle}rad)`;
    if (t < 1) return;
    w.meteor = null;
    m.el.classList.add('mn-impact');
    const at = `translate(${x}px, ${y}px)`;
    m.el.animate([{ transform: at + ' scale(.35)' }, { transform: at + ' scale(1.35)', opacity: 0 }],
      { duration: 300, easing: 'ease-out' }).onfinish = () => m.el.remove();
    if (!w.out && !finished) {
      w.squash = 12;
      set(w, 'flat', 110, 'dizzy');
      say(w, pick(J.buried, seeded('meteor', w.seat)));
    }
  }

  function clearMeteors() {
    meteor = null; stackDepth = 0;
    stage?.querySelectorAll('.mn-meteor').forEach(el => el.remove());
    talk?.querySelectorAll('.mn-meteor').forEach(el => el.remove());
    ws.forEach(w => { w.meteor = null; });
  }

  // ---------- Proyectiles: dorsos de carta ----------
  function fly(w, fromX, fromY, ms, onHit) {
    if (!stage || reduce || !geom) { if (onHit) onHit(); return; }
    const c = document.createElement('span');
    c.className = 'mn-card';
    stage.appendChild(c);
    const hx = w.x, hy = w.y - w.top * w.depth * .75;
    const spin = (Math.random() < .5 ? -1 : 1) * rnd(360, 720);
    c.animate([
      { transform: `translate(${fromX}px, ${fromY}px) rotate(0deg)` },
      { transform: `translate(${(fromX + hx) / 2}px, ${Math.min(fromY, hy) - 40}px) rotate(${spin / 2}deg)`, offset: .5 },
      { transform: `translate(${hx}px, ${hy}px) rotate(${spin}deg)` }
    ], { duration: ms, easing: 'cubic-bezier(.4,0,.7,1)' }).onfinish = () => { c.remove(); if (onHit) onHit(); };
  }
  function rain(w, n, then) {
    if (!geom) return;
    let left = n;
    for (let i = 0; i < n; i++) {
      setTimeout(() => fly(w, w.x + rnd(-60, 60) * K * 2, w.y - 260 * K - rnd(0, 60), 520, () => {
        w.squash = 8; w.jv -= 1.2;
        if (--left === 0 && then) then();
      }), i * 110);
    }
  }
  function throwAt(from, to, then) {
    if (!geom) return;
    set(from, 'throw', 30, 'walk');
    setTimeout(() => fly(to, from.x, from.y - from.top * from.depth * .7, 560, then), 220);
  }

  // ---------- En vivo: lo que hace cada jugador lo ven todos ----------
  // Tocar, cosquillas, levantar, mover y soltar se mandan al servidor, que
  // los reparte a toda la sala (evento SSE "muneco"). Tocar y cosquillas se
  // animan cuando vuelve el eco, asi se ven a la vez en todas las pantallas.
  // Rueda de reacciones. El indice del sector es solo UI; el servidor
  // autoriza la accion y todos animan el mismo mensaje de la sala.
  const gestures = [
    ['laugh', 'Re\u00edrse', 'M4 13c2 5 5 7 8 7s6-2 8-7H4zm2-3 3-3 2 3m2 0 2-3 3 3'],
    ['clap', 'Aplaudir', 'M6 17l3-7 3 1 2 6m-8 0 3 4h6l3-3m-6-17v4m5-3-2 4m5-1-3 3'],
    ['dance', 'Bailar', 'M6 16V6l13-3v11M6 16c-4-1-5 4-2 4 2 0 2-2 2-4zm13-2c-4-1-5 4-2 4 2 0 2-2 2-4z'],
    ['scared', 'Asustarse', 'M6 20V9a6 6 0 1 1 12 0v11l-3-2-3 2-3-2-3 2zm3-11h.1m5.9 0h.1M10 14a2 2 0 1 1 4 0'],
    ['highfive', 'Chocar los cinco', 'M3 18l5-4 2-5 2 2-1 5-4 5m14-3-5-4-2-5-2 2 1 5 4 5m-5-17v2M7 5l2 2m8-2-2 2'],
    ['corral', 'Corralito', 'M4 21V7l2-2 2 2v14m2 0V7l2-2 2 2v14m2 0V7l2-2 2 2v14M3 11h18M3 17h18'],
    ['steal', 'Travesura del mazo', 'M5 3h10v14H5zM15 7h4v14H9v-4m0-9 2 2-2 2-2-2 2-2z'],
    ['dramatic', 'Hacer drama', 'M5 3h14v11c0 4-4 7-7 7s-7-3-7-7V3zm3 5 2 1m6-1-2 1m-5 7q3-5 6 0']
  ];
  const gestureSet = new Set(gestures.map(g => g[0]));
  const duo = a => a === 'highfive' || a === 'corral';
  const svgIcon = d => '<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="' + d + '"/></svg>';
  let wheel, wheelBtn, gesturePending = '', nextGesture = 0;

  function buildWheel() {
    const chat = document.querySelector('.topbar .chat-toggle');
    if (!chat) return;
    wheelBtn = document.createElement('button');
    wheelBtn.type = 'button';
    wheelBtn.className = 'tool-btn mn-wheel-open';
    wheelBtn.hidden = true;
    wheelBtn.title = 'Reacciones de los mu\u00f1ecos';
    wheelBtn.setAttribute('aria-label', wheelBtn.title);
    wheelBtn.setAttribute('aria-haspopup', 'dialog');
    wheelBtn.innerHTML = svgIcon('M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM8 13q4 5 8 0M9 9h.01M15 9h.01');
    chat.before(wheelBtn);
    wheel = document.createElement('dialog');
    wheel.className = 'mn-wheel';
    wheel.setAttribute('aria-labelledby', 'mn-wheel-title');
    wheel.innerHTML = '<h2 id="mn-wheel-title">Reacciones</h2><button type="button" class="mn-wheel-x" aria-label="Cerrar">&#215;</button>' +
      '<div class="mn-wheel-ring"><span class="mn-wheel-center" aria-hidden="true">Eleg\u00ed<br>un gesto</span>' +
      gestures.map(([a, label, d], i) => {
        const theta = i * Math.PI / 4 - Math.PI / 2;
        return '<button type="button" data-mn-gesture="' + a + '" title="' + label + '" style="--wx:' + (50 + 34 * Math.cos(theta)).toFixed(2) + '%;--wy:' + (50 + 34 * Math.sin(theta)).toFixed(2) + '%">' + svgIcon(d) + '<span>' + label + '</span></button>';
      }).join('') + '</div><div class="mn-wheel-targets" hidden><p>Eleg\u00ed un mu\u00f1eco</p><div></div><button class="mn-wheel-back" type="button">Volver a los gestos</button></div>';
    // HTMX observa el tablero, no este dialogo.
    document.body.appendChild(wheel);
    wheelBtn.addEventListener('click', () => {
      if (!gestureAllowed() || !wheel || wheel.open) return;
      gestureScreen('');
      wheel.showModal();
    });
    wheel.addEventListener('click', e => {
      if (e.target === wheel) {
        const r = wheel.getBoundingClientRect();
        if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) wheel.close();
        return;
      }
      if (e.target.closest('.mn-wheel-x')) { wheel.close(); return; }
      if (e.target.closest('.mn-wheel-back')) { gestureScreen(''); wheel.querySelector('[data-mn-gesture]').focus(); return; }
      const b = e.target.closest('[data-mn-gesture]');
      if (b) {
        const a = b.dataset.mnGesture;
        if (duo(a)) { gestureScreen(a); wheel.querySelector('[data-mn-target]:not([disabled]), .mn-wheel-back').focus(); }
        else playGesture(a, myseat());
        return;
      }
      const target = e.target.closest('[data-mn-target]');
      if (target) playGesture(gesturePending, +target.dataset.mnTarget);
    });
  }

  function gestureAllowed() { const w = ws.get(myseat()); return on && !!felt && !finished && !!w && !w.out; }
  function paintWheel() {
    if (!wheelBtn) return;
    wheelBtn.hidden = !gestureAllowed();
    if (wheelBtn.hidden && wheel.open) wheel.close();
  }
  function gestureScreen(a) {
    gesturePending = a;
    wheel.querySelector('.mn-wheel-ring').hidden = !!a;
    const list = wheel.querySelector('.mn-wheel-targets');
    list.hidden = !a;
    if (!a) {
      wheel.querySelectorAll('[data-mn-gesture]').forEach(b => { b.disabled = duo(b.dataset.mnGesture) && !alive().some(w => !w.me); });
      return;
    }
    list.querySelector('p').textContent = a === 'corral' ? '\u00bfA qui\u00e9n le armamos un corralito?' : '\u00bfCon qui\u00e9n choc\u00e1s los cinco?';
    list.querySelector('div').replaceChildren(...alive().filter(w => !w.me).sort((a, b) => a.seat - b.seat).map(w => {
      const b = document.createElement('button');
      b.type = 'button'; b.dataset.mnTarget = w.seat; b.textContent = w.name; return b;
    }));
  }
  function playGesture(a, seat) {
    if (!gestureAllowed() || !gestureSet.has(a) || !ws.has(seat) || ws.get(seat).out) return;
    wheel.close();
    if (performance.now() < nextGesture) return; // no se encolan gestos repetidos
    nextGesture = performance.now() + 3000;
    send(a, ws.get(seat), 0, 0);
  }

  function toyProp(w, kind, duration, scale = 1) {
    const el = document.createElement('span');
    el.className = 'mn-prop mn-prop-' + kind;
    el.style.setProperty('--prop-scale', scale);
    w.el.appendChild(el);
    setTimeout(() => el.remove(), duration);
    return el;
  }
  function playToyGesture(m) {
    if (!on || !geom || finished || String(m.g) !== String(game) || now() - m.t > 5500) return;
    const w = ws.get(m.b), target = ws.get(m.s);
    if (!w || !target || w.out || target.out || w.state === 'drag' || target.state === 'drag') return;
    // Las escenas nunca cambian el juego. La variante sale del mensaje SSE,
    // no de Math.random: los clientes ven el mismo remate.
    const salt = (m.t + 3 * m.b + 11 * m.s) % 3;
    w.el.dataset.gesture = m.a;
    const token = Symbol(), currentGame = game;
    w.gestureToken = token;
    const later = (ms, fn) => setTimeout(() => {
      if (game === currentGame && on && !finished && w.gestureToken === token && ws.get(w.seat) === w && !w.out && w.state !== 'drag') fn();
    }, ms);
    later(2850, () => delete w.el.dataset.gesture);
    const labels = { laugh: 'Ja, ja, ja!', clap: 'Bravo!', dance: 'A bailar!', scared: '\u00a1Qu\u00e9 susto!', dramatic: 'No me recupero.', steal: 'Nadie vio nada.', highfive: '\u00a1Esos cinco!', corral: '\u00a1Corralito!' };
    if (reduce) { say(duo(m.a) ? target : w, labels[m.a], 2200); if (m.a === 'corral') toyProp(target, 'fence', 1500, .75); return; }
    switch (m.a) {
      case 'laugh': set(w, 'laugh', 108, 'walk'); say(w, labels.laugh); break;
      case 'clap': set(w, 'clap', 100, 'walk'); say(w, labels.clap); break;
      case 'dance': set(w, 'dance', 130, 'walk'); say(w, labels.dance); break;
      case 'scared': set(w, 'cower', 63, 'hop'); say(w, labels.scared); break;
      case 'dramatic': set(w, 'flat', 105, 'dizzy'); say(w, labels.dramatic); break;
      case 'highfive': {
        const p = pos(target, now());
        travel(w, p.phi - .19, p.rho, 475, now() + 1040);
        set(target, 'idle', 37, 'walk');
        later(520, () => {
          if (target.out || target.state === 'drag' || ws.get(target.seat) !== target) return;
          set(w, 'cheer', 25, 'dance'); set(target, 'cheer', 25, 'dance');
          toyProp(target, 'spark', 650); say(w, labels.highfive);
          later(1000, () => { set(w, 'walk'); if (!target.out && target.state === 'dance') set(target, 'walk'); });
        });
        break;
      }
      case 'corral': {
        set(w, 'laugh', 82, 'walk');
        set(target, 'cower', 75, 'walk');
        const fence = toyProp(target, 'fence', 2760, clamp((RX(target.s) * K * 4 + 18) / 48, .75, 2.05));
        say(target, labels.corral);
        later(1170, () => {
          if (target.out || target.state === 'drag' || ws.get(target.seat) !== target) { fence.remove(); return; }
          const p = pos(target, now());
          fence.remove();
          if (salt === 0) {
            set(target, 'hop', 35, 'walk'); target.jv += 6;
            toyProp(target, 'spark', 690); say(target, '\u00a1Salto ol\u00edmpico!');
          } else if (salt === 1) {
            set(target, 'spin', 40, 'walk'); travel(target, p.phi + .4, .8, 520, now() + 630);
            toyProp(target, 'dust', 670); say(target, '\u00a1Hice un t\u00fanel!');
          } else {
            set(target, 'cheer', 36, 'walk'); toyProp(target, 'propeller', 1050);
            travel(target, p.phi - .37, .8, 680, now() + 850); target.jv += 7; say(target, '\u00a1Helic\u00f3ptero de bolsillo!');
          }
        });
        break;
      }
      case 'steal': {
        // Solo se mueve un dorso de utileria, nunca una carta real.
        const p = pos(w, now());
        travel(w, p.phi, .57, 430, now() + 1220);
        later(470, () => {
          const card = toyProp(w, 'fakecard', 1150);
          say(w, labels.steal);
          later(460, () => {
            set(w, 'trip', 42, 'dizzy'); say(w, '\u00a1Uy! Va de vuelta.');
            card.classList.add('returns');
          });
        });
        break;
      }
    }
  }

  const drops = new Map(); // ultimo "drop" por asiento
  function send(a, w, phi = 0, rho = 1) {
    if (!code) return Promise.resolve(false);
    const body = new URLSearchParams({ a, s: String(w.seat), p: clamp(phi, 0, 12).toFixed(3), r: clamp(rho, 0, 3).toFixed(3), c: cid });
    if (gestureSet.has(a)) body.set('g', game);
    return fetch('/r/' + encodeURIComponent(code) + '/muneco', { method: 'POST', body, credentials: 'same-origin', keepalive: a === 'drop' })
      .then(r => r.ok, () => false);
  }
  function onToy(m) {
    if (!m || typeof m !== 'object') return;
    if (typeof m.t === 'number') { const o = m.t - Date.now(); if (!synced || o > off) { off = o; synced = true; } }
    if (m.a === 'clock') return;
    if (gestureSet.has(m.a)) { playToyGesture(m); return; }
    if (m.a === 'drop') drops.set(m.s, m);
    const w = ws.get(m.s);
    if (!w || !on || reduce || !geom) return;
    const mine = m.c === cid;
    if (drag && drag.w === w && drag.moved) return; // lo tengo yo en la mano
    switch (m.a) {
      case 'tap': bonk(w, m); break;
      case 'tickle': tickled(w, m); break;
      case 'grab': if (!mine) { lifted(w, m); say(w, pick(J.grab, seeded('grab', m.s, m.p.toFixed(3)))); } break;
      case 'move': if (!mine) lifted(w, m); break;
      case 'drop': if (!mine) { w.dropSeen = true; landAt(w, m, true); } break;
    }
  }
  document.addEventListener('htmx:sseBeforeMessage', e => {
    if (!e.target || e.target.id !== 'muneco-feed') return;
    e.preventDefault();
    try { onToy(JSON.parse(e.detail.data)); } catch (_) { /* mensaje roto */ }
  });

  // Alguien lo tiene levantado: se lo ve colgando donde lo lleva.
  function lifted(w, m) {
    if (w.state !== 'drag') set(w, 'drag');
    w.remote = true; w.dragTo = { phi: m.p, rho: m.r }; w.dragAt = performance.now();
  }
  // Lo soltaron: cae sobre el paseo en phi, se queda un rato y vuelve a pasear.
  function landAt(w, m, animate) {
    if (!N()) return;
    const T = now(), phi = mod(m.p, N());
    w.remote = false;
    w.landSeed = seeded('land', w.seat, (+m.p).toFixed(3));
    if (animate) {
      const p = w.state === 'drag' && isFinite(w.x) ? tableOf(w.x, w.y) : pos(w, T);
      w.anc = { f0: p.phi, r0: p.rho, f1: phi, r1: 1, t0: T, t1: T + 420, hold: Math.max(T + 420, m.t + 2500), back: 7000, fall: true };
      w.state = 'drag'; set(w, 'fall');
    } else {
      w.anc = { f0: phi, r0: 1, f1: phi, r1: 1, t0: m.t, t1: m.t, hold: m.t + 2500, back: 7000 };
    }
  }
  function land(w) {
    w.squash = 12; w.jv += 3;
    w.state = 'fall'; set(w, w.out ? 'ghost' : 'walk');
    if (!w.out) say(w, pick(J.land, w.landSeed || Math.random));
  }
  // Toque (eco): le tiran una carta (dorso) desde el asiento de quien toco.
  function bonk(w, m) {
    if (w.state === 'drag' || w.state === 'fall') return;
    const r = seeded('tap', m.s, m.t);
    if (w.state === 'sleep') { set(w, 'hop', 26, 'walk'); say(w, pick(J.wake, r)); return; }
    const from = bySeat(m.b);
    const fx = from && isFinite(from.sx) ? from.sx : geom.cx, fy = from && isFinite(from.sy) ? from.sy : geom.cy;
    fly(w, fx, fy, 480, () => {
      w.jv += 4; w.squash = 10; w.rv += (r() < .5 ? -1 : 1) * 3;
      if (window.AvSound) window.AvSound.play('golpe', { rate: 1.5, gain: .35 });
      if (r() < .25) set(w, 'trip', 70, 'dizzy');
      const who = (m.n || '').trim();
      let txt;
      if (w.out) txt = pick(J.ghost, r);
      else if (m.b === m.s) txt = pick(J.self, r);
      else if (r() < .2) txt = pick(SELFNAME, r)(w.name);
      else if (who && r() < .45) txt = pick(NAMED, r)(who);
      else txt = r() < .3 ? (w.bot ? pick(J.bot, r) : pick(IDLE[idleTier(w.s)], r)) : pick(J.bonk, r);
      say(w, txt);
    });
  }
  function tickled(w, m) {
    if (['laugh', 'drag', 'fall', 'flat', 'trip'].includes(w.state)) return;
    set(w, 'laugh', 70, 'walk'); say(w, pick(J.tickle, seeded('tickle', m.s, m.t)));
  }

  // ---------- Interaccion local ----------
  let drag = null;
  function grab(w, e) {
    if (!on || reduce || !canTouch || e.button > 0 || !e.target.closest('.hit')) return;
    e.preventDefault();
    drag = { w, id: e.pointerId, x0: e.clientX, y0: e.clientY, moved: false, sent: 0 };
    try { w.el.setPointerCapture(e.pointerId); } catch (_) { /* sin captura */ }
  }
  function onMove(e) {
    if (!drag || e.pointerId !== drag.id || !felt || !geom) return;
    const w = drag.w;
    if (!drag.moved && Math.hypot(e.clientX - drag.x0, e.clientY - drag.y0) < 6) return;
    const fr = felt.getBoundingClientRect();
    w.x = clamp(e.clientX - fr.left, 0, fr.width);
    w.y = clamp(e.clientY - fr.top + w.top * .45, w.top, fr.height);
    const p = tableOf(w.x, w.y), t = performance.now();
    if (!drag.moved) {
      drag.moved = true; w.state = 'walk'; set(w, 'drag'); w.remote = false;
      say(w, pick(J.grab, seeded('grab', w.seat, p.phi.toFixed(3))));
      send('grab', w, p.phi, p.rho); drag.sent = t;
    } else if (t - drag.sent >= 100) { send('move', w, p.phi, p.rho); drag.sent = t; }
  }
  function onUp(e) {
    if (!drag || e.pointerId !== drag.id) return;
    const { w, moved } = drag;
    drag = null;
    if (moved) {
      if (!geom) return;
      const p = tableOf(w.x, w.y), m = { p: +p.phi.toFixed(3), r: p.rho, t: now() };
      send('drop', w, m.p, m.r);
      w.dropSeen = true;
      landAt(w, m, true);
    } else {
      // Sin conexion con el servidor, al menos lo ve quien toco.
      const m = { s: w.seat, b: myseat(), n: '', t: now() };
      send('tap', w).then(ok => { if (!ok) bonk(w, m); });
    }
  }
  const myseat = () => { const me = [...ws.values()].find(x => x.me); return me ? me.seat : -1; };
  function tickle(w, e) {
    if (e.pointerType !== 'mouse' || drag || !on || reduce || !canTouch) return;
    w.tickleT = (w.tickleT || 0) + Math.hypot(e.movementX || 0, e.movementY || 0);
    const t = performance.now();
    if (w.tickleT > 220 && t - w.tickleAt > 1500) {
      w.tickleT = 0; w.tickleAt = t;
      if (!['laugh', 'drag', 'fall', 'flat', 'trip'].includes(w.state)) send('tickle', w).then(ok => { if (!ok) tickled(w, { s: w.seat, t: now() }); });
    }
  }

  // ---------- Historial: reacciones a lo publico ----------
  // Cada evento tiene su semilla (partida + numero de evento): todas las
  // pantallas eligen la misma reaccion y la misma frase.
  const nameIn = (txt, re) => { const m = re.exec(txt || ''); return m ? byName(m[1].trim()) : null; };
  // Quien jugo por ultimo y quien sumo al acumulado: los culpables de saltos
  // y de los +N, para burlarse o enojarse con nombre.
  let lastPlay = -1, lastStack = -1;
  function track(ev) {
    if (ev.type === 'play') { lastPlay = ev.seat; if (addsToStack(ev)) lastStack = ev.seat; }
    if (ev.type === 'stack_taken') lastStack = -1;
  }
  function react(ev) {
    const w = bySeat(ev.seat), txt = ev.text, r = seeded('ev', ev.seq);
    const byPlay = lastPlay !== ev.seat ? bySeat(lastPlay) : null, byStack = lastStack !== ev.seat ? bySeat(lastStack) : null;
    track(ev);
    switch (ev.type) {
      case 'start':
        alive().forEach((o, i) => { const line = pick(INTRO, r)(o.name); setTimeout(() => { set(o, 'hop', 26, 'walk'); say(o, line, 2600); }, 200 + i * 700); });
        break;
      case 'play':
        if (!w) break;
        set(w, 'throw', 30, 'walk');
        if (addsToStack(ev)) {
          if (r() < .6) say(w, pick(J.stack, r));
          // Quien venia sumando se la devuelve: se enoja con nombre.
          else if (byStack && r() < .7) angryAt(byStack, w, pick(ANGRY, r)(w.name));
        } else if (r() < .15) say(w, pick(J.play, r));
        break;
      case 'draw':
        if (w) { set(w, 'catch', 34, 'walk'); if (r() < .25) say(w, pick(J.draw, r)); }
        break;
      case 'stack_taken': {
        if (!w) break;
        const n = clamp(parseInt((/robo (\d+)|\+(\d+)/.exec(txt) || []).slice(1).find(Boolean), 10) || 4, 2, 10);
        const buried = pick(J.buried, r);
        // El culpable se burla con nombre; la victima, al levantarse, se enoja con el.
        const culprit = byStack && !byStack.out ? byStack : null;
        const o = alive().filter(x => x !== w && x !== culprit).map(x => [r(), x]).sort((a, b) => a[0] - b[0]).map(a => a[1]).slice(0, culprit ? 1 : 2);
        const laugh = pick(J.laugh, r), mock = pick(TAUNT, r)(w.name), mad = culprit ? pick(ANGRY, r)(culprit.name) : '', payback = culprit && r() < .5;
        if (!ev.meteor && !w.out) {
          set(w, 'cower', 999);
          rain(w, n, () => { set(w, 'flat', 110, 'dizzy'); say(w, buried); });
        }
        setTimeout(() => {
          if (culprit) taunt(culprit, w, mock);
          o.forEach((x, i) => setTimeout(() => { set(x, 'laugh', 80, 'walk'); if (i === 0 && !culprit) say(x, laugh); }, i * 300));
        }, n * 110 + 500);
        if (culprit) setTimeout(() => { angryAt(w, culprit, mad); if (payback) setTimeout(() => throwAt(w, culprit, () => { culprit.jv += 4; culprit.squash = 10; set(culprit, 'dizzy', 50, 'walk'); }), 900); }, n * 110 + 2700);
        break;
      }
      case 'skip':
        if (!w) break;
        if (/salta a todos/.test(txt)) { set(w, 'cheer', 60, 'walk'); say(w, pick(J.skipAll, r)); alive().filter(x => x !== w).forEach(x => set(x, 'dizzy', 60, 'walk')); }
        else {
          set(w, 'trip', 80, 'dizzy');
          const who = byPlay && !byPlay.out ? byPlay : null;
          if (who && r() < .65) {
            const mock = pick(SKIPT, r)(w.name), mad = pick(ANGRY, r)(who.name);
            say(w, pick(J.skipped, r));
            setTimeout(() => taunt(who, w, mock), 500);
            setTimeout(() => angryAt(w, who, mad), 2600);
          } else say(w, pick(J.skipped, r));
        }
        break;
      case 'reverse':
        alive().forEach((o, i) => setTimeout(() => set(o, 'spin', 40, 'walk'), i * 70));
        { const o = w || pick(alive(), r); if (o) say(o, pick(J.reverse, r)); }
        break;
      case 'swap': {
        const o = nameIn(txt, /intercambia mano con (.+)$/);
        if (!w || !o) break;
        const a = r() < .5 ? pick(J.swap, r) : `\u00a1Dame eso, ${o.name}!`, b = r() < .5 ? pick(J.swapped, r) : pick(ANGRY, r)(w.name);
        say(w, a);
        throwAt(w, o);
        setTimeout(() => { say(o, b); throwAt(o, w); }, 500);
        break;
      }
      case 'rotate':
        alive().forEach((o, i) => setTimeout(() => set(o, 'spin', 50, 'walk'), i * 90));
        { const o = w || pick(alive(), r); if (o) say(o, pick(J.rotate, r)); }
        break;
      case 'roulette':
        if (w && /debe elegir/.test(txt)) { set(w, 'spin', 70, 'dizzy'); say(w, pick(J.roulette, r)); }
        break;
      case 'discard_all':
        if (w) { set(w, 'cheer', 70, 'walk'); say(w, pick(J.discardAll, r)); for (let i = 0; i < 5; i++) setTimeout(() => confettiCard(w), i * 90); }
        break;
      case 'call_last':
        if (w) {
          set(w, 'shout', 80, 'walk'); say(w, '\u00a1\u00daLTIMA!', 2200, true);
          const o = pick(alive().filter(x => x !== w), r), line = pick(LASTCALL, r)(w.name);
          if (o) setTimeout(() => { set(o, 'cower', 50, 'walk'); say(o, line); }, 1500);
        }
        break;
      case 'accuse': {
        const o = nameIn(txt, /acuso a (.+?):/);
        if (!w) break;
        say(w, pick(J.accuse, r));
        const b = pick(J.accused, r);
        const mad = pick(ANGRY, r)(w.name);
        if (o) throwAt(w, o, () => { set(o, 'trip', 70, 'dizzy'); say(o, b); setTimeout(() => angryAt(o, w, mad), 2300); });
        break;
      }
      case 'out_of_turn_penalty':
        if (w) { set(w, 'trip', 80, 'dizzy'); say(w, pick(J.oot, r)); }
        break;
      case 'turn_timeout':
        if (w) { const line = pick(J.timeout, r); set(w, 'sleep', 90, 'hop'); setTimeout(() => say(w, line), 1300); }
        break;
      case 'time_up':
        { const o = pick(alive(), r); if (o) say(o, pick(J.timeUp, r)); }
        break;
      case 'win':
        if (w) celebrate(w);
        break;
      case 'eliminated':
        break; // lo maneja sync() al ver el asiento is-out
    }
  }
  // Fin de partida: el ganador va a bailar al pano libre junto a su asiento
  // (a mitad de camino del siguiente, asi el asiento no lo tapa) y los demas
  // lo rodean aplaudiendo. Las posiciones salen de los asientos: iguales para
  // todos.
  function celebrate(w) {
    if (w.party || !N()) return;
    w.party = true;
    const r = seeded('win', w.seat), n = N(), u = n / (2 * Math.PI);
    const spot = w.k + .5;
    goTo(w, spot, 1, 1600, 'dance');
    say(w, pick(J.win, r), 3200, true);
    const sore = pick(alive().filter(o => o !== w), r), soreLine = pick(LOSER, r)(w.name);
    if (sore) setTimeout(() => angryAt(sore, w, soreLine, 2600), 4200);
    alive().filter(o => o !== w).forEach((o, i) => {
      const line = pick(J.clap, r);
      setTimeout(() => { goTo(o, spot + (i % 2 ? 1 : -1) * (.34 + .16 * Math.floor(i / 2)) * u, 1, 1600, 'clap'); if (i < 2) setTimeout(() => say(o, line), 900); }, 300 + i * 150);
    });
  }
  function goTo(w, phi, rho, ms, after) {
    if (w.state === 'drag') { w.state = 'walk'; w.remote = false; }
    travel(w, phi, rho, ms);
    w.after = after; w.state = 'walk'; set(w, 'goto');
  }
  function confettiCard(w) {
    if (!stage || reduce) return;
    const c = document.createElement('span');
    c.className = 'mn-card';
    stage.appendChild(c);
    const x = w.x, y = w.y - w.top * w.depth, dx = rnd(-90, 90) * K * 2, up = rnd(80, 160) * K * 2;
    c.animate([
      { transform: `translate(${x}px, ${y}px) rotate(0)`, opacity: 1 },
      { transform: `translate(${x + dx / 2}px, ${y - up}px) rotate(${rnd(-300, 300)}deg)`, opacity: 1, offset: .45 },
      { transform: `translate(${x + dx}px, ${y - up * .2}px) rotate(${rnd(-600, 600)}deg)`, opacity: 0 }
    ], { duration: 1100, easing: 'ease-out' }).onfinish = () => c.remove();
  }

  // Six Seven: cuentan las cartas jugadas, aunque cambie el asiento o
  // haya robos y pases entre ellas. El reparto inicial y los +6 no cuentan.
  let lastWasSix = false, pendingSixSeven = false, sixSevenAt = -Infinity;
  function syncSixSeven(table, fresh, live) {
    if (lastSeq < 0) lastWasSix = false;
    const enabled = live && !finished && !document.hidden;
    if (!enabled) {
      pendingSixSeven = false;
      sixSevenAt = -Infinity;
    }
    for (const ev of fresh) {
      if (ev.type !== 'play') continue;
      const number = / jugo (?:Rojo|Amarillo|Verde|Azul) ([67])$/.exec(ev.text)?.[1];
      if (enabled && lastWasSix && number === '7') pendingSixSeven = true;
      lastWasSix = number === '6';
    }
    // Con la regla del 7, esperar a que se cierre la eleccion de mano.
    if (pendingSixSeven && table.dataset.phase !== 'choose_swap') {
      pendingSixSeven = false;
      sixSevenAt = performance.now() + 320;
    }
  }

  // Palmas hacia arriba. Cada codo flexiona en sentido opuesto y el
  // numero viaja con la mano, siempre legible mirando de frente.
  function sixSevenArms(w, beat) {
    const { r, g } = w;
    if (beat === null) {
      if (r.palms) {
        r.palms.remove();
        r.palms = null;
        r.aB.style.display = r.aF.style.display = '';
      }
      return;
    }
    if (!r.palms) {
      const skin = r.aF.firstElementChild.getAttribute('stroke');
      r.aB.style.display = r.aF.style.display = 'none';
      r.body.insertAdjacentHTML('beforeend', `<g class="mn-six-seven" fill="${skin}" stroke-linecap="round" stroke-linejoin="round" pointer-events="none">
        ${[-1, 1].map(side => `<g>
          <path stroke="${skin}" stroke-width="6" fill="none"/>
          <g>
            <path transform="scale(${side} 1)" d="M-6 2L-10-6Q-10-10-6-8L-2-4L10-6Q16-6 12-1Q4 6-6 2Z" stroke="#432341" stroke-width="1.6"/>
            <text y="-13" text-anchor="middle" fill="${side < 0 ? '#ffe45b' : '#6cfff5'}" stroke="#291747" stroke-width="6" paint-order="stroke" font-size="39" font-weight="900">${side < 0 ? 6 : 7}</text>
          </g>
        </g>`).join('')}
      </g>`);
      r.palms = r.body.lastElementChild;
    }
    for (let i = 0; i < 2; i++) {
      const side = i ? 1 : -1, arm = r.palms.children[i];
      const x = i ? g.fx : g.bx, elbow = x + side * 14;
      const angle = .48 - side * beat * .78;
      const px = elbow + side * 29 * Math.cos(angle), py = g.fy + 10 - 29 * Math.sin(angle);
      arm.firstElementChild.setAttribute('d', `M${x} ${g.fy}L${elbow} ${g.fy + 10}L${px} ${py}`);
      arm.lastElementChild.setAttribute('transform', `translate(${px} ${py})`);
    }
  }

  // ---------- Bucle ----------
  function step(w, f, T) {
    w.st += f;
    if (w.state === 'drag') {
      if (!w.remote) return; // lo lleva el puntero de esta pantalla
      // Si quien lo llevaba se fue sin soltarlo, cae solo.
      if (performance.now() - w.dragAt > 3000) { const d = w.dragTo; landAt(w, { p: d.phi, r: d.rho, t: T }, true); }
      else {
        const [tx, ty] = scr(w.dragTo.phi, w.dragTo.rho), k = Math.min(1, .3 * f);
        if (!isFinite(w.x)) { w.x = tx; w.y = ty; }
        w.x += (tx - w.x) * k; w.y += (ty - w.y) * k;
        return;
      }
    }
    const p = pos(w, T), [x, y] = scr(p.phi, p.rho);
    if (!isFinite(w.x)) { w.x = x; w.y = y; }
    const dx = x - w.x, v = Math.hypot(dx, y - w.y) * 60 / Math.max(f, .1);
    w.x = x; w.y = y;
    w.vel += (Math.min(v, 400) - w.vel) * Math.min(1, .2 * f);
    if (Math.abs(dx) > .05 * f && w.state !== 'fall') w.face = dx > 0 ? 1 : -1;
    if (w.vel > 4) w.p += f * (.16 + w.vel / 260);
    if (w.state === 'fall' && (!w.anc || T >= w.anc.t1)) { land(w); return; }
    if (w.state === 'goto' && (!w.anc || T >= w.anc.t1)) { set(w, w.after || 'walk', 99999); return; }
    if (w.dur && w.st >= w.dur && !['goto', 'fall', 'drag'].includes(w.state)) {
      if (w.state === 'smash') { impact(w); return; } // por si nunca llego a caer
      const n = w.next || 'walk';
      set(w, n, n === 'dizzy' ? 60 : n === 'hop' ? 26 : n === 'smash' ? 400 : 0, 'walk');
    }
  }

  function render(w, f, beat = null) {
    const r = w.r, g = w.g, s = w.s, state = w.state;
    if (!r || !isFinite(w.x)) return;
    // Salto: resorte simple; los estados de salto lo empujan.
    if (w.kick) { w.kick = false; if (state === 'hop') w.jv += 6; if (state === 'throw') w.jv += 2.5; if (state === 'smash') { w.jv += 10; w.air = false; } }
    if ((state === 'cheer' || state === 'dance' || state === 'shout') && w.jump <= 0 && w.st % 34 < f) w.jv += state === 'dance' ? 5 : 4;
    if ((state === 'angry' || state === 'rage') && w.jump <= 0 && w.st % (state === 'rage' ? 16 : 24) < f) w.jv += state === 'rage' ? 3 : 2.2;
    w.jump += w.jv * f; w.jv -= .55 * f;
    if (state === 'smash' && w.jump > 0) w.air = true;
    if (w.jump <= 0) {
      if (w.jv < -2) w.squash = Math.max(w.squash || 0, Math.min(12, -w.jv * 1.6));
      w.jump = 0; w.jv = 0;
      if (state === 'smash' && w.air) { w.air = false; impact(w); return render(w, 0, beat); }
    }
    const role = w.state === 'drag' || w.out ? null : w.cameo;
    if (w.out || w.meteor || state === 'drag' || state === 'fall') beat = null;
    const dancing = beat !== null;
    const st = dancing ? 'sixSeven' : role?.pose || w.state;
    sixSevenArms(w, beat);
    const x = role ? w.x + (geom.cx + role.x * geom.a / R - w.x) * role.mix : w.x;
    const y = role ? w.y + (geom.cy + role.y * geom.b / R - w.y) * role.mix : w.y;
    const scale = role?.scale ?? 1;
    const ghost = w.out && !w.dying, mad = MAD.has(st);
    const moving = !['drag', 'fall'].includes(st) && !PIN.has(st) && w.vel > 4, run = moving && w.vel > 70;
    const sp = Math.sin(w.p), a = moving ? 1 : 0;
    const lift = Math.abs(sp) * Math.max(1, 5 - s * .45) * a;
    // Giro del cuerpo: caidas y mareos.
    let rot = dancing ? beat * 6 : 0;
    if (st === 'flat') rot = -84 * w.face * Math.min(1, w.st / 8);
    if (st === 'trip') rot = 80 * w.face * Math.min(1, w.st / 6);
    if (st === 'dizzy') rot = Math.sin(w.st * .25) * 10;
    if (st === 'rage') rot = Math.sin(w.st * 1.3) * 7;
    if (st === 'smash') rot = -20 * w.face;
    if (st === 'laugh') rot = Math.sin(w.st * .9) * 6;
    if (st === 'drag') rot = Math.sin(w.st * .2) * 14;
    w.rv += (rot - w.rot) * .25 * f; w.rv *= .7; w.rot += w.rv;
    let face = dancing ? 1 : role?.face || w.face;
    if (st === 'spin') face = Math.cos(w.st * .5) >= 0 ? w.face : -w.face;
    let sq = dancing ? .06 * (1 - beat * beat) : 0;
    if (w.squash > 0) { sq = w.squash / 12 * .22; w.squash -= f; }
    if (st === 'cower') sq = .18;
    if (st === 'sleep') sq = .12;
    const sx = 1 + sq, sy = 1 - sq;
    let ghostY = 0, op = 1;
    if (ghost) { ghostY = 14 + Math.sin(w.st * .06) * 6; op = .55; if (w.rise > 0) { w.rise = Math.max(0, w.rise - f / 90); ghostY += w.rise * 60; } }
    // Profundidad: lo de arriba queda mas lejos (mas chico y detras).
    w.depth = .78 + .22 * clamp(((y - geom.cy) / geom.b + 1) / 2, 0, 1);
    const d = w.depth * (st === 'drag' ? 1.12 : 1);
    const shake = st === 'rage' ? Math.sin(w.st * 2.1) * 2.5 : st === 'angry' ? Math.sin(w.st * 1.7) * 1.2 : 0;
    w.el.style.transform = `translate(${(x + shake).toFixed(1)}px, ${(y - (w.jump + ghostY) * K * 2).toFixed(1)}px) scale(${scale})`;
    w.el.classList.toggle('is-ghost', ghost);
    w.el.style.zIndex = String(Math.round(y) + (st === 'drag' ? 5000 : 0));
    w.fig.style.transform = `scale(${(d * face).toFixed(3)}, ${d.toFixed(3)}) rotate(${(w.rot * face).toFixed(1)}deg)`;
    w.fig.style.opacity = op;
    const headY = y - (w.jump + ghostY) * K * 2 - w.top * d * scale;
    if (w.meteor) {
      const head = (g.fl - g.hy) * sy + (191 - g.fl) + lift;
      fallMeteor(w, x + shake, y - (w.jump + ghostY) * K * 2 - head * K * d * scale);
    }
    w.mark.style.transform = `translate(${x.toFixed(1)}px, ${(headY - 4).toFixed(1)}px)`;
    if (w.bub.classList.contains('on')) w.bub.style.transform = `translate(${x.toFixed(1)}px, ${(headY - (w.actor && !finished ? 20 : 8)).toFixed(1)}px) translate(-50%, -100%)`;
    r.body.setAttribute('transform', `translate(0 ${-lift}) translate(${X} ${g.fl}) scale(${sx} ${sy}) translate(${-X} ${-g.fl})`);
    let legA = sp * (run ? 38 : 26) * a;
    if (st === 'drag' || st === 'fall' || st === 'flat' || st === 'trip' || st === 'cower') legA = Math.sin(w.st * .7) * 22;
    if (st === 'dance') legA = Math.sin(w.st * .35) * 24;
    if (role?.kick != null) legA = role.kick;
    const legs = ghost ? 0 : 1;
    r.lL.setAttribute('transform', `rotate(${legA} 145 ${g.ly})`); r.lR.setAttribute('transform', `rotate(${-legA} 155 ${g.ly})`);
    r.lL.setAttribute('opacity', legs); r.lR.setAttribute('opacity', legs); r.shadow.setAttribute('opacity', ghost ? .3 : 1);
    const idle = st === 'idle' || (st === 'walk' && !moving);
    const headT = `rotate(${Math.sin(w.p + 1) * 4 * a + (st === 'dizzy' ? Math.sin(w.st * .3) * 10 : 0) + (idle ? Math.sin(w.st * .04) * 7 : 0)} ${X} ${g.hy + g.hr})`;
    r.head.setAttribute('transform', headT); r.hairBack.setAttribute('transform', headT);
    let armF = sp * 20 * a, armB = 0;
    if (run) armF = -50 + sp * 25;
    if (st === 'throw') armF = w.st < 12 ? 40 + w.st * 4 : -150 + Math.min(1, (w.st - 12) / 10) * 120;
    if (st === 'catch') { armF = -70; armB = 70; }
    if (st === 'cheer' || st === 'shout' || st === 'drag' || st === 'fall') { armF = -150 + Math.sin(w.st * .5) * 20; armB = 150 - Math.sin(w.st * .5) * 20; }
    if (st === 'dance') { armF = -100 + Math.sin(w.st * .2) * 60; armB = 100 + Math.sin(w.st * .2 + 1.5) * 60; }
    if (st === 'laugh') { armF = 50 + Math.sin(w.st * .8) * 15; armB = -50; }
    if (st === 'clap') { const u = Math.abs(Math.sin(w.st * .3)); armF = -60 - u * 20; armB = 60 + u * 20; }
    if (st === 'cower') { armF = -160; armB = 160; }
    if (st === 'flat' || st === 'trip') { armF = -120 + Math.sin(w.st * .6) * 30; armB = 120; }
    if (st === 'sleep') { armF = 25; armB = -25; }
    if (st === 'angry' || st === 'rage') { const u = Math.sin(w.st * (st === 'rage' ? .9 : .6)); armF = -110 + u * 45; armB = 110 - u * 45; }
    if (st === 'smash') { armF = -170; armB = 170; }
    if (st === 'fix') { armF = -110 + Math.abs(Math.sin(w.st * .35)) * 120; armB = 30; }
    if (ghost) { armF = -40 + Math.sin(w.st * .08) * 30; armB = 40 - Math.sin(w.st * .08) * 30; }
    r.aF.setAttribute('transform', `rotate(${armF} ${g.fx} ${g.fy})`);
    r.aB.setAttribute('transform', `rotate(${armB} ${g.bx} ${g.fy})`);
    r.held.setAttribute('opacity', st === 'throw' && w.st < 14 ? 1 : 0);
    r.halo.setAttribute('opacity', ghost ? 1 : 0);
    r.rage.setAttribute('opacity', mad ? (.38 + Math.sin(w.st * .4) * .12).toFixed(2) : 0);
    r.brows.setAttribute('opacity', mad || st === 'fix' ? 1 : 0);
    if (mad && w.st % 18 < f) puff(w);
    // Parpadeo, siesta y boca abierta al hablar o gritar.
    w.blink -= f;
    if (w.blink < 0) { w.lids = 7; w.blink = rnd(120, 320); }
    const shut = st === 'sleep' || st === 'flat' || (w.lids -= f) > 0;
    r.lids.setAttribute('opacity', shut ? 1 : 0);
    const open = (dancing && Math.abs(beat) > .55) || st === 'shout' || st === 'laugh' || st === 'cower' || st === 'rage' || st === 'smash' || (w.talkT -= f) > 0 && Math.sin(w.st * .9) > 0;
    r.mO.setAttribute('opacity', open ? 1 : 0); r.mN.setAttribute('opacity', open ? 0 : 1);
    if (st === 'sleep' && w.st % 50 < f) zzz(w, x, y);
  }
  // Vapor de enojo que sale de la cabeza.
  function puff(w) {
    if (!stage) return;
    const z = document.createElement('span');
    z.className = 'mn-puff';
    stage.appendChild(z);
    const side = Math.random() < .5 ? -1 : 1, x = w.x + side * 12 * K * 2, y = w.y - w.top * w.depth;
    z.animate([{ transform: `translate(${x}px, ${y}px) scale(.4)`, opacity: .9 }, { transform: `translate(${x + side * 14}px, ${y - 26}px) scale(1.4)`, opacity: 0 }], { duration: 900, easing: 'ease-out' }).onfinish = () => z.remove();
  }
  function zzz(w, footX, footY) {
    if (!stage) return;
    const z = document.createElement('span');
    z.className = 'mn-z'; z.textContent = 'z';
    stage.appendChild(z);
    const x = footX + 10 * K * 2, y = footY - w.top * w.depth;
    z.animate([{ transform: `translate(${x}px, ${y}px) scale(.6)`, opacity: 0 }, { transform: `translate(${x + 14}px, ${y - 24}px) scale(1)`, opacity: 1, offset: .4 }, { transform: `translate(${x + 26}px, ${y - 48}px) scale(1.3)`, opacity: 0 }], { duration: 1600 }).onfinish = () => z.remove();
  }

  // Charla: la hora del servidor se parte en tramos de 9 s; cada tramo tiene
  // su semilla, asi que en todas las pantallas habla el mismo muneco y dice
  // lo mismo.
  const CHAT_MS = 9000;
  function chat(slot) {
    const r = rng(mixi(hash(game), slot)), a = alive();
    if (r() < .45 || !a.length) return;
    if (a.length < 2 || r() < .25) { const w = pick(a, r); say(w, w.bot && r() < .5 ? pick(J.bot, r) : pick(IDLE[idleTier(w.s)], r)); return; }
    // Burla por tamano: solo con la cantidad de cartas, que todos ven.
    if (r() < .3) {
      const bySize = [...a].sort((x, y) => y.count - x.count || x.seat - y.seat), fat = bySize[0], thin = bySize[bySize.length - 1];
      if (fat.count >= 10 && fat.count > bySize[1].count) {
        const o = pick(a.filter(x => x !== fat), r), q = pick(FATO, r)(fat.name), ans = pick(FATA, r);
        taunt(o, fat, q); setTimeout(() => angryAt(fat, o, ans), 1700);
        return;
      }
      if (thin.count > 0 && thin.count <= 2) {
        const o = pick(a.filter(x => x !== thin), r), q = pick(LITTLE, r)(thin.name), ans = pick(LITTLEA, r);
        set(o, 'shout', 60, 'walk'); say(o, q); setTimeout(() => say(thin, ans, 2200), 1700);
        return;
      }
    }
    const T = now(), w = pick(a, r), wp = pos(w, T).phi, n = N();
    const dist = x => { const d = mod(pos(x, T).phi - wp, n); return Math.min(d, n - d); };
    const o = a.filter(x => x !== w).sort((x, y) => dist(x) - dist(y) || x.seat - y.seat)[0];
    const [q, ans] = r() < .6 ? pick(BANTER, r)(w.name, o.name) : pick(CHATS, r);
    const fight = r() < .3, fl = pick(FIGHT, r);
    set(w, 'idle', 240, 'walk'); set(o, 'idle', 240, 'walk');
    w.face = o.x > w.x ? 1 : -1; o.face = -w.face;
    say(w, q, 2200);
    setTimeout(() => say(o, ans, 2400), 1700);
    // A veces terminan a los cartazos.
    if (fight) setTimeout(() => { angryAt(w, o, fl, 2000); setTimeout(() => throwAt(w, o, () => { o.jv += 4; o.squash = 10; set(o, 'dizzy', 50, 'walk'); }), 700); }, 3600);
  }

  function loop(t) {
    if (!running) return;
    const f = Math.min(3, (t - last) / 16.67 || 1); last = t;
    if (geom && stage && stage.isConnected && N()) {
      const T = now();
      // Tres ciclos de 680 ms con el mismo pulso para todos los munecos.
      const elapsed = t - sixSevenAt;
      const beat = elapsed >= 0 && elapsed < 2040 ? Math.sin(elapsed * 2 * Math.PI / 680) : null;
      ws.forEach(w => { step(w, f, T); render(w, f, beat); });
      const slot = Math.floor(T / CHAT_MS);
      if (slot !== chatSlot) { if (chatSlot !== null && !finished) chat(slot); chatSlot = slot; }
    }
    requestAnimationFrame(loop);
  }
  function start() {
    if (running || reduce || !on || document.hidden) return;
    running = true; last = performance.now(); chatSlot = null; requestAnimationFrame(loop);
  }
  function stop() { running = false; }
  // Movimiento reducido: quietos frente a su asiento, sin bucle.
  function still() { if (!reduce || !geom || !N()) return; ws.forEach(w => { w.vel = 0; [w.x, w.y] = scr(w.k, 1); render(w, 0); }); }

  // Usa las mismas caras y colores que la mesa. Esta escena no tiene
  // interacciones, temporizadores ni estado propio de la partida.
  function victoryFigure(p, royal) {
    const s = clamp(stageOf(p.count), 2, royal ? 3 : 2);
    const template = document.createElement('template');
    template.innerHTML = draw(lookOf(p.name, p.color, p.bot), s, royal).trim();
    const svg = template.content.firstElementChild;
    const g = geo(s), half = g.rx + 16, top = topOf(s) - (royal ? 3 : 9);
    svg.setAttribute('viewBox', `${X - half} ${top} ${2 * half} ${196 - top}`);
    svg.setAttribute('preserveAspectRatio', 'xMidYMax meet');
    if (royal) {
      svg.querySelector('.lgL').setAttribute('transform', 'rotate(24 145 180)');
      svg.querySelector('.lgR').setAttribute('transform', 'rotate(-24 155 180)');
    } else {
      svg.querySelector('.armB path').setAttribute('d', `M${g.bx} ${g.fy} q-10 -7 -10 -16`);
      svg.querySelector('.armF path').setAttribute('d', `M${g.fx} ${g.fy} q10 -7 10 -16`);
    }
    return svg;
  }

  function paintVictory(table) {
    const stage = table && table.querySelector('[data-victory-stage]');
    if (!stage || stage.dataset.mascots === String(on)) return;
    stage.dataset.mascots = String(on);
    const royals = stage.querySelector('[data-victory-royals]');
    const seats = readSeats(table).sort((a, b) => a.seat - b.seat);
    const bySeat = new Map(seats.map(p => [p.seat, p]));
    const places = [...royals.querySelectorAll('[data-victory-seat]')];
    const winners = new Set(places.map(place => +place.dataset.victorySeat));
    royals.style.setProperty('--thrones', Math.min(4, places.length));
    places.forEach(place => {
      const puppet = place.querySelector('[data-victory-puppet]');
      const crown = puppet.querySelector('.victory-crown');
      const previous = puppet.querySelector('.victory-figure');
      if (previous) previous.remove();
      const seat = bySeat.get(+place.dataset.victorySeat);
      crown.toggleAttribute('hidden', !!(on && seat));
      if (on && seat) {
        const fig = victoryFigure(seat, true);
        fig.classList.add('victory-figure');
        puppet.appendChild(fig);
      }
    });
    const side = [stage.querySelector('[data-victory-left]'), stage.querySelector('[data-victory-right]')];
    side.forEach(el => el.replaceChildren());
    if (on) seats.filter(p => !winners.has(p.seat)).forEach((p, i) => {
      const el = document.createElement('div');
      el.className = 'victory-fan';
      el.style.setProperty('--cheer-delay', `${(i % 6) * .115}s`);
      const dancer = document.createElement('div');
      dancer.className = 'victory-dancer';
      dancer.appendChild(victoryFigure(p, false));
      const name = document.createElement('span');
      name.textContent = p.name;
      el.append(dancer, name);
      side[i % 2].appendChild(el);
    });
    side.forEach(el => {
      const count = el.children.length;
      el.style.setProperty('--crowd', Math.max(1, count < 3 ? count : Math.ceil(count / 2)));
      el.style.setProperty('--crowd-narrow', Math.max(1, Math.min(2, count)));
    });
  }

  // El reparto solo ofrece poses de dibujo. El paseo sigue su curso debajo
  // de la escena, y un arrastre o un gesto manual tiene prioridad.
  document.getElementById('board')?.addEventListener('table-cast', e => {
    if (!on || reduce || finished || !geom) return;
    alive().sort((a, b) => Number(a.actor) - Number(b.actor)).forEach(w => {
      const ready = () => on && !finished && !w.out && ws.get(w.seat) === w &&
        !['drag', 'fall', 'goto'].includes(w.state) && !w.el.dataset.gesture;
      if (!ready() || !isFinite(w.x)) return;
      e.detail.push({
        actor: w.actor, ready,
        x: (w.x - geom.cx) * R / geom.a, y: (w.y - geom.cy) * R / geom.b,
        show(pose) { w.cameo = pose; }
      });
    });
  });

  // Reacciones locales del ambiente. No interrumpir arrastres, jugadas,
  // travesuras ni celebraciones. No se manda nada al servidor.
  const ambiencePoses = {
    volcano: ['hop', 28, 'dizzy'], mist: ['cower', 65, 'walk'],
    wave: ['trip', 32, 'hop'], eclipse: ['sleep', 95, 'hop'],
    gifts: ['dance', 118, 'walk'], magnet: ['spin', 60, 'dizzy'],
    invasion: ['cower', 45, 'hop']
  };
  document.getElementById('board')?.addEventListener('table-ambience', e => {
    const pose = ambiencePoses[e.detail];
    if (!pose || !on || reduce || finished || !geom) return;
    alive().forEach(w => {
      if (w.state === 'walk' && !w.el.dataset.gesture) set(w, ...pose);
    });
  });

  // ---------- Montaje sobre la mesa ----------
  function attach() {
    const table = document.querySelector('#board .table');
    paintVictory(table);
    const f = table && table.querySelector('.felt');
    if (!f || !on) { hide(); paintWheel(); return; }
    if (!stage) {
      stage = document.createElement('div'); stage.className = 'munecos'; stage.setAttribute('aria-hidden', 'true');
      talk = document.createElement('div'); talk.className = 'munecos-talk'; talk.setAttribute('aria-hidden', 'true');
    }
    if (f !== felt) {
      felt = f;
      f.insertBefore(stage, f.firstChild ? f.firstChild.nextSibling : null);
      f.appendChild(talk);
      if (ro) ro.disconnect();
      if (window.ResizeObserver) { ro = new ResizeObserver(() => { measure(); still(); }); ro.observe(f); }
    }
    measure();
    const g = table.dataset.game || '';
    finished = table.dataset.phase === 'finished';
    canTouch = !!table.querySelector('#me-seat');
    if (g !== game) { clearMeteors(); game = g; lastSeq = -1; lastPlay = -1; lastStack = -1; ws.forEach(drop); ws.clear(); drops.clear(); }
    // Historial: solo lo nuevo; al entrar a la sala no se repite lo viejo.
    const items = [...table.querySelectorAll('.log-list li[data-seq]')].map(li => ({ seq: +li.dataset.seq, type: li.dataset.event, seat: +li.dataset.player, text: li.textContent }));
    const top = items.reduce((m, i) => Math.max(m, i.seq), lastSeq);
    sync(table, top);
    paintWheel();
    const fresh = items.filter(i => i.seq > lastSeq).sort((x, y) => x.seq - y.seq);
    const live = lastSeq >= 0 && !reduce;
    syncMeteor(table, live ? fresh : []);
    syncSixSeven(table, fresh, live);
    if (live) fresh.forEach((ev, i) => setTimeout(() => { if (on) react(ev); else track(ev); }, 120 + i * 320));
    else {
      fresh.forEach(track);
      // Partida recien empezada (p. ej. contra bots): igual se presentan.
      const st = fresh.find(e => e.type === 'start');
      if (st && top <= st.seq + 2 && !reduce) setTimeout(() => { if (on) react(st); }, 600);
    }
    lastSeq = top;
    if (finished) { const w = [...ws.values()].find(x => x.win); if (w) celebrate(w); }
    if (reduce) still(); else start();
  }

  function hide() { clearMeteors(); if (stage) { stage.remove(); talk.remove(); } felt = null; stop(); }

  function paint() {
    document.querySelectorAll('[data-munecos]').forEach(b => {
      b.setAttribute('aria-pressed', on ? 'true' : 'false');
      b.title = on ? 'Mu\u00f1ecos: visibles. Pulsa para ocultarlos' : 'Mu\u00f1ecos: ocultos. Pulsa para mostrarlos';
    });
  }
  document.addEventListener('click', e => {
    const b = e.target.closest && e.target.closest('[data-munecos]');
    if (!b) return;
    on = !on;
    try { localStorage.setItem(KEY, on ? '1' : '0'); } catch (_) { /* modo privado */ }
    paint();
    if (on) game = '';
    attach();
  });
  document.addEventListener('pointermove', onMove, { passive: true });
  document.addEventListener('pointerup', onUp);
  document.addEventListener('pointercancel', onUp);
  // #board cambia por clics (htmx) y por el canal en vivo (SSE): se vigila el
  // propio tablero y se vuelve a colgar la capa antes del siguiente cuadro.
  let pending = false;
  const board = document.getElementById('board');
  if (board) new MutationObserver(() => { if (!pending) { pending = true; queueMicrotask(() => { pending = false; attach(); }); } }).observe(board, { childList: true });
  motion.addEventListener('change', () => {
    reduce = motion.matches;
    if (reduce) {
      sixSevenAt = -Infinity;
      pendingSixSeven = false;
      clearMeteors();
      const table = felt?.closest('.table');
      if (table) syncMeteor(table, []);
      stop();
      ws.forEach(w => { w.cameo = null; });
      still();
    } else if (felt) start();
  });
  document.addEventListener('visibilitychange', () => { if (document.hidden) stop(); else if (felt) start(); });
  addEventListener('resize', () => { measure(); still(); });
  buildWheel();
  paint();
  attach();
})();
