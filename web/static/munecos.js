'use strict';
// Munecos de la mesa (idea y dibujo adaptados de MeriendaX).
//
// Cada jugador tiene un muneco que pasea por el pano, entre los asientos y
// el pozo, en el sentido de giro de la partida. Engorda con la cantidad de
// cartas que tiene en la mano (dato publico: el mismo numero que muestra su
// asiento) y reacciona solo a lo que todos ven en el historial: jugadas,
// robos, saltos, reversas, ULTIMA, acusaciones, eliminaciones y victorias.
// Nunca muestra ni sugiere cartas ocultas: las cartas que vuelan son dorsos.
//
// La capa (.munecos) vive dentro de .felt, debajo de los asientos y del
// pozo, asi no tapa nada que haga falta para jugar. htmx reemplaza #board en
// cada jugada: despues de cada swap la capa se vuelve a colgar del .felt
// nuevo y los munecos siguen donde estaban (el estado vive en este script).
//
// Tocar a un muneco le tira una carta (dorso), arrastrarlo lo levanta y al
// soltarlo cae sobre el pano. El interruptor "Munecos" del menu los oculta;
// la eleccion queda en este dispositivo. Con movimiento reducido quedan
// quietos junto a su asiento.
(() => {
  const KEY = 'unox-munecos';
  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const X = 150, FL = 183;
  // Cartas en la mano -> tamano (0 flaco ... 9 planeta con satelites).
  const T = [3, 5, 7, 9, 11, 14, 17, 21, 26];
  const stageOf = n => { let s = 0; while (s < T.length && n >= T[s]) s++; return s; };
  const R = 0.72; // radio del paseo en unidades del borde de la mesa
  const pick = a => a[Math.floor(Math.random() * a.length)];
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
<g class="head"><circle cx="${X}" cy="${hy}" r="${hr}" fill="${SK}"/>${chin}${h}
${eyes(look.eyes, g, SK)}${acc}${cheeks}${mouth}${sweat}${halo}</g>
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
  const idleLine = s => pick(IDLE[s < 1 ? 0 : s < 3 ? 1 : s < 5 ? 2 : s < 8 ? 3 : 4]);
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
    bump: ['\u00a1Permiso!', '\u00a1Ey, pas\u00e1!', 'Perd\u00f3n'],
    wake: ['\u00bfEh?', '\u00a1Estaba pensando!', 'Cinco minutos m\u00e1s...']
  };
  const CHATS = [
    ['\u00bfCu\u00e1ntas ten\u00e9s?', 'Secreto profesional'], ['\u00bfMe pas\u00e1s una carta?', 'Ni en sue\u00f1os'],
    ['\u00bfViste esa jugada?', 'La vi y me doli\u00f3'], ['\u00bfQui\u00e9n va ganando?', 'Yo, obvio'],
    ['\u00bfHacemos dieta de cartas?', 'Dale, despu\u00e9s de esta mano'], ['\u00bfVos barajaste?', 'Ni me mires']
  ];

  // ---------- Estado ----------
  let on = true, stage = null, talk = null, felt = null, ro = null, ws = new Map(), K = .5, geom = null;
  let lastSeq = -1, game = '', dirSign = 1, finished = false, running = false, last = 0, chatT = 600;
  try { on = localStorage.getItem(KEY) !== '0'; } catch (e) { /* modo privado */ }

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
  }
  const posAt = t => [geom.cx + geom.a * Math.cos(t), geom.cy + geom.b * Math.sin(t)];
  const thetaOf = (x, y) => Math.atan2((y - geom.cy) / geom.b, (x - geom.cx) / geom.a);
  const arc = t => Math.max(8, Math.hypot(geom.a * Math.sin(t), geom.b * Math.cos(t)));
  const norm = t => { t %= 2 * Math.PI; return t < 0 ? t + 2 * Math.PI : t; };
  const gap = (from, to) => { let d = norm(to - from); if (d > Math.PI) d -= 2 * Math.PI; return d; };

  // ---------- Munecos ----------
  function mk(p) {
    const el = document.createElement('div');
    el.className = 'mn' + (p.me ? ' is-me' : '');
    el.innerHTML = '<div class="mn-fig"></div><div class="mn-tag"></div>';
    // Globo y flecha de turno van en otra capa, encima de los asientos.
    const bub = document.createElement('div'), mark = document.createElement('div');
    bub.className = 'mn-bub'; mark.className = 'mn-mark';
    const w = {
      seat: p.seat, name: p.name, me: p.me, el, fig: el.querySelector('.mn-fig'), bub,
      tag: el.querySelector('.mn-tag'), mark, t: 0, face: 1, depth: 1, x: 0, y: 0, p: Math.random() * 6, jump: 0, jv: 0,
      rot: 0, rv: 0, state: 'walk', st: 0, dur: 0, next: null, talkT: 0, blink: rnd(60, 240), lids: 0,
      spd: rnd(.85, 1.15), count: -1, s: -1, key: '', dragged: 0, pend: 0, tickleT: 0
    };
    w.tag.textContent = p.me ? 'vos' : p.name;
    el.addEventListener('pointerdown', e => grab(w, e));
    el.addEventListener('pointermove', e => tickle(w, e));
    el.addEventListener('pointerenter', () => el.classList.add('is-hover'));
    el.addEventListener('pointerleave', () => el.classList.remove('is-hover'));
    return w;
  }

  function rebuild(w) {
    const crown = w.win, look = lookOf(w.name, w.color, w.bot);
    w.g = geo(w.s);
    w.fig.innerHTML = draw(look, w.s, crown);
    const q = k => w.fig.querySelector('.' + k);
    w.r = { body: q('bodyG'), lL: q('lgL'), lR: q('lgR'), belly: q('bellyG'), head: q('head'), hairBack: q('hairBack'), aB: q('armB'), aF: q('armF'), lids: q('lids'), held: q('held'), halo: q('halo'), mN: q('mN'), mO: q('mO'), shadow: q('shadow') };
    w.fig.querySelectorAll('.orbit').forEach(o => { const k = +o.dataset.k; Object.assign(o.style, { transformOrigin: `${X}px ${w.g.cy}px`, animationDuration: `${3.5 + k * 1.7}s`, animationDelay: `-${k}s` }); });
    w.fig.querySelectorAll('.hit').forEach(n => n.addEventListener('click', e => e.stopPropagation()));
    size(w);
  }
  function size(w) {
    Object.assign(w.fig.style, { width: `${300 * K}px`, height: `${200 * K}px`, left: `${-150 * K}px`, top: `${-191 * K}px`, transformOrigin: `${150 * K}px ${191 * K}px` });
    w.top = (191 - topOf(w.s)) * K;
  }

  // Sincroniza los munecos con los asientos de la mesa recien pintada.
  function sync(root) {
    const seats = readSeats(root);
    const keep = new Set();
    seats.forEach(p => {
      keep.add(p.seat);
      let w = ws.get(p.seat), fresh = false;
      if (!w || w.name !== p.name) {
        if (w) drop(w);
        w = mk(p); ws.set(p.seat, w); fresh = true;
        place(w, p);
      }
      const s = stageOf(p.count), key = [s, p.bot, p.win, p.color].join('|');
      const was = w.count;
      Object.assign(w, { count: p.count, bot: p.bot, win: p.win, color: p.color, danger: p.danger });
      if (key !== w.key) { const old = w.s; w.s = s; w.key = key; rebuild(w); if (!fresh && old >= 0 && s !== old) grow(w, s > old); }
      if (p.out && !w.out) { w.out = true; if (!fresh) die(w); else set(w, 'ghost'); }
      if (!p.out && w.out) { w.out = false; set(w, 'walk'); }
      if (p.actor && !w.actor && !fresh && !p.out && Math.random() < .12) say(w, pick(J.turn));
      if (p.danger && !w.dangerSaid && !fresh) { w.dangerSaid = true; say(w, pick(J.danger)); }
      if (!p.danger) w.dangerSaid = false;
      w.actor = p.actor;
      w.mark.classList.toggle('on', p.actor && !finished && !p.out);
      if (was >= 0 && p.count !== was) w.pend = 0;
      if (stage && w.el.parentNode !== stage) stage.appendChild(w.el);
      if (talk && w.bub.parentNode !== talk) talk.append(w.bub, w.mark);
    });
    ws.forEach((w, seat) => { if (!keep.has(seat)) { drop(w); ws.delete(seat); } });
  }

  function drop(w) { w.el.remove(); w.bub.remove(); w.mark.remove(); }

  // Arranca junto a su asiento.
  function place(w, p) {
    if (!geom) return;
    const fr = felt.getBoundingClientRect(), r = p.el.getBoundingClientRect();
    w.t = norm(thetaOf(r.left - fr.left + r.width / 2, r.top - fr.top + r.height / 2) + rnd(-.15, .15));
    w.home = w.t;
    if (!reduce) { w.jump = 40 + Math.random() * 40; w.jv = 0; set(w, 'land', 40, 'walk'); }
  }

  function set(w, state, dur = 0, next = null) {
    if (w.out && !['ghost', 'drag', 'fall'].includes(state)) state = 'ghost';
    w.state = state; w.st = 0; w.dur = dur; w.next = next; w.kick = true;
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
    if (Math.random() < .18) say(w, pick(fatter ? J.fatter : J.thinner));
  }
  function die(w) {
    say(w, pick(J.elim), 2600);
    set(w, 'ghost');
    w.rise = 1;
    setTimeout(() => { const o = alive().filter(x => x !== w); if (o.length) say(pick(o), pick(J.mourn)); }, 1200);
  }
  const alive = () => [...ws.values()].filter(w => !w.out);
  const bySeat = seat => ws.get(+seat);
  const byName = name => [...ws.values()].find(w => w.name === name);

  // ---------- Proyectiles: dorsos de carta ----------
  function fly(w, fromX, fromY, ms, onHit) {
    if (!stage || reduce) { if (onHit) onHit(); return; }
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

  // ---------- Interaccion ----------
  let drag = null;
  function grab(w, e) {
    if (!on || reduce || e.button > 0 || !e.target.closest('.hit')) return;
    e.preventDefault();
    drag = { w, id: e.pointerId, x0: e.clientX, y0: e.clientY, t0: performance.now(), moved: false };
    try { w.el.setPointerCapture(e.pointerId); } catch (_) { /* sin captura */ }
  }
  function onMove(e) {
    if (!drag || e.pointerId !== drag.id || !felt) return;
    const w = drag.w;
    if (!drag.moved && Math.hypot(e.clientX - drag.x0, e.clientY - drag.y0) < 6) return;
    if (!drag.moved) { drag.moved = true; set(w, 'drag'); say(w, pick(J.grab)); }
    const fr = felt.getBoundingClientRect();
    w.x = clamp(e.clientX - fr.left, 0, fr.width);
    w.y = clamp(e.clientY - fr.top + w.top * .45, w.top, fr.height);
  }
  function onUp(e) {
    if (!drag || e.pointerId !== drag.id) return;
    const { w, moved } = drag;
    drag = null;
    if (moved) {
      if (!geom) return;
      const t = norm(thetaOf(w.x, w.y));
      w.fall = { x0: w.x, y0: w.y, t, k: 0 };
      set(w, 'fall');
    } else bonk(w);
  }
  // Toque: le tiran una carta (dorso) desde el pozo.
  function bonk(w) {
    if (!geom || w.state === 'drag') return;
    if (w.state === 'sleep') { set(w, 'hop', 26, 'walk'); say(w, pick(J.wake)); return; }
    fly(w, geom.cx + rnd(-20, 20), geom.cy, 420, () => {
      w.jv += 4; w.squash = 10; w.rv += (Math.random() < .5 ? -1 : 1) * 3;
      if (window.AvSound) window.AvSound.play('golpe', { rate: 1.5, gain: .35 });
      if (Math.random() < .25) { set(w, 'trip', 70, 'dizzy'); }
      say(w, w.out ? pick(J.ghost) : Math.random() < .3 ? (w.bot ? pick(J.bot) : idleLine(w.s)) : pick(J.bonk));
    });
  }
  function tickle(w, e) {
    if (e.pointerType !== 'mouse' || drag || !on || reduce) return;
    w.tickleT = (w.tickleT || 0) + Math.hypot(e.movementX || 0, e.movementY || 0);
    if (w.tickleT > 220 && !['laugh', 'drag', 'fall', 'flat', 'trip'].includes(w.state)) {
      w.tickleT = 0; set(w, 'laugh', 70, 'walk'); say(w, pick(J.tickle));
    }
  }

  // ---------- Historial: reacciones a lo publico ----------
  const nameIn = (txt, re) => { const m = re.exec(txt || ''); return m ? byName(m[1].trim()) : null; };
  function react(ev) {
    const w = bySeat(ev.seat), txt = ev.text;
    switch (ev.type) {
      case 'start':
        alive().forEach((o, i) => setTimeout(() => { set(o, 'hop', 26, 'walk'); if (i === 0 || Math.random() < .3) say(o, pick(J.start)); }, i * 160));
        break;
      case 'play':
        if (!w) break;
        set(w, 'throw', 30, 'walk');
        if (/acumulo \+/.test(txt)) { if (Math.random() < .6) say(w, pick(J.stack)); } else if (Math.random() < .15) say(w, pick(J.play));
        break;
      case 'draw':
        if (w) { set(w, 'catch', 34, 'walk'); if (Math.random() < .25) say(w, pick(J.draw)); }
        break;
      case 'stack_taken': {
        if (!w) break;
        const n = clamp(parseInt((/robo (\d+)|\+(\d+)/.exec(txt) || []).slice(1).find(Boolean), 10) || 4, 2, 10);
        set(w, 'cower', 999);
        rain(w, n, () => { set(w, 'flat', 110, 'dizzy'); say(w, pick(J.buried)); });
        setTimeout(() => {
          const o = alive().filter(x => x !== w).sort(() => Math.random() - .5).slice(0, 2);
          o.forEach((x, i) => setTimeout(() => { set(x, 'laugh', 80, 'walk'); if (i === 0) say(x, pick(J.laugh)); }, i * 300));
        }, n * 110 + 500);
        break;
      }
      case 'skip':
        if (!w) break;
        if (/salta a todos/.test(txt)) { set(w, 'cheer', 60, 'walk'); say(w, pick(J.skipAll)); alive().filter(x => x !== w).forEach(x => set(x, 'dizzy', 60, 'walk')); }
        else { set(w, 'trip', 80, 'dizzy'); say(w, pick(J.skipped)); }
        break;
      case 'reverse':
        dirSign = -dirSign;
        alive().forEach((o, i) => setTimeout(() => set(o, 'spin', 40, 'walk'), i * 70));
        if (w) say(w, pick(J.reverse)); else { const o = pick(alive()); if (o) say(o, pick(J.reverse)); }
        break;
      case 'swap': {
        const o = nameIn(txt, /intercambia mano con (.+)$/);
        if (!w || !o) break;
        const a = w.t, b = o.t;
        say(w, pick(J.swap));
        setTimeout(() => say(o, pick(J.swapped)), 500);
        go(w, b); go(o, a);
        break;
      }
      case 'rotate':
        alive().forEach(o => set(o, 'run', 110, 'walk'));
        { const o = w || pick(alive()); if (o) say(o, pick(J.rotate)); }
        break;
      case 'roulette':
        if (w && /debe elegir/.test(txt)) { set(w, 'spin', 70, 'dizzy'); say(w, pick(J.roulette)); }
        break;
      case 'discard_all':
        if (w) { set(w, 'cheer', 70, 'walk'); say(w, pick(J.discardAll)); for (let i = 0; i < 5; i++) setTimeout(() => confettiCard(w), i * 90); }
        break;
      case 'call_last':
        if (w) { set(w, 'shout', 80, 'walk'); say(w, '\u00a1\u00daLTIMA!', 2200, true); }
        break;
      case 'accuse': {
        const o = nameIn(txt, /acuso a (.+?):/);
        if (!w) break;
        say(w, pick(J.accuse));
        if (o) throwAt(w, o, () => { set(o, 'trip', 70, 'dizzy'); say(o, pick(J.accused)); });
        break;
      }
      case 'out_of_turn_penalty':
        if (w) { set(w, 'trip', 80, 'dizzy'); say(w, pick(J.oot)); }
        break;
      case 'turn_timeout':
        if (w) { set(w, 'sleep', 90, 'hop'); setTimeout(() => say(w, pick(J.timeout)), 1300); }
        break;
      case 'time_up':
        { const o = pick(alive()); if (o) say(o, pick(J.timeUp)); }
        break;
      case 'win':
        if (w) celebrate(w);
        break;
    }
  }
  function celebrate(w) {
    if (w.party) return;
    w.party = true;
    set(w, 'dance', 99999);
    say(w, pick(J.win), 3200, true);
    alive().filter(o => o !== w).forEach((o, i) => setTimeout(() => { go(o, w.t + (i % 2 ? 1 : -1) * (.35 + .15 * Math.floor(i / 2)), 'clap'); if (i < 2) setTimeout(() => say(o, pick(J.clap)), 900); }, 300 + i * 150));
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
  // Ir corriendo a un punto del paseo por el camino mas corto.
  function go(w, t, then = 'walk') { w.goal = norm(t); w.after = then; set(w, 'goto'); }

  // ---------- Bucle ----------
  function step(w, f) {
    w.st += f;
    const s = w.s, base = (34 - s * 2.6) * w.spd * (K / .5);
    let v = 0;
    switch (w.state) {
      case 'walk': {
        v = base * dirSign;
        // No se pisan: el que alcanza a otro espera o le pide permiso.
        for (const o of ws.values()) {
          if (o === w || o.out !== w.out) continue;
          const d = gap(w.t, o.t) * arc(w.t) * dirSign;
          if (d > 0 && d < 34 * K * 2) { v *= .2; if (Math.random() < .002 * f) say(w, pick(J.bump)); break; }
        }
        if (Math.random() < .0016 * f) set(w, 'idle', rnd(80, 200), 'walk');
        break;
      }
      case 'run': v = base * 2.6 * dirSign; break;
      case 'goto': {
        const d = gap(w.t, w.goal);
        v = Math.sign(d) * base * 2.8;
        if (Math.abs(d) * arc(w.t) < 6) { w.t = w.goal; set(w, w.after === 'clap' ? 'clap' : w.after, w.after === 'clap' ? 99999 : 0, 'walk'); }
        break;
      }
      case 'ghost': v = base * .45 * dirSign; break;
      case 'fall': {
        const F = w.fall; F.k = Math.min(1, F.k + f / 24);
        const [tx, ty] = posAt(F.t), u = F.k * F.k;
        w.x = F.x0 + (tx - F.x0) * F.k; w.y = F.y0 + (ty - F.y0) * u;
        if (F.k >= 1) { w.t = F.t; w.squash = 12; w.jv += 3; set(w, w.out ? 'ghost' : 'walk'); if (!w.out) say(w, pick(J.land)); }
        return;
      }
      case 'drag': return;
    }
    if (w.dur && w.st >= w.dur && !['goto', 'fall', 'drag'].includes(w.state)) {
      const n = w.next || 'walk';
      set(w, n, n === 'dizzy' ? 60 : n === 'hop' ? 26 : 0, 'walk');
    }
    if (v) {
      const dt = v * f / 60 / arc(w.t);
      w.t = norm(w.t + dt);
      const dx = -Math.sin(w.t) * dt;
      if (Math.abs(dx) > 1e-5) w.face = dx > 0 ? 1 : -1;
      w.p += f * (.16 + Math.abs(v) / 260);
    }
    if (geom) { [w.x, w.y] = posAt(w.t); }
  }

  function render(w, f) {
    const r = w.r, g = w.g, s = w.s, st = w.state, moving = ['walk', 'run', 'goto'].includes(st);
    const sp = Math.sin(w.p), a = moving ? 1 : 0;
    const lift = Math.abs(sp) * Math.max(1, 5 - s * .45) * a;
    // Salto: resorte simple; los estados de salto lo empujan.
    if (w.kick) { w.kick = false; if (st === 'hop') w.jv += 6; if (st === 'throw') w.jv += 2.5; }
    if ((st === 'cheer' || st === 'dance' || st === 'shout') && w.jump <= 0 && w.st % 34 < f) w.jv += st === 'dance' ? 5 : 4;
    w.jump += w.jv * f; w.jv -= .55 * f;
    if (w.jump <= 0) { if (w.jv < -2) w.squash = Math.max(w.squash || 0, Math.min(12, -w.jv * 1.6)); w.jump = 0; w.jv = 0; }
    // Giro del cuerpo: caidas y mareos.
    let rot = 0;
    if (st === 'flat') rot = -84 * w.face * Math.min(1, w.st / 8);
    if (st === 'trip') rot = 80 * w.face * Math.min(1, w.st / 6);
    if (st === 'dizzy') rot = Math.sin(w.st * .25) * 10;
    if (st === 'laugh') rot = Math.sin(w.st * .9) * 6;
    if (st === 'drag') rot = Math.sin(w.st * .2) * 14;
    w.rv += (rot - w.rot) * .25 * f; w.rv *= .7; w.rot += w.rv;
    let face = w.face;
    if (st === 'spin') face = Math.cos(w.st * .5) >= 0 ? w.face : -w.face;
    let sq = 0;
    if (w.squash > 0) { sq = w.squash / 12 * .22; w.squash -= f; }
    if (st === 'cower') sq = .18;
    if (st === 'sleep') sq = .12;
    const sx = 1 + sq, sy = 1 - sq;
    let ghostY = 0, op = 1;
    if (w.out) { ghostY = 14 + Math.sin(w.st * .06) * 6; op = .55; if (w.rise > 0) { w.rise = Math.max(0, w.rise - f / 90); ghostY += w.rise * 60; } }
    // Profundidad: lo de arriba queda mas lejos (mas chico y detras).
    w.depth = .78 + .22 * (Math.sin(w.t) + 1) / 2;
    const d = w.depth * (st === 'drag' ? 1.12 : 1);
    w.el.style.transform = `translate(${w.x.toFixed(1)}px, ${(w.y - (w.jump + ghostY) * K * 2).toFixed(1)}px)`;
    w.el.style.zIndex = String(Math.round(w.y) + (st === 'drag' ? 5000 : 0));
    w.fig.style.transform = `scale(${(d * face).toFixed(3)}, ${d.toFixed(3)}) rotate(${(w.rot * face).toFixed(1)}deg)`;
    w.fig.style.opacity = op;
    const headY = w.y - (w.jump + ghostY) * K * 2 - w.top * d;
    w.mark.style.transform = `translate(${w.x.toFixed(1)}px, ${(headY - 4).toFixed(1)}px)`;
    if (w.bub.classList.contains('on')) w.bub.style.transform = `translate(${w.x.toFixed(1)}px, ${(headY - (w.actor && !finished ? 20 : 8)).toFixed(1)}px) translate(-50%, -100%)`;
    r.body.setAttribute('transform', `translate(0 ${-lift}) translate(${X} ${g.fl}) scale(${sx} ${sy}) translate(${-X} ${-g.fl})`);
    let legA = sp * 26 * a;
    if (st === 'run' || st === 'goto') legA = sp * 38;
    if (st === 'drag' || st === 'flat' || st === 'trip' || st === 'cower') legA = Math.sin(w.st * .7) * 22;
    if (st === 'dance') legA = Math.sin(w.st * .35) * 24;
    const legs = w.out ? 0 : 1;
    r.lL.setAttribute('transform', `rotate(${legA} 145 ${g.ly})`); r.lR.setAttribute('transform', `rotate(${-legA} 155 ${g.ly})`);
    r.lL.setAttribute('opacity', legs); r.lR.setAttribute('opacity', legs); r.shadow.setAttribute('opacity', w.out ? .3 : 1);
    const headT = `rotate(${Math.sin(w.p + 1) * 4 * a + (st === 'dizzy' ? Math.sin(w.st * .3) * 10 : 0) + (st === 'idle' ? Math.sin(w.st * .04) * 7 : 0)} ${X} ${g.hy + g.hr})`;
    r.head.setAttribute('transform', headT); r.hairBack.setAttribute('transform', headT);
    let armF = sp * 20 * a, armB = 0;
    if (st === 'run' || st === 'goto') armF = -50 + sp * 25;
    if (st === 'throw') armF = w.st < 12 ? 40 + w.st * 4 : -150 + Math.min(1, (w.st - 12) / 10) * 120;
    if (st === 'catch') { armF = -70; armB = 70; }
    if (st === 'cheer' || st === 'shout' || st === 'drag') { armF = -150 + Math.sin(w.st * .5) * 20; armB = 150 - Math.sin(w.st * .5) * 20; }
    if (st === 'dance') { armF = -100 + Math.sin(w.st * .2) * 60; armB = 100 + Math.sin(w.st * .2 + 1.5) * 60; }
    if (st === 'laugh') { armF = 50 + Math.sin(w.st * .8) * 15; armB = -50; }
    if (st === 'clap') { const u = Math.abs(Math.sin(w.st * .3)); armF = -60 - u * 20; armB = 60 + u * 20; }
    if (st === 'cower') { armF = -160; armB = 160; }
    if (st === 'flat' || st === 'trip') { armF = -120 + Math.sin(w.st * .6) * 30; armB = 120; }
    if (st === 'sleep') { armF = 25; armB = -25; }
    if (w.out) { armF = -40 + Math.sin(w.st * .08) * 30; armB = 40 - Math.sin(w.st * .08) * 30; }
    r.aF.setAttribute('transform', `rotate(${armF} ${g.fx} ${g.fy})`);
    r.aB.setAttribute('transform', `rotate(${armB} ${g.bx} ${g.fy})`);
    r.held.setAttribute('opacity', st === 'throw' && w.st < 14 ? 1 : 0);
    r.halo.setAttribute('opacity', w.out ? 1 : 0);
    // Parpadeo, siesta y boca abierta al hablar o gritar.
    w.blink -= f;
    if (w.blink < 0) { w.lids = 7; w.blink = rnd(120, 320); }
    const shut = st === 'sleep' || st === 'flat' || (w.lids -= f) > 0;
    r.lids.setAttribute('opacity', shut ? 1 : 0);
    const open = st === 'shout' || st === 'laugh' || st === 'cower' || (w.talkT -= f) > 0 && Math.sin(w.st * .9) > 0;
    r.mO.setAttribute('opacity', open ? 1 : 0); r.mN.setAttribute('opacity', open ? 0 : 1);
    if (st === 'sleep' && w.st % 50 < f) zzz(w);
  }
  function zzz(w) {
    if (!stage) return;
    const z = document.createElement('span');
    z.className = 'mn-z'; z.textContent = 'z';
    stage.appendChild(z);
    const x = w.x + 10 * K * 2, y = w.y - w.top * w.depth;
    z.animate([{ transform: `translate(${x}px, ${y}px) scale(.6)`, opacity: 0 }, { transform: `translate(${x + 14}px, ${y - 24}px) scale(1)`, opacity: 1, offset: .4 }, { transform: `translate(${x + 26}px, ${y - 48}px) scale(1.3)`, opacity: 0 }], { duration: 1600 }).onfinish = () => z.remove();
  }

  function chat() {
    const a = alive().filter(w => w.state === 'walk' || w.state === 'idle');
    if (a.length < 2 || Math.random() < .35) { const w = pick(a.length ? a : alive()); if (w) say(w, w.bot && Math.random() < .5 ? pick(J.bot) : idleLine(w.s)); return; }
    const w = pick(a), o = a.filter(x => x !== w).sort((x, y) => Math.abs(gap(w.t, x.t)) - Math.abs(gap(w.t, y.t)))[0];
    const [q, ans] = pick(CHATS);
    set(w, 'idle', 140, 'walk'); set(o, 'idle', 140, 'walk');
    w.face = gap(w.t, o.t) * -Math.sin(w.t) > 0 ? 1 : -1; o.face = -w.face;
    say(w, q, 2200);
    setTimeout(() => say(o, ans, 2400), 1700);
  }

  function loop(now) {
    if (!running) return;
    const f = Math.min(3, (now - last) / 16.67 || 1); last = now;
    if (geom && stage && stage.isConnected) {
      ws.forEach(w => { step(w, f); render(w, f); });
      chatT -= f;
      if (chatT < 0) { chatT = rnd(1100, 2000); if (!finished) chat(); }
      if (drag && drag.w.state === 'drag') drag.w.st += f;
    }
    requestAnimationFrame(loop);
  }
  function start() {
    if (running || reduce || !on || document.hidden) return;
    running = true; last = performance.now(); requestAnimationFrame(loop);
  }
  function stop() { running = false; }
  // Movimiento reducido: quietos junto a su asiento, sin bucle.
  function still() { if (!reduce || !geom) return; ws.forEach(w => { [w.x, w.y] = posAt(w.t); render(w, 0); }); }

  // ---------- Montaje sobre la mesa ----------
  function attach() {
    const table = document.querySelector('#board .table');
    const f = table && table.querySelector('.felt');
    if (!f || !on) { hide(); return; }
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
    const flip = (felt.querySelector('#felt-ring') || {}).classList;
    const ccw = flip && flip.contains('dir-ccw');
    if (g !== game) {
      game = g; lastSeq = -1; ws.forEach(drop); ws.clear(); dirSign = ccw ? -1 : 1;
    }
    sync(table);
    // Historial: solo lo nuevo; al entrar a la sala no se repite lo viejo.
    const items = [...table.querySelectorAll('.log-list li[data-seq]')].map(li => ({ seq: +li.dataset.seq, type: li.dataset.event, seat: +li.dataset.player, text: li.textContent }));
    const fresh = items.filter(i => i.seq > lastSeq).sort((x, y) => x.seq - y.seq);
    const live = lastSeq >= 0 && !reduce;
    if (live) fresh.forEach((ev, i) => setTimeout(() => { if (on) react(ev); }, 120 + i * 320));
    if (items.length) lastSeq = Math.max(lastSeq, ...items.map(i => i.seq));
    // El sentido de giro de la mesa manda; si llega una reversa, la aplica react().
    if (!live || !fresh.some(e => e.type === 'reverse')) dirSign = ccw ? -1 : 1;
    if (finished) { const w = [...ws.values()].find(x => x.win); if (w && w.state !== 'dance') celebrate(w); }
    if (reduce) still(); else start();
  }

  function hide() { if (stage) { stage.remove(); talk.remove(); } felt = null; stop(); }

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
    if (on) { game = ''; attach(); } else hide();
  });
  document.addEventListener('pointermove', onMove, { passive: true });
  document.addEventListener('pointerup', onUp);
  document.addEventListener('pointercancel', onUp);
  // #board cambia por clics (htmx) y por el canal en vivo (SSE): se vigila el
  // propio tablero y se vuelve a colgar la capa antes del siguiente cuadro.
  let pending = false;
  const board = document.getElementById('board');
  if (board) new MutationObserver(() => { if (!pending) { pending = true; queueMicrotask(() => { pending = false; attach(); }); } }).observe(board, { childList: true });
  document.addEventListener('visibilitychange', () => { if (document.hidden) stop(); else if (felt) start(); });
  addEventListener('resize', () => { measure(); still(); });
  paint();
  attach();
})();
