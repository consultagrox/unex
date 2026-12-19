// Avalancha - animaciones de cartas (archivo externo, compatible con la CSP
// script-src 'self'; sin dependencias). No contiene reglas del juego: compara
// el board anterior con el nuevo y usa los metadatos del servidor
// (#anim-meta) para saber origen, destino y tiempos.
//
// Enganche con htmx 2 + extension SSE:
//   - htmx:beforeSwap (respuestas de POST con destino #board) y
//     htmx:sseBeforeMessage (eventos SSE; la extension no dispara
//     beforeSwap) guardan una foto: rectangulos de la mano, del tope, del
//     mazo y de los avatares de los rivales (li.opp .seat-av), conteos y
//     version.
//   - htmx:afterSwap (ambos caminos; el DOM nuevo aun no se pinto): oculta
//     los destinos, inicia el FLIP del reacomodo de la mano y la sacudida +
//     destello rojo por precoz, y encola los vuelos.
//   - htmx:afterSettle (~20 ms despues): htmx restaura ahi class y style de
//     los elementos con id (#discard-top), asi que recien entonces se clona
//     el tope y salen los vuelos: carta jugada al tope, robos desde el mazo
//     con giro 3D en cascada dentro de la pausa del reloj y dorsos hacia el
//     rival que roba. Por lo mismo nunca se escribe class ni style en
//     elementos con id: el angulo del tope y su ocultamiento van en .discard.
// Se anima solo transform y opacity sobre una capa fija sin eventos
// (pointer-events: none): nunca bloquea el scroll tactil. Con
// prefers-reduced-motion no hay vuelos ni sacudidas: lo nuevo aparece con un
// fundido breve (soft). Al empezar una partida, reparto en cascada (deal).
// Un board con la misma version
// que el actual (eco SSE de mi propio POST, o la respuesta del POST si el
// eco llego antes) no se aplica: es el mismo estado. Una version ya vista
// no se repite; una version nueva cancela los vuelos en curso.
(function () {
  'use strict';

  var ROUL_MIN = 170;    // ruleta: paso minimo y maximo entre cartas (ms)
  var ROUL_MAX = 420;
  var ELIM_SHAKE = 380;  // eliminacion: temblor antes del golpe (ms)
  var WIN_MS = 2200;     // victoria: celebracion antes del cartel final
  var MAX_FLY = 12;      // cartas animadas por robo; el resto aparece directo
  var MAX_BACKS = 30;    // dorsos hacia un rival (una eliminacion son ~30)
  var FLY_MS = 560;      // duracion de un vuelo
  var PLAY_MS = 520;     // jugada hasta el tope
  var STEP_MS = 120;     // paso de la cascada sin pausa del servidor
  var FLIP_MS = 300;     // reacomodo de la mano
  var DEAL_MS = 460;
  var BURST_MS = 400;
  var PILE_MS = 520;     // vuelo de cada dorso hacia la pila de un rival
  var PILE_STEP = 150;   // una carta cada 150 ms: se ve crecer la pila
  var PILE_RISE = 4.5;   // cada dorso queda 3.5 px mas arriba
  var PILE_W = 46;       // ancho de los dorsos de la pila (px)
  var PILE_HOLD = 650;   // la pila completa se ve este tiempo antes de recogerse    // vuelo de cada carta en rafagas de 3 o mas     // vuelo de cada carta del reparto
  var DEAL_SPAN = 1100;  // el reparto entero cabe en este tiempo (ms)
  var EASE_OUT = 'cubic-bezier(.16,1,.3,1)';

  var canAnimate = typeof Element !== 'undefined' && !!Element.prototype.animate;
  var mq = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;

  var st = {
    version: -1,   // ultima version de #anim-meta vista
    playCard: '',  // ultima carta jugada ya animada
    topId: '',     // tope actual
    topNode: null, // copia del tope actual (pasa a fantasma cuando cambia)
    ghosts: [],    // copias de topes anteriores, el mas reciente primero
    flights: [],   // vuelos en curso: { node, anims }
    hidden: {},    // clave -> cantidad de vuelos que la ocultan
    queue: [],     // vuelos esperando htmx:afterSettle
    pending: null, // foto previa al swap
    outWait: {},   // asiento -> ms hasta su golpe final (eliminacion tras pila)
    lobbyHtml: ''  // ultimo HTML de sala de espera aplicado (para el eco)
  };

  function reduced() {
    return !canAnimate || prefersReduced() || document.hidden;
  }

  // Movimiento reducido: sin desplazamientos, pero los cambios de estado se
  // siguen notando con fundidos breves (ver soft).
  function prefersReduced() {
    return !!(mq && mq.matches);
  }

  function num(v) {
    var n = Number(v);
    return isFinite(n) ? n : 0;
  }

  function each(list, fn) {
    for (var i = 0; i < list.length; i++) {
      fn(list[i], i);
    }
  }

  function board() {
    return document.getElementById('board');
  }

  // box: centro, tamano de layout (sin transformar) y angulo del elemento.
  function box(el) {
    var r = el.getBoundingClientRect();
    var a = 0;
    var tf = getComputedStyle(el).transform;
    var m = /^matrix\(([^,]+),([^,]+)/.exec(tf || '');
    if (m) {
      a = Math.atan2(num(m[2]), num(m[1])) * 180 / Math.PI;
    }
    return {
      cx: r.left + r.width / 2,
      cy: r.top + r.height / 2,
      w: el.offsetWidth || r.width,
      h: el.offsetHeight || r.height,
      a: a
    };
  }

  // Angulo estable del tope derivado del ID de la carta: -6..6 grados.
  function tilt(id) {
    return (num(id) * 37) % 13 - 6;
  }

  function metaOf(b) {
    var el = b.querySelector('#anim-meta');
    var g = function (n) { return el ? el.getAttribute('data-' + n) || '' : ''; };
    return {
      version: num(g('version')),
      playSeat: g('play-seat'),
      playMe: g('play-me') === 'true',
      playCard: g('play-card'),
      playExtra: num(g('play-extra')),
      playFresh: g('play-fresh') === 'true',
      ootSeat: g('oot-seat'),
      ootMe: g('oot-me') === 'true',
      ootCard: g('oot-card'),
      drawSeat: g('draw-seat'),
      drawCount: num(g('draw-count')),
      perCard: num(g('draw-per-card-ms')),
      leftMs: num(g('draw-left-ms')),
      delayMs: num(g('draw-delay-ms'))
    };
  }

  // ---------- Foto antes del swap ----------
  function snapshot() {
    var b = board();
    var s = { ok: false, hand: {}, order: [], topId: '', top: null, deck: null, deckCount: -1, opps: {}, scroll: 0, oppsBox: null,
      lobby: null, finished: false };
    var table = b && b.querySelector('.table');
    if (!table) {
      if (b && b.querySelector('.lobby')) {
        s.lobby = lobbyNames(b);
      }
      return s;
    }
    s.ok = true;
    s.finished = table.getAttribute('data-phase') === 'finished';
    var nt = b.querySelector('.notice[data-notice]');
    s.notice = nt ? nt.getAttribute('data-notice') : '';
    s.meOut = !!b.querySelector('.me-seat.is-out');
    var hand = b.querySelector('.hand[data-seat]');
    if (hand) {
      s.scroll = hand.scrollLeft;
    }
    each(b.querySelectorAll('.hand [data-card]'), function (el) {
      var id = el.getAttribute('data-card');
      s.hand[id] = { box: box(el), el: el };
      s.order.push(id);
    });
    var top = document.getElementById('discard-top');
    if (top) {
      s.topId = top.getAttribute('data-top-card') || '';
      s.top = box(top);
    }
    var deck = document.getElementById('deck');
    if (deck) {
      s.deck = box(deck.querySelector('.card') || deck);
      s.deckCount = deckCount(deck);
    }
    each(b.querySelectorAll('li.opp[data-seat]'), function (li) {
      s.opps[li.getAttribute('data-seat')] = { box: chipBox(li), count: oppCount(li), out: li.classList.contains('is-out') };
    });
    // Origen de cartas que llegan de otras manos (7 o 0): el punto medio
    // de los avatares de los rivales en el arco.
    var n = 0;
    var sx = 0;
    var sy = 0;
    for (var k in s.opps) {
      if (Object.prototype.hasOwnProperty.call(s.opps, k)) {
        n++;
        sx += s.opps[k].box.cx;
        sy += s.opps[k].box.cy;
      }
    }
    if (n > 0) {
      s.oppsBox = { cx: sx / n, cy: sy / n, w: 26, h: 26 * 1.45, a: 0 };
    }
    return s;
  }

  // Nombres de los asientos ocupados de la sala de espera.
  function lobbyNames(b) {
    var out = {};
    each(b.querySelectorAll('.players .player:not(.is-empty) .player-name'), function (el) {
      out[el.textContent] = true;
    });
    return out;
  }

  function deckCount(deck) {
    var c = deck.querySelector('.deck-count');
    return c ? num(c.textContent) : -1;
  }

  function oppCount(li) {
    var c = li.querySelector('.opp-count');
    return c ? num(c.textContent) : -1;
  }

  // Punto de llegada/salida de cartas en el chip de un rival: su avatar
  // (mesa v4, rivales en arco alrededor del anillo).
  function chipBox(li) {
    var anchor = li.querySelector('.seat-av') || li;
    var b = box(anchor);
    return { cx: b.cx, cy: b.cy, w: 26, h: 26 * 1.45, a: 0 };
  }

  // ---------- Capa de vuelo ----------
  function layer() {
    var l = document.getElementById('fly-layer');
    if (!l) {
      l = document.createElement('div');
      l.id = 'fly-layer';
      l.className = 'fly-layer';
      l.setAttribute('aria-hidden', 'true');
      l.setAttribute('inert', '');
      document.body.appendChild(l);
    }
    return l;
  }

  // Copia inerte de una carta para la capa (sin ids, htmx ni foco).
  function cleanClone(el) {
    var c = el.cloneNode(true);
    each(['id', 'data-card', 'data-top-card', 'hx-post', 'hx-vals', 'hx-target', 'hx-swap', 'hx-disabled-elt', 'role', 'aria-label', 'aria-describedby', 'aria-disabled', 'data-tip', 'data-tip-title', 'data-tip-hint', 'data-tip-ok', 'tabindex', 'disabled', 'style'], function (a) {
      c.removeAttribute(a);
    });
    c.setAttribute('tabindex', '-1');
    c.classList.remove('playable', 'is-flying', 'htmx-request', 'pile-ghost', 'g-1', 'g-2', 'g-3');
    return c;
  }

  // Elemento y clase que ocultan un destino: el tope se oculta desde su
  // contenedor .discard (sin id); una carta de la mano, ella misma.
  function findKey(key) {
    var b = board();
    if (!b) {
      return null;
    }
    if (key === 'top') {
      return b.querySelector('.discard');
    }
    return b.querySelector('.hand [data-card="' + key.slice(5) + '"]');
  }

  function hideClass(key) {
    return key === 'top' ? 'top-flying' : 'is-flying';
  }

  function hide(key) {
    st.hidden[key] = (st.hidden[key] || 0) + 1;
    var el = findKey(key);
    if (el) {
      el.classList.add(hideClass(key));
    }
  }

  function unhide(key) {
    if (!st.hidden[key]) {
      return;
    }
    st.hidden[key]--;
    if (st.hidden[key] > 0) {
      return;
    }
    delete st.hidden[key];
    var el = findKey(key);
    if (el) {
      el.classList.remove(hideClass(key));
    }
  }

  function reapplyHidden() {
    for (var k in st.hidden) {
      if (Object.prototype.hasOwnProperty.call(st.hidden, k)) {
        var el = findKey(k);
        if (el) {
          el.classList.add(hideClass(k));
        }
      }
    }
  }

  function cancelAll() {
    each(st.flights, function (f) {
      each(f.anims, function (a) { a.cancel(); });
      if (f.node.parentNode) {
        f.node.parentNode.removeChild(f.node);
      }
    });
    st.flights = [];
    st.queue = [];
    st.hidden = {};
    var b = board();
    if (b) {
      each(b.querySelectorAll('.is-flying, .top-flying'), function (el) {
        el.classList.remove('is-flying', 'top-flying');
      });
    }
  }

  function tf(dx, dy, a, s) {
    return 'translate(' + dx.toFixed(1) + 'px,' + dy.toFixed(1) + 'px) rotate(' + a.toFixed(2) + 'deg) scale(' + s.toFixed(3) + ')';
  }

  // fly: una carta viaja de o.from a o.to (cajas de box()).
  //   o.front: elemento cuya copia es la cara (null = solo dorso)
  //   o.flip: sale de dorso y llega de cara (giro 3D)
  //   o.key: destino a ocultar mientras vuela ('top' o 'card:ID')
  //   o.land: rebote amortiguado al llegar; o.fade: se desvanece al final
  //   o.appear: aparece al salir (no se ve apilada durante la espera)
  // El clon mide como el destino (o como el origen si se desvanece) y se
  // escala desde/hacia el otro extremo.
  function fly(o) {
    var w = o.fade && !o.burn ? o.from.w : o.to.w;
    var h = w * 1.45;
    var node = document.createElement('div');
    node.className = 'fly';
    node.style.width = w + 'px';
    node.style.height = h + 'px';
    node.style.left = (o.to.cx - w / 2) + 'px';
    node.style.top = (o.to.cy - h / 2) + 'px';
    var inner = document.createElement('div');
    inner.className = 'fly-in';
    if (o.front) {
      var face = cleanClone(o.front);
      face.classList.add('fly-face', 'fly-front');
      face.style.setProperty('--w', w + 'px');
      inner.appendChild(face);
    }
    if (o.flip || !o.front) {
      var back = document.createElement('span');
      back.className = 'card card-back fly-face' + (o.front ? ' fly-back' : '');
      back.style.setProperty('--w', w + 'px');
      if (o.tumble) {
        back.style.backfaceVisibility = 'visible';
        back.style.webkitBackfaceVisibility = 'visible';
      }
      inner.appendChild(back);
    }
    node.appendChild(inner);
    layer().appendChild(node);

    var dx = o.from.cx - o.to.cx;
    var dy = o.from.cy - o.to.cy;
    var s0 = o.from.w / w;
    var s1 = o.to.w / w;
    var a0 = o.from.a;
    var a1 = o.to.a;
    var arc = Math.min(90, Math.sqrt(dx * dx + dy * dy) * 0.22);
    var jit = o.jitter || 0;
    var end = o.fade && !o.burn ? 0 : 1;
    var frames = [
      { transform: tf(dx, dy, a0, s0), opacity: o.appear ? 0 : 1, offset: 0 },
      { opacity: 1, offset: 0.08 },
      { transform: tf(dx * 0.45, dy * 0.45 - arc * (o.tumble ? 1.6 : 1), (a0 + a1) / 2 + jit, (s0 + s1) / 2 * (o.tumble ? 1.45 : 1.08)), opacity: 1, offset: 0.45 }
    ];
    if (o.stack || o.burn) {
      // Cae sobre la pila: baja un poco de mas y se asienta.
      frames.push({ transform: tf(0, 3, a1 + jit * 0.2, s1 * 0.96), offset: 0.82 });
      frames.push({ transform: tf(0, 0, a1, s1), opacity: 1, offset: 1 });
    } else if (o.land) {
      frames.push({ transform: tf(0, 0, a1, 1), offset: 0.8 });
      frames.push({ transform: tf(0, -5, a1, 1.035), offset: 0.9 });
      frames.push({ transform: tf(0, 0, a1, 1), opacity: 1, offset: 1 });
    } else {
      frames.push({ transform: tf(0, 0, a1, s1 * (o.fade ? 0.85 : 1)), opacity: end, offset: 1 });
    }
    var opts = { duration: o.dur, delay: o.delay || 0, fill: 'both', easing: o.easing || 'cubic-bezier(.3,.7,.25,1)' };
    var flight = { node: node, anims: [] };
    var main = node.animate(frames, opts);
    flight.anims.push(main);
    if (o.tumble) {
      // Vuelta de campana en 3D: la carta gira sobre si misma mientras se
      // acerca a la camara y cae de plano sobre la pila.
      var sx = o.tumble;
      flight.anims.push(inner.animate([
        { transform: 'rotateX(0deg) rotateY(0deg) rotateZ(0deg)' },
        { transform: 'rotateX(' + (200 * sx) + 'deg) rotateY(' + (60 * sx) + 'deg) rotateZ(' + (25 * sx) + 'deg)', offset: 0.55 },
        { transform: 'rotateX(360deg) rotateY(0deg) rotateZ(0deg)' }
      ], { duration: o.dur, delay: o.delay || 0, fill: 'both', easing: 'cubic-bezier(.3,.6,.3,1)' }));
    }
    if (o.flip && o.front) {
      flight.anims.push(inner.animate([
        { transform: 'rotateY(180deg)', offset: 0 },
        { transform: 'rotateY(180deg)', offset: 0.12 },
        { transform: 'rotateY(0deg)', offset: 0.7 },
        { transform: 'rotateY(0deg)', offset: 1 }
      ], { duration: o.dur, delay: o.delay || 0, fill: 'both', easing: 'ease-in-out' }));
    }
    st.flights.push(flight);
    flight.o = o;
    main.onfinish = function () {
      var i = st.flights.indexOf(flight);
      if (i < 0) {
        return; // cancelado
      }
      if (o.keep) {
        // Se queda donde aterrizo (pila de un rival) hasta que o.keep la
        // recoja; cancelAll la limpia si llega otra version antes.
        if (o.onLand) {
          o.onLand();
        }
        o.keep(flight);
        return;
      }
      if (o.burn) {
        // Se queda donde cayo y arde (burn la retira al terminar).
        burnNode(flight, o.burn);
        return;
      }
      st.flights.splice(i, 1);
      if (o.key) {
        unhide(o.key);
      }
      if (node.parentNode) {
        node.parentNode.removeChild(node);
      }
      if (o.onLand) {
        o.onLand();
      }
    };
  }

  // ---------- Cartas que arden ----------
  // burnNode: la carta voladora de flight se deshace desde abajo con un
  // borde de brasas (CSS .is-burning, --burn 0..1) y chispas que suben.
  function burnNode(flight, o) {
    var node = flight.node;
    var dur = (o && o.dur) || 900;
    var delay = (o && o.delay) || 0;
    node.classList.add('is-burning');
    var a = node.animate([{ '--burn': 0 }, { '--burn': 1 }], { duration: dur, delay: delay, easing: 'ease-in', fill: 'both' });
    flight.anims.push(a);
    var seat = (o && o.seat) || 0;
    var sparks = 0;
    var timer = setInterval(function () {
      var t = a.currentTime == null ? 0 : (a.currentTime - delay) / dur;
      if (t < 0) {
        return;
      }
      if (t >= 1 || !node.isConnected || sparks > 6) {
        clearInterval(timer);
        return;
      }
      var r = node.getBoundingClientRect();
      sparks++;
      fx('land', r.left + Math.random() * r.width, r.bottom - r.height * Math.min(1, t * 1.3), seat, 0.15);
    }, 130);
    a.onfinish = function () {
      clearInterval(timer);
      var i = st.flights.indexOf(flight);
      if (i >= 0) {
        st.flights.splice(i, 1);
      }
      if (node.parentNode) {
        node.parentNode.removeChild(node);
      }
    };
  }

  // burnBacks: n dorsos abiertos en abanico sobre (cx, cy) que arden juntos
  // (la mano de un eliminado se quema con el golpe del sello).
  function burnBacks(cx, cy, n, w, seat) {
    var h = w * 1.45;
    for (var i = 0; i < n; i++) {
      var node = document.createElement('div');
      node.className = 'fly';
      node.style.width = w + 'px';
      node.style.height = h + 'px';
      var off = (i - (n - 1) / 2);
      node.style.left = (cx - w / 2 + off * w * 0.42) + 'px';
      node.style.top = (cy - h / 2 + Math.abs(off) * 3) + 'px';
      node.style.transform = 'rotate(' + (off * 9).toFixed(1) + 'deg)';
      var inner = document.createElement('div');
      inner.className = 'fly-in';
      var back = document.createElement('span');
      back.className = 'card card-back fly-face';
      back.style.setProperty('--w', w + 'px');
      inner.appendChild(back);
      node.appendChild(inner);
      layer().appendChild(node);
      var flight = { node: node, anims: [] };
      st.flights.push(flight);
      flight.anims.push(node.animate([{ opacity: 0, scale: '0.6' }, { opacity: 1, scale: '1' }], { duration: 160, delay: i * 25, easing: EASE_OUT, fill: 'backwards' }));
      burnNode(flight, { dur: 850 + Math.random() * 250, delay: 120 + i * 40, seat: seat });
    }
  }

  // ---------- Rafaga de cartas (estilo naipe con peso) ----------
  // Cada carta que llega suena con un golpecito de papel (tono algo al azar,
  // como una baraja real) y, en rafagas de 3 o mas, con un tono que sube un
  // semitono por carta: cuanto mas larga la avalancha, mas aguda. Al
  // aterrizar la carta se pasa un poco, gira y se asienta.
  function sfx(name, o) {
    var snd = window.avalanchaSonido;
    if (snd && snd.play) {
      snd.play(name, o);
    }
  }

  // fx: efecto de particulas (fx.js / fx3d.js); sin capa, no hace nada.
  function fx(name) {
    var f = window.avalanchaFx;
    if (f && f[name]) {
      f[name].apply(null, Array.prototype.slice.call(arguments, 1));
    }
  }

  // seatNum: asiento de una ficha (.seat-av av-N), para el color.
  function seatNum(el) {
    var m = el && /\bav-(\d+)/.exec(el.className || '');
    return m ? Number(m[1]) : 0;
  }

  function landSound(k, n, gain) {
    sfx('carta', { rate: 0.9 + Math.random() * 0.22, gain: gain * 0.8 });
    if (n >= 3 && gain >= 1) {
      chime(k);
    }
  }

  // ---------- Escalada estilo "puntuacion de cartas" ----------
  // Medido en el video de referencia: cada golpe sube ~3.7 % de tono
  // (2/3 de semitono, no un semitono entero) y el ritmo se acelera de
  // ~450 ms a ~180 ms entre golpes. Cada 5 cartas, un acento grave (mult).
  function chime(k) {
    sfx('ficha', { rate: Math.pow(1.037, Math.min(k, 30)), gain: 0.7 + heat(k) * 0.3 });
    if ((k + 1) % 5 === 0) {
      sfx('mult', { rate: 1 + Math.min((k + 1) / 5, 6) * 0.05, gain: 0.85 });
    }
  }

  // roce: papel que sale del mazo, al despegar cada carta.
  function roce(delay) {
    setTimeout(function () {
      sfx('roce', { rate: 0.9 + Math.random() * 0.25, gain: 0.55 });
    }, Math.max(0, delay));
  }

  // accel: instantes (ms) de salida de n cartas con ritmo que se acelera
  // (first, first*0.86, ... hasta min); si fit > 0, se comprime para caber.
  function accel(n, first, min, fit) {
    var offs = [0];
    var gap = first;
    for (var i = 1; i < n; i++) {
      offs.push(offs[i - 1] + gap);
      gap = Math.max(min, gap * 0.86);
    }
    var last = offs[n - 1];
    if (fit > 0 && last > fit) {
      for (var j = 0; j < n; j++) {
        offs[j] = offs[j] * fit / last;
      }
    }
    return offs;
  }

  // badge: etiqueta "+k" que salta sobre la carta que acaba de aterrizar,
  // de azul a rojo pasando por violeta (nunca verde, que se pierde en el
  // tapete) segun lo larga que va la rafaga.
  function badge(x, y, k, big) {
    var h = heat(k);
    var el = document.createElement('div');
    el.className = 'chip-badge' + (big ? ' is-big' : '') + ((k + 1) % 5 === 0 ? ' is-mult' : '');
    el.textContent = '+' + (k + 1);
    el.style.left = x + 'px';
    el.style.top = y + 'px';
    el.style.setProperty('--hue', (212 + h * 148).toFixed(0));
    layer().appendChild(el);
    var flight = { node: el, anims: [] };
    st.flights.push(flight);
    var side = k % 2 ? 1 : -1;
    var a = el.animate([
      { transform: 'translate(-50%,-50%) scale(0.3) rotate(' + (-14 * side) + 'deg)', opacity: 0 },
      { transform: 'translate(-50%,-50%) scale(1.3) rotate(' + (7 * side) + 'deg)', opacity: 1, offset: 0.16 },
      { transform: 'translate(-50%,-50%) scale(0.95) rotate(' + (-3 * side) + 'deg)', opacity: 1, offset: 0.3 },
      { transform: 'translate(-50%,-50%) scale(1) rotate(0deg)', opacity: 1, offset: 0.62 },
      { transform: 'translate(-50%,-110%) scale(0.85) rotate(0deg)', opacity: 0 }
    ], { duration: big ? 1100 : 720, easing: 'ease-out', fill: 'both' });
    flight.anims = [a];
    a.onfinish = function () {
      var i = st.flights.indexOf(flight);
      if (i >= 0) {
        st.flights.splice(i, 1);
      }
      if (el.parentNode) {
        el.parentNode.removeChild(el);
      }
    };
  }

  function settle(el) {
    if (!el || prefersReduced()) {
      return;
    }
    var side = Math.random() < 0.5 ? -1 : 1;
    // Propiedades individuales (scale, rotate): no pisan el transform de la
    // mano (--lift, --rot) ni el hover.
    el.animate([
      { scale: '1.12', rotate: (4 * side) + 'deg' },
      { scale: '0.97', rotate: (-2.5 * side) + 'deg', offset: 0.4 },
      { scale: '1.01', rotate: (1 * side) + 'deg', offset: 0.7 },
      { scale: '1', rotate: '0deg' }
    ], { duration: 340, easing: 'ease-out' });
  }

  // Contador propio (<strong> de .me-count): baja al valor previo y sube de
  // uno en uno con cada carta que aterriza, con un salto.
  function counter(b, landing) {
    var el = b.querySelector('.me-count strong');
    var fin = el ? parseInt(el.textContent, 10) : NaN;
    if (!el || isNaN(fin) || landing < 2) {
      return null;
    }
    el.textContent = String(fin - landing);
    el.style.display = 'inline-block';
    var n = fin - landing;
    return function () {
      n = Math.min(fin, n + 1);
      el.textContent = String(n);
      var h = heat(n - fin + landing);
      el.animate([{ scale: (1.5 + h * 0.5).toFixed(2), color: 'hsl(' + (48 - h * 48).toFixed(0) + ' 100% 60%)' }, { scale: '1' }],
        { duration: 280, easing: 'cubic-bezier(.2,1.6,.4,1)' });
    };
  }

  // queue: oculta ya el destino y deja el vuelo para htmx:afterSettle.
  function queue(o) {
    if (o.key) {
      hide(o.key);
    }
    st.queue.push(o);
  }

  function launch() {
    var q = st.queue;
    st.queue = [];
    each(q, function (o) {
      if (!o.key || st.hidden[o.key]) {
        fly(o);
      }
    });
  }

  // Reparte una cascada de n cartas dentro de la pausa del servidor si el
  // robo es el de #anim-meta; si no, paso fijo corto.
  function cascade(meta, seat, n, slow) {
    var vis = Math.min(n, slow ? MAX_BACKS : MAX_FLY);
    var delay = 0;
    var span = 0;
    if (meta.drawCount > 0 && meta.drawSeat === String(seat) && meta.leftMs > 0) {
      delay = Math.max(0, meta.delayMs);
      span = meta.leftMs - delay;
    }
    // Sin pausa del servidor: rafaga rapida (una carta cada 65 ms) si son
    // varias, paso tranquilo si es una o dos.
    var step = vis >= 3 ? 65 : STEP_MS;
    if (slow) {
      // Ruleta: carta a carta, al ritmo de la pausa del servidor, para que
      // el conteo cree el suspense de no saber cuando se detiene.
      step = span > 0 && vis > 1 ? Math.max(ROUL_MIN, Math.min(ROUL_MAX, (span - BURST_MS) / (vis - 1))) : ROUL_MAX;
    } else if (vis >= 3) {
      // Rafaga: siempre rapida (una carta cada 65 ms), aunque el servidor
      // deje mas pausa; el resto de la pausa queda para leer la mano.
      step = 65;
    } else if (span > FLY_MS && vis > 1) {
      step = Math.max(55, Math.min((span - FLY_MS) / (vis - 1), Math.max(meta.perCard, STEP_MS)));
    } else if (span > 0 && vis > 1) {
      step = 60;
    }
    return { vis: vis, delay: delay, step: step, span: span };
  }

  function jitter() {
    return (Math.random() - 0.5) * 16;
  }

  // ---------- Pila del descarte: angulo estable y fantasmas ----------
  function updatePile(top) {
    if (!top) {
      return;
    }
    var id = top.getAttribute('data-top-card') || '';
    var parent = top.parentNode;
    parent.style.setProperty('--tilt', tilt(id) + 'deg');
    if (id !== st.topId) {
      if (st.topNode && st.topId) {
        st.ghosts.unshift(st.topNode);
        st.ghosts.length = Math.min(st.ghosts.length, 3);
      }
      st.topId = id;
      st.topNode = null; // se copia en keepTop, con las clases ya asentadas
    }
    for (var i = st.ghosts.length - 1; i >= 0; i--) {
      var g = st.ghosts[i].cloneNode(true);
      g.classList.add('pile-ghost', 'g-' + (i + 1));
      g.setAttribute('aria-hidden', 'true');
      parent.insertBefore(g, top);
    }
  }

  // keepTop guarda la copia del tope actual (futuro fantasma).
  function keepTop() {
    var top = document.getElementById('discard-top');
    if (!top || st.topNode) {
      return;
    }
    st.topNode = cleanClone(top);
    st.topNode.style.setProperty('--tilt', tilt(st.topId) + 'deg');
  }

  // ---------- Animaciones de una version nueva ----------
  function run(prev, b, meta) {
    // Ruleta revelada en esta version: robo lento y aviso al final.
    var rn = b.querySelector('.notice[data-notice-kind="roulette_reveal"]');
    st.roul = !!(rn && rn.getAttribute('data-notice') !== prev.notice);
    st.roulWait = 0;
    var hand = b.querySelector('.hand[data-seat]');
    var mySeat = hand ? hand.getAttribute('data-seat') : '';
    var top = document.getElementById('discard-top');
    var deckEl = document.getElementById('deck');
    var deck = deckEl ? box(deckEl.querySelector('.card') || deckEl) : prev.deck;
    var dCount = deckEl ? deckCount(deckEl) : -1;
    var drew = prev.deckCount < 0 || dCount < 0 || dCount !== prev.deckCount;

    var now = {};
    var order = [];
    if (hand) {
      each(hand.querySelectorAll('[data-card]'), function (el) {
        var id = el.getAttribute('data-card');
        now[id] = el;
        order.push(id);
      });
    }
    var fresh = [];
    each(order, function (id) {
      if (!prev.hand[id]) {
        fresh.push(id);
      }
    });

    // a) Jugada: la carta del tope vuela desde su origen.
    var topId = top ? top.getAttribute('data-top-card') || '' : '';
    if (top && meta.playFresh && meta.playCard !== '' && meta.playCard !== '0' &&
        meta.playCard === topId && meta.playCard !== st.playCard && topId !== prev.topId) {
      st.playCard = meta.playCard;
      var to = box(top);
      var from = null;
      var flip = false;
      if (meta.playMe && prev.hand[meta.playCard]) {
        from = prev.hand[meta.playCard].box;
      } else if (prev.opps[meta.playSeat]) {
        from = prev.opps[meta.playSeat].box;
        flip = true;
      }
      if (from) {
        queue({ key: 'top', front: top, from: from, to: to, flip: flip, land: true, dur: PLAY_MS, jitter: jitter() });
      }
      // Descartar todo: las demas cartas caen al pozo debajo del tope.
      if (meta.playExtra > 0) {
        var gone = [];
        each(prev.order, function (id) {
          if (!now[id] && id !== meta.playCard) {
            gone.push(id);
          }
        });
        var nExtra = Math.min(meta.playExtra, 8);
        for (var i = 0; i < nExtra; i++) {
          var src = meta.playMe && gone[i] ? prev.hand[gone[i]] : null;
          var tgt = { cx: to.cx, cy: to.cy, w: to.w, h: to.h, a: tilt(topId) + jitter() };
          // Caen sobre la pila y arden (las de un rival, de dorso).
          var fire = { dur: 700, delay: 60 + i * 50, seat: meta.playMe ? 0 : Number(meta.playSeat) || 0 };
          if (src) {
            queue({ front: src.el, from: src.box, to: tgt, burn: fire, dur: PLAY_MS, delay: 90 + i * 80 });
          } else if (from) {
            queue({ front: null, from: from, to: tgt, burn: fire, appear: true, dur: PLAY_MS, delay: 90 + i * 80 });
          }
        }
      }
    } else if (meta.playFresh && meta.playCard === topId) {
      st.playCard = meta.playCard;
    }

    // b) Robo propio (o cartas recibidas por intercambio de manos).
    if (fresh.length && hand) {
      var hr = hand.getBoundingClientRect();
      var origin = deck;
      var flipIn = true;
      if (!drew) {
        // Sin cambio en el mazo: llegaron de otra mano (7 o 0).
        origin = prev.oppsBox || deck;
      }
      var cz = cascade(meta, mySeat, fresh.length, st.roul);
      var burstN = cz.vis;
      var dur = burstN >= 3 ? BURST_MS : FLY_MS;
      if (st.roul && origin) {
        st.roulWait = Math.max(st.roulWait, cz.delay + (burstN - 1) * cz.step + dur);
      }
      // Salidas: la ruleta a paso fijo (suspense); una rafaga, acelerando.
      var offs = [];
      for (var oi = 0; oi < burstN; oi++) {
        offs.push(oi * cz.step);
      }
      if (burstN >= 3 && !st.roul) {
        offs = accel(burstN, 210, 70, cz.span > 0 ? cz.span - dur - 200 : 0);
      }
      var tick = origin && drew ? counter(b, burstN) : null;
      var meSeat = b.querySelector('.me-seat .seat-av') || b.querySelector('.me-seat');
      var lastK = burstN - 1;
      if (origin) {
        window.avalanchaRafaga = Date.now();
      }
      each(fresh.slice(0, cz.vis), function (id, k) {
        var el = now[id];
        var t = box(el);
        var half = t.w / 2;
        t.cx = Math.min(Math.max(t.cx, hr.left + half), hr.right - half);
        if (origin) {
          if (burstN >= 3) {
            roce(cz.delay + offs[k]);
          }
          queue({ key: 'card:' + id, front: el, from: origin, to: t, flip: flipIn, appear: true, dur: dur, delay: cz.delay + offs[k], jitter: jitter(),
            onLand: function () {
              landSound(k, burstN, 1);
              settle(el);
              if (burstN >= 3) {
                fx('land', t.cx, t.cy, seatNum(meSeat), heat(k));
              }
              if (tick) {
                tick();
              }
              if (burstN >= 3) {
                quake(k, false);
                badge(t.cx, t.cy - t.h * 0.62, k, false);
                if (k === lastK) {
                  setTimeout(function () { finale(burstN, meSeat); }, 160);
                }
              }
            } });
        }
      });
    }

    // c) Robo de rivales: dorsos del mazo a su chip (solo si el mazo cambio).
    each(b.querySelectorAll('li.opp[data-seat]'), function (li) {
      var seat = li.getAttribute('data-seat');
      var p = prev.opps[seat];
      var c = oppCount(li);
      // Robo que lo elimina (Piedad): sus cartas vuelven al mazo y ya no
      // muestra contador, pero el robo se ve entero antes de eliminarlo.
      if (p && !p.out && p.count >= 0 && li.classList.contains('is-out') && deck &&
          meta.drawSeat === seat && meta.drawCount > 0) {
        holdOut(seat, oppPile(li, Math.min(meta.drawCount, MAX_BACKS), p.count, meta, deck));
        return;
      }
      if (!p || p.count < 0 || c <= p.count || !drew || !deck) {
        return;
      }
      oppPile(li, Math.min(c - p.count, MAX_BACKS), p.count, meta, deck);
    });

    // c2) Robo que me elimina a mi: mi mano queda vacia; la pila se forma
    // junto a mi asiento con el mismo drama.
    var meSeatEl = b.querySelector('.me-seat');
    var meAv = meSeatEl && meSeatEl.querySelector('.seat-av');
    var meNum = meAv ? (/\bav-(\d+)\b/.exec(meAv.className) || [])[1] : '';
    if (meSeatEl && deck && meNum !== undefined && meNum !== '' && meta.drawSeat === meNum && meta.drawCount > 0 &&
        prev.order.length > 0 && order.length === 0) {
      holdOut('me', oppPile(meSeatEl, Math.min(meta.drawCount, MAX_BACKS), prev.order.length, meta, deck));
    }

    // f) Reacomodo de la mano: FLIP de las cartas que siguen.
    each(order, function (id) {
      var p = prev.hand[id];
      if (!p) {
        return;
      }
      var el = now[id];
      var nb = box(el);
      var dx = p.box.cx - nb.cx;
      var dy = p.box.cy - nb.cy;
      if (Math.abs(dx) + Math.abs(dy) < 1) {
        return;
      }
      var base = getComputedStyle(el).transform;
      base = base && base !== 'none' ? ' ' + base : '';
      el.animate([
        { transform: 'translate(' + dx.toFixed(1) + 'px,' + dy.toFixed(1) + 'px)' + base },
        { transform: 'translate(0px,0px)' + base }
      ], { duration: FLIP_MS, easing: 'cubic-bezier(.2,.8,.2,1)' });
    });

    // e) Precoz: sacudida + destello rojo (solo si de verdad robo el castigo,
    // para no repetirlo en versiones de solo reloj).
    if (meta.ootSeat !== '' && meta.ootSeat !== '-1') {
      if (meta.ootMe) {
        var oc = meta.ootCard && now[meta.ootCard];
        if (oc && fresh.length) {
          shake(oc, 140);
        }
      } else {
        var li = b.querySelector('li.opp[data-seat="' + meta.ootSeat + '"]');
        var pc = prev.opps[meta.ootSeat];
        if (li && pc && oppCount(li) > pc.count) {
          shake(li, 0);
        }
      }
    }

    // g) Rival eliminado en esta version (tras su pila, si la hubo).
    var elimAt = 0;
    each(b.querySelectorAll('li.opp.is-out[data-seat]'), function (li) {
      var seat = li.getAttribute('data-seat');
      var p = prev.opps[seat];
      if (p && !p.out) {
        var w = st.outWait[seat] || 0;
        if (w) {
          keepAlive(li, w);
        }
        elimAt = Math.max(elimAt, eliminate(li, w));
      }
    });
    // Yo, eliminado en esta version (tras mi pila, si la hubo).
    var meOutEl = b.querySelector('.me-seat.is-out');
    if (meOutEl && prev.ok && !prev.meOut) {
      elimAt = Math.max(elimAt, eliminate(meOutEl, st.outWait.me || 0));
    }
    var wait = 0;
    each(Object.keys(st.outWait), function (k) { wait = Math.max(wait, st.outWait[k]); });
    st.outWait = {};
    // El aviso "ELIMINADO" y su sonido llegan con el golpe del sello.
    wait = elimAt;
    if (wait) {
      // El aviso "ELIMINADO" y su sonido esperan al golpe final de la pila.
      var nt = b.querySelector('.notice.n-eliminated');
      if (nt) {
        nt.animate([
          { opacity: 0, transform: 'scale(0.6)' },
          { opacity: 1, transform: 'scale(1.08)', offset: 0.6 },
          { opacity: 1, transform: 'scale(1)' }
        ], { duration: 420, delay: wait, fill: 'backwards', easing: EASE_OUT });
      }
      window.avalanchaEspera = Date.now() + wait;
    }
    // La ruleta no dice cuantas cartas fueron hasta que cae la ultima.
    if (st.roul && st.roulWait > 0 && rn) {
      rn.animate([
        { opacity: 0, transform: 'scale(0.6)' },
        { opacity: 1, transform: 'scale(1.08)', offset: 0.6 },
        { opacity: 1, transform: 'scale(1)' }
      ], { duration: 420, delay: st.roulWait, fill: 'backwards', easing: EASE_OUT });
      window.avalanchaEspera = Math.max(window.avalanchaEspera || 0, Date.now() + st.roulWait);
      // Tampoco el rotulo "Robas N cartas" ni la ultima linea del historial.
      each(b.querySelectorAll('.draw-anim, .log-last'), function (el) {
        el.animate([{ opacity: 0 }, { opacity: 0 }], { duration: st.roulWait });
      });
    }

    // h) Fin: el cartel espera a la carta ganadora (si vuela) o a la pila
    // que elimino al penultimo jugador.
    if (!prev.finished && b.querySelector('.table[data-phase="finished"]')) {
      var endAt = Math.max(st.queue.length ? PLAY_MS : 0, wait ? wait + 900 : 0);
      var party = celebrate(b, endAt);
      if (party) {
        // La musica de victoria entra con el golpe dorado.
        window.avalanchaEspera = Math.max(window.avalanchaEspera || 0, Date.now() + endAt + 200);
      }
      delayEnd(b, endAt + party);
    }
  }

  // ---------- Reparto inicial (momento principal) ----------
  // Al empezar la partida las cartas salen del mazo como un reparto real:
  // una vuelta por jugador, empezando por mi, siete veces; las mias llegan
  // de cara con giro y las de los rivales como dorsos a su avatar. Todo cabe
  // en DEAL_SPAN; si un bot juega antes, la version nueva lo corta y las
  // cartas quedan en su sitio (cancelAll).
  // ---------- Drama de las rafagas ----------
  // Cuanto mas larga la rafaga, mas fuerte: la mesa tiembla e inclina en 3D
  // con cada carta, un "+N" gigante crece y se enrojece, y al final un golpe
  // grave sacude todo. Nada de esto corre con movimiento reducido (run() no
  // se llama).
  function heat(k) {
    return Math.min(1, k / 10); // 0..1 segun la carta k (desde 0)
  }

  function quake(k, big) {
    var felt = document.querySelector('#board .felt');
    var h = big ? 1 : heat(k);
    var amp = big ? 9 : 1.5 + h * 5;
    var tilt = big ? 4 : 0.6 + h * 2.2;
    var rx = (Math.random() - 0.5) * 2;
    var ry = (Math.random() - 0.5) * 2;
    var frames = [
      { transform: 'none' },
      { transform: 'perspective(1100px) translate(' + (rx * amp).toFixed(1) + 'px,' + (amp * 0.6).toFixed(1) + 'px) rotateX(' + tilt.toFixed(2) + 'deg) rotateY(' + (ry * tilt).toFixed(2) + 'deg)', offset: 0.25 },
      { transform: 'perspective(1100px) translate(' + (-rx * amp * 0.5).toFixed(1) + 'px,' + (-amp * 0.25).toFixed(1) + 'px) rotateX(' + (-tilt * 0.4).toFixed(2) + 'deg)', offset: 0.6 },
      { transform: 'none' }
    ];
    var opts = { duration: big ? 420 : 180, easing: 'ease-out' };
    if (felt) {
      felt.animate(frames, opts);
    }
    var l = document.getElementById('fly-layer');
    if (l) {
      l.animate([
        { transform: 'none' },
        { transform: 'translate(' + (rx * amp).toFixed(1) + 'px,' + (amp * 0.6).toFixed(1) + 'px)', offset: 0.25 },
        { transform: 'none' }
      ], opts);
    }
  }

  // Golpe final de una rafaga larga.
  function finale(n, target) {
    if (n < 4) {
      return;
    }
    sfx('golpe', { rate: 1.1 - heat(n) * 0.2, gain: 0.5 + heat(n) * 0.5 });
    if (n >= 6) {
      sfx('fuego', { rate: 1.15 - heat(n) * 0.25, gain: 0.5 + heat(n) * 0.5 });
    }
    quake(n, true);
    if (target) {
      var tb = target.getBoundingClientRect();
      fx('slam', tb.left + tb.width / 2, tb.top + tb.height / 2, heat(n), seatNum(target));
      badge(tb.left + tb.width / 2, tb.top - 18, n - 1, true);
      target.animate([
        { scale: '1', filter: 'brightness(1)' },
        { scale: '1.35', filter: 'brightness(1.8) drop-shadow(0 0 14px rgba(255,70,40,.95))', offset: 0.3 },
        { scale: '1', filter: 'brightness(1)' }
      ], { duration: 520, easing: 'ease-out' });
    }
  }

  // ---------- Robo de un rival: pila que crece y sube de tono ----------
  // Los dorsos salen del mazo a un ritmo pausado y se apilan junto a la
  // ficha del rival, cada uno un poco mas arriba y torcido, con su golpe de
  // papel y un tono que sube un semitono por carta (como al puntuar en un
  // juego de cartas con mucho "jugo"). Su contador sube con cada carta y al
  // final la pila entera se recoge en su avatar.
  function oppPile(li, n, before, meta, deck) {
    if (n <= 0) {
      return;
    }
    var cz = cascade(meta, li.getAttribute('data-seat'), n, st.roul);
    // Con pausa del servidor, la pila entera cabe en ella (si llega antes
    // otra jugada, el vuelo se corta); sin pausa, ritmo fijo. En la ruleta,
    // mas lento: cada dorso es una carta que no era del color.
    var step = st.roul ? ROUL_MAX : PILE_STEP;
    if (cz.span > 0 && n > 1) {
      step = st.roul ? Math.max(ROUL_MIN, Math.min(ROUL_MAX, (cz.span - PILE_MS - 150) / (n - 1)))
        : Math.max(70, Math.min(260, (cz.span - PILE_MS - 150) / (n - 1)));
    }
    if (st.roul) {
      st.roulWait = Math.max(st.roulWait, cz.delay + (n - 1) * step + PILE_MS);
    }
    var offs = [];
    for (var oi = 0; oi < n; oi++) {
      offs.push(oi * step);
    }
    if (!st.roul && n >= 3) {
      offs = accel(n, 380, 110, cz.span > 0 ? cz.span - PILE_MS - 150 : 0);
    }
    window.avalanchaRafaga = Date.now();
    var av = chipBox(li);
    // La pila se forma al lado de la ficha, hacia el centro de la mesa, para
    // no tapar avatar ni contador.
    var cb = li.getBoundingClientRect();
    var dk = deck || { cx: window.innerWidth / 2, cy: window.innerHeight / 2 };
    var dirx = dk.cx - (cb.left + cb.width / 2);
    var diry = dk.cy - (cb.top + cb.height / 2);
    var dl = Math.sqrt(dirx * dirx + diry * diry) || 1;
    var reach = cb.width / 2 + PILE_W * 0.9;
    var base = {
      cx: cb.left + cb.width / 2 + dirx / dl * reach,
      cy: cb.top + cb.height / 2 + diry / dl * Math.min(reach, cb.height / 2 + PILE_W)
    };
    // Con zonas: la pila cae sobre el taquito del rival y al recogerse se
    // suma a el. Los dorsos nuevos del taquito esperan ocultos.
    var sid = li.getAttribute('data-seat');
    var stack = sid !== null ? document.querySelector('#board .zone[data-seat="' + sid + '"] .opp-stack') : null;
    var newCards = [];
    if (stack) {
      var sb = stack.getBoundingClientRect();
      var cards = stack.querySelectorAll('.stack-card');
      var keep = Math.min(Math.max(before, 0), cards.length);
      each(cards, function (c, i) {
        if (i >= keep) {
          c.style.visibility = 'hidden';
          newCards.push(c);
        }
      });
      base = { cx: sb.left + sb.width / 2, cy: sb.top + sb.height / 2 - keep * 3.4 - 6 };
      av = { cx: sb.left + sb.width / 2, cy: sb.top + sb.height / 2, w: sb.width, h: sb.height, a: 0 };
    }
    var w = PILE_W;
    var cnt = li.querySelector('.opp-count') || li.querySelector('.me-count strong');
    var tmp = null;
    if (!cnt && li.classList.contains('is-out')) {
      // Eliminado en esta version: contador temporal hasta el golpe final.
      var holder = li.querySelector('.opp-seat') || li;
      tmp = document.createElement('span');
      tmp.className = 'opp-count';
      tmp.setAttribute('aria-hidden', 'true');
      holder.appendChild(tmp);
      cnt = tmp;
    }
    var shown = before;
    if (cnt) {
      cnt.textContent = String(before);
    }
    var kept = [];
    var landed = 0;
    var collect = function () {
      each(kept, function (f, k) {
        each(f.anims, function (a) { a.cancel(); });
        var dx = av.cx - f.box.cx;
        var dy = av.cy - f.box.cy;
        // Remolino 3D hacia el avatar: cada carta gira sobre su eje vertical
        // y se encoge mientras cae en espiral.
        var spin = (k % 2 ? 1 : -1) * (300 + k * 20);
        var a = f.node.animate([
          { transform: tf(0, 0, f.box.a, 1), opacity: 1 },
          { transform: tf(dx * 0.35 + (k % 2 ? 24 : -24), dy * 0.35 - 18, f.box.a + spin * 0.4, 1.15), opacity: 1, offset: 0.4 },
          { transform: tf(dx, dy, spin, 0.25), opacity: 0 }
        ], { duration: 460, delay: (kept.length - 1 - k) * 28, easing: 'cubic-bezier(.5,0,.75,0)', fill: 'both' });
        var inner3d = f.node.firstChild;
        var b3 = inner3d ? inner3d.animate([
          { transform: 'rotateY(0deg)' }, { transform: 'rotateY(' + (k % 2 ? 540 : -540) + 'deg)' }
        ], { duration: 460, delay: (kept.length - 1 - k) * 28, easing: 'ease-in', fill: 'both' }) : null;
        f.anims = b3 ? [a, b3] : [a];
        a.onfinish = function () {
          var i = st.flights.indexOf(f);
          if (i >= 0) {
            st.flights.splice(i, 1);
          }
          if (f.node.parentNode) {
            f.node.parentNode.removeChild(f.node);
          }
        };
      });
      var seatAv = li.querySelector('.seat-av');
      var hitAt = 380 + (kept.length - 1) * 28;
      setTimeout(function () {
        if (tmp && tmp.parentNode) {
          tmp.parentNode.removeChild(tmp);
        }
        each(newCards, function (c, i) {
          c.style.visibility = '';
          c.animate([{ opacity: 0, translate: '0 -14px' }, { opacity: 1, translate: '0 0' }],
            { duration: 220, delay: i * 25, easing: 'cubic-bezier(.2,1.4,.4,1)', fill: 'backwards' });
        });
      }, hitAt);
      setTimeout(function () {
        if (seatAv && seatAv.isConnected) {
          finale(n, seatAv);
          if (n < 4) {
            seatAv.animate([{ scale: '1' }, { scale: '1.18' }, { scale: '1' }], { duration: 300, easing: 'ease-out' });
          }
        }
      }, hitAt);
    };
    var total = cz.delay + offs[n - 1] + PILE_MS + PILE_HOLD + 380 + (n - 1) * 28;
    for (var k = 0; k < n; k++) {
      (function (k) {
        var t = {
          cx: base.cx + (Math.random() - 0.5) * 6,
          cy: base.cy - k * Math.min(PILE_RISE, 70 / n),
          w: w, h: w * 1.45,
          a: (Math.random() - 0.5) * 16
        };
        roce(cz.delay + offs[k]);
        queue({ front: null, from: deck, to: t, appear: true, stack: true, dur: PILE_MS, delay: cz.delay + offs[k],
          jitter: jitter(), easing: EASE_OUT, tumble: Math.random() < 0.5 ? -1 : 1,
          onLand: function () {
            sfx('carta', { rate: 0.9 + Math.random() * 0.2, gain: 0.7 });
            fx('land', t.cx, t.cy, Number(li.getAttribute('data-seat')), heat(k));
            chime(k);
            quake(k, false);
            badge(t.cx + (k % 2 ? 26 : -26), t.cy - t.h * 0.55, k, false);
            if (cnt) {
              shown += 1;
              cnt.textContent = String(shown);
              cnt.animate([{ scale: '1.5' }, { scale: '1' }], { duration: 240, easing: 'cubic-bezier(.2,1.6,.4,1)' });
            }
          },
          keep: function (f) {
            f.box = t;
            var h = heat(k);
            f.node.style.filter = 'drop-shadow(0 0 ' + (3 + h * 12).toFixed(0) + 'px hsl(' + (40 - h * 40).toFixed(0) + ' 100% 55% / ' + (0.5 + h * 0.45).toFixed(2) + '))';
            // Salto al puntuar: crece, se tuerce y vuelve con rebote.
            f.node.animate([
              { scale: '1.32', rotate: (k % 2 ? 7 : -7) + 'deg' },
              { scale: '0.96', rotate: (k % 2 ? -2 : 2) + 'deg', offset: 0.45 },
              { scale: '1', rotate: '0deg' }
            ], { duration: 280, easing: 'cubic-bezier(.2,1.5,.4,1)' });
            kept.push(f);
            landed++;
            if (landed === n) {
              setTimeout(function () {
                if (st.flights.indexOf(f) >= 0) {
                  collect();
                }
              }, PILE_HOLD);
            }
          } });
      })(k);
    }
    return total;
  }

  function landFn(el) {
    return function () { landSound(0, 1, 0.8); settle(el); };
  }

  function softLand() {
    landSound(0, 1, 0.3);
  }

  function deal(b) {
    var hand = b.querySelector('.hand[data-seat]');
    var deckEl = document.getElementById('deck');
    if (!hand || !deckEl) {
      return;
    }
    var deck = box(deckEl.querySelector('.card') || deckEl);
    var mine = hand.querySelectorAll('[data-card]');
    var seats = [{ me: true, n: mine.length }];
    each(b.querySelectorAll('li.opp[data-seat]'), function (li) {
      if (!li.classList.contains('is-out')) {
        seats.push({ li: li, n: Math.min(oppCount(li), 7) });
      }
    });
    var rounds = 0;
    var total = 0;
    each(seats, function (p) { rounds = Math.max(rounds, p.n); total += p.n; });
    if (!total) {
      return;
    }
    var step = Math.max(18, Math.min(70, (DEAL_SPAN - DEAL_MS) / Math.max(1, total - 1)));
    var hr = hand.getBoundingClientRect();
    var k = 0;
    for (var r = 0; r < rounds; r++) {
      for (var i = 0; i < seats.length; i++) {
        var p = seats[i];
        if (r >= p.n) {
          continue;
        }
        var delay = k * step;
        k++;
        if (p.me) {
          var el = mine[r];
          var t = box(el);
          var half = t.w / 2;
          t.cx = Math.min(Math.max(t.cx, hr.left + half), hr.right - half);
          queue({ key: 'card:' + el.getAttribute('data-card'), front: el, from: deck, to: t, flip: true, appear: true,
            dur: DEAL_MS, delay: delay, jitter: jitter(), onLand: landFn(el) });
        } else {
          var c = chipBox(p.li);
          queue({ front: null, from: deck, to: { cx: c.cx, cy: c.cy, w: c.w, h: c.h, a: jitter() }, fade: true, appear: true,
            dur: DEAL_MS, delay: delay, jitter: jitter(), onLand: softLand });
        }
      }
    }
    // La primera carta del descarte se da vuelta al terminar el reparto.
    var top = document.getElementById('discard-top');
    if (top) {
      queue({ key: 'top', front: top, from: deck, to: box(top), flip: true, land: true, appear: true,
        dur: PLAY_MS, delay: k * step + 60 });
    }
  }

  // ---------- Eliminacion de un rival ----------
  // El avatar recibe un golpe rojo y la ficha se apaga hasta su estado final
  // (.opp.is-out ya define el gris): explica por que ese rival deja de jugar.
  function eliminate(li, wait) {
    var at = wait || 250;
    var isMe = li.classList.contains('me-seat');
    var key = isMe ? 'me' : li.getAttribute('data-seat');
    var av = li.querySelector('.seat-av') || li;
    var seat = seatNum(av);
    // 1) Temblor con brillo rojo creciente: algo va a romperse.
    li.animate([
      { translate: '0 0', filter: 'drop-shadow(0 0 0 rgba(255,45,45,0))' },
      { translate: '-4px 1px', offset: 0.15 }, { translate: '5px -1px', offset: 0.3 },
      { translate: '-6px 0', offset: 0.45 }, { translate: '6px 1px', offset: 0.6 },
      { translate: '-7px -1px', offset: 0.75 },
      { translate: '0 0', filter: 'drop-shadow(0 0 16px rgba(255,45,45,.95))' }
    ], { duration: ELIM_SHAKE, delay: at, easing: 'linear' });
    // 2) Golpe: sello ELIMINADO, la ficha se rompe, la mesa salta y su
    // sector se tine de rojo antes de quedar gris.
    setTimeout(function () {
      if (!li.isConnected) {
        return;
      }
      var r = av.getBoundingClientRect();
      sfx('sello', { gain: 1 });
      quake(12, true);
      fx('shatter', r, seat);
      if (!reduced()) {
        burnBacks(r.left + r.width / 2, r.top + r.height / 2 + r.height * 0.9, isMe ? 7 : 5, isMe ? 46 : 30, seat);
      }
      stamp(r.left + r.width / 2, r.top + r.height / 2, 'ELIMINADO');
      var zp = document.querySelector('#board .zp[data-seat="' + key + '"]');
      if (zp) {
        zp.animate([{ fill: '#ff2a2a', fillOpacity: 0.55 }, { fill: '#ff2a2a', fillOpacity: 0.4, offset: 0.3 }, {}], { duration: 1100, easing: 'ease-out' });
      }
    }, at + ELIM_SHAKE);
    // scale (propiedad individual): no pisa el translate(-50%,-50%) de la ficha.
    li.animate([
      { filter: 'grayscale(0)', opacity: 1, scale: '1' },
      { filter: 'grayscale(0) brightness(1.6)', opacity: 1, scale: '1.15', offset: 0.15 },
      { filter: 'grayscale(0.85)', opacity: 0.6, scale: '1' }
    ], { duration: 1000, delay: at + ELIM_SHAKE, easing: EASE_OUT, fill: 'backwards' });
    return at + ELIM_SHAKE;
  }

  // stamp: sello grande que cae sobre (x, y), queda un momento y se va.
  function stamp(x, y, text) {
    var el = document.createElement('div');
    el.className = 'stamp';
    el.textContent = text;
    layer().appendChild(el);
    // Dentro de la pantalla aunque la ficha este pegada al borde (el sello
    // va torcido: un poco de margen extra).
    var hw = el.offsetWidth / 2 + 10;
    el.style.left = Math.min(Math.max(x, hw), window.innerWidth - hw) + 'px';
    el.style.top = Math.max(y, el.offsetHeight) + 'px';
    var flight = { node: el, anims: [] };
    st.flights.push(flight);
    var a = el.animate([
      { transform: 'translate(-50%,-50%) rotate(-24deg) scale(3)', opacity: 0 },
      { transform: 'translate(-50%,-50%) rotate(-10deg) scale(0.92)', opacity: 1, offset: 0.12 },
      { transform: 'translate(-50%,-50%) rotate(-10deg) scale(1)', opacity: 1, offset: 0.2 },
      { transform: 'translate(-50%,-50%) rotate(-10deg) scale(1)', opacity: 1, offset: 0.8 },
      { transform: 'translate(-50%,-40%) rotate(-10deg) scale(0.96)', opacity: 0 }
    ], { duration: 1700, easing: 'ease-out', fill: 'both' });
    flight.anims = [a];
    a.onfinish = function () {
      var i = st.flights.indexOf(flight);
      if (i >= 0) {
        st.flights.splice(i, 1);
      }
      if (el.parentNode) {
        el.parentNode.removeChild(el);
      }
    };
  }

  // ---------- Victoria ----------
  // El ganador recibe un golpe dorado y una tanda de fuegos artificiales;
  // si ganaste tu, ademas confeti y el rotulo GANASTE. Devuelve los ms que
  // dura (el cartel final espera).
  function celebrate(b, at) {
    var wins = [];
    each(b.querySelectorAll('li.opp.is-winner, .me-seat.is-winner'), function (el) {
      wins.push(el);
    });
    if (!wins.length) {
      return 0;
    }
    var meWin = !!b.querySelector('.me-seat.is-winner');
    var first = wins[0];
    var name = meWin ? '' : ((first.querySelector('.opp-name') || {}).textContent || '');
    setTimeout(function () {
      fx('heat', 1);
      sfx('golpe', { rate: 0.85, gain: 1 });
      quake(14, true);
      each(wins, function (w) {
        var av = w.querySelector('.seat-av') || w;
        var r = av.getBoundingClientRect();
        fx('slam', r.left + r.width / 2, r.top + r.height / 2, 1, seatNum(av));
        av.animate([
          { scale: '1', filter: 'brightness(1)' },
          { scale: '1.8', filter: 'brightness(1.7) drop-shadow(0 0 22px rgba(255,212,59,1))', offset: 0.18 },
          { scale: '1.35', filter: 'brightness(1.3) drop-shadow(0 0 14px rgba(255,212,59,.9))', offset: 0.5 },
          { scale: '1', filter: 'brightness(1)' }
        ], { duration: WIN_MS, easing: 'ease-out' });
      });
      banner(meWin ? 'GANASTE!' : 'GANA ' + name.toUpperCase());
    }, at);
    // Fuegos: alrededor del ganador (o por toda la pantalla si eres tu).
    var shots = meWin ? 6 : 4;
    for (var i = 0; i < shots; i++) {
      (function (i) {
        setTimeout(function () {
          var av = (first.querySelector('.seat-av') || first).getBoundingClientRect();
          var x = meWin ? window.innerWidth * (0.15 + Math.random() * 0.7) : av.left + av.width / 2 + (Math.random() - 0.5) * 360;
          var y = meWin ? window.innerHeight * (0.12 + Math.random() * 0.4) : av.top + av.height / 2 + (Math.random() - 0.7) * 220;
          fx('firework', x, y, i);
          sfx('estallido', { rate: 0.85 + Math.random() * 0.3, gain: 0.7 + Math.random() * 0.3 });
        }, at + 320 + i * (meWin ? 330 : 420));
      })(i);
    }
    if (meWin) {
      setTimeout(function () { fx('confetti'); }, at + 500);
    }
    return WIN_MS + 400;
  }

  // banner: rotulo de victoria en el centro de la pantalla.
  function banner(text) {
    var el = document.createElement('div');
    el.className = 'win-banner';
    el.textContent = text;
    if (window.avalanchaWave) {
      window.avalanchaWave(el, text, false);
    }
    // Que quepa en una linea: ~0.62 em por caracter en esta tipografia.
    el.style.fontSize = Math.min(110, window.innerWidth * 0.9 / (text.length * 0.62)).toFixed(0) + 'px';
    layer().appendChild(el);
    var flight = { node: el, anims: [] };
    st.flights.push(flight);
    var a = el.animate([
      { transform: 'translate(-50%,-50%) perspective(600px) rotateX(80deg) scale(2.2)', opacity: 0 },
      { transform: 'translate(-50%,-50%) perspective(600px) rotateX(-8deg) scale(0.95)', opacity: 1, offset: 0.14 },
      { transform: 'translate(-50%,-50%) perspective(600px) rotateX(0deg) scale(1)', opacity: 1, offset: 0.22 },
      { transform: 'translate(-50%,-50%) scale(1.04)', opacity: 1, offset: 0.85 },
      { transform: 'translate(-50%,-90%) scale(0.9)', opacity: 0 }
    ], { duration: WIN_MS + 500, easing: 'ease-out', fill: 'both' });
    flight.anims = [a];
    a.onfinish = function () {
      var i = st.flights.indexOf(flight);
      if (i >= 0) {
        st.flights.splice(i, 1);
      }
      if (el.parentNode) {
        el.parentNode.removeChild(el);
      }
    };
  }


  // holdOut: el asiento seat se elimina cuando termine su pila (ms).
  function holdOut(seat, ms) {
    st.outWait[seat] = Math.max(st.outWait[seat] || 0, ms || 0);
  }

  // keepAlive: mientras se forma la pila, la ficha del rival sigue viva: se
  // oculta el rotulo ELIMINADO y se muestra un contador temporal.
  function keepAlive(li, ms) {
    var state = li.querySelector('.opp-state');
    if (state) {
      state.animate([{ opacity: 0 }, { opacity: 0 }], { duration: ms });
    }
  }

  // ---------- Fin de partida ----------
  // El cartel final espera a que la ultima carta aterrice en el descarte.
  function delayEnd(b, wait) {
    var bd = b.querySelector('.backdrop-end');
    if (!bd) {
      return;
    }
    bd.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 260, delay: wait, easing: 'ease-out', fill: 'backwards' });
    var m = bd.querySelector('.modal');
    if (m) {
      m.animate([
        { transform: 'translateY(18px) scale(0.94)', opacity: 0 },
        { transform: 'none', opacity: 1 }
      ], { duration: 420, delay: wait + 80, easing: EASE_OUT, fill: 'backwards' });
    }
  }

  // ---------- Sala de espera: quien entra ----------
  function lobbyEnter(prev, b) {
    if (!prev || !prev.lobby) {
      return;
    }
    var gentle = prefersReduced();
    each(b.querySelectorAll('.players .player:not(.is-empty)'), function (li) {
      var n = li.querySelector('.player-name');
      if (!n || prev.lobby[n.textContent]) {
        return;
      }
      li.animate(gentle ? [{ opacity: 0 }, { opacity: 1 }] : [
        { opacity: 0, transform: 'translateY(8px) scale(0.97)' },
        { opacity: 1, transform: 'none' }
      ], { duration: gentle ? 200 : 320, easing: EASE_OUT });
      var av = li.querySelector('.avatar');
      if (av && !gentle) {
        av.animate([{ transform: 'scale(0.4)' }, { transform: 'scale(1.12)', offset: 0.6 }, { transform: 'scale(1)' }],
          { duration: 420, delay: 60, easing: EASE_OUT, fill: 'backwards' });
      }
    });
  }

  // ---------- Movimiento reducido ----------
  // Sin vuelos ni sacudidas: lo nuevo (cartas recibidas, tope del descarte,
  // rival eliminado) aparece con un fundido breve para que el cambio se note.
  function soft(prev, b) {
    var fadeIn = function (el, dur) {
      el.animate([{ opacity: 0 }, { opacity: 1 }], { duration: dur || 200, easing: 'ease-out' });
    };
    each(b.querySelectorAll('.hand [data-card]'), function (el) {
      if (!prev.hand[el.getAttribute('data-card')]) {
        fadeIn(el);
      }
    });
    var top = document.getElementById('discard-top');
    if (top && (top.getAttribute('data-top-card') || '') !== prev.topId) {
      fadeIn(top.parentNode, 220);
    }
    each(b.querySelectorAll('li.opp.is-out[data-seat]'), function (li) {
      var p = prev.opps[li.getAttribute('data-seat')];
      if (p && !p.out) {
        li.animate([{ opacity: 1, filter: 'grayscale(0)' }, { opacity: 0.6, filter: 'grayscale(0.85)' }],
          { duration: 400, easing: 'ease-out', fill: 'backwards' });
      }
    });
  }

  function shake(el, delay) {
    var cs = getComputedStyle(el);
    var base = cs.transform && cs.transform !== 'none' ? cs.transform + ' ' : '';
    var sh = cs.boxShadow && cs.boxShadow !== 'none' ? cs.boxShadow : '0 0 0 0 rgba(0,0,0,0)';
    var red = '0 0 0 3px #ff2d2d, 0 0 22px 6px rgba(255,45,45,0.85)';
    el.animate([
      { transform: base + 'translate(0px,0px) rotate(0deg)', boxShadow: sh },
      { transform: base + 'translate(0px,-14px) rotate(-4deg)', boxShadow: red, offset: 0.18 },
      { transform: base + 'translate(-6px,0px) rotate(3deg)', boxShadow: red, offset: 0.36 },
      { transform: base + 'translate(5px,0px) rotate(-2.5deg)', boxShadow: red, offset: 0.52 },
      { transform: base + 'translate(-3px,0px) rotate(1.5deg)', boxShadow: red, offset: 0.68 },
      { transform: base + 'translate(0px,0px) rotate(0deg)', boxShadow: sh }
    ], { duration: 760, delay: delay, easing: 'ease-out' });
  }

  // ---------- Enganche con htmx ----------
  function isBoard(ev) {
    var t = (ev.detail && ev.detail.target) || ev.target;
    return !!t && t.id === 'board';
  }

  function afterSwap(ev) {
    if (!isBoard(ev)) {
      return;
    }
    var prev = st.pending;
    st.pending = null;
    var b = board();
    var table = b && b.querySelector('.table');
    if (!table) {
      // Sala de espera: solo la entrada de quien llega.
      cancelAll();
      if (canAnimate && !document.hidden) {
        lobbyEnter(prev, b);
      }
      st.version = -1;
      st.topId = '';
      st.topNode = null;
      st.ghosts = [];
      return;
    }
    // Votos de revancha: el cartel final ya estaba a la vista, no vuelve a
    // entrar con cada voto (antes del primer pintado).
    var still = prev && prev.finished && table.getAttribute('data-phase') === 'finished';
    each(b.querySelectorAll('.backdrop-end'), function (bd) {
      bd.classList.toggle('is-still', !!still);
    });
    var hand = b.querySelector('.hand[data-seat]');
    if (hand && prev && prev.ok) {
      hand.scrollLeft = prev.scroll; // igual que app.js, pero antes de medir
    }
    updatePile(document.getElementById('discard-top'));
    var meta = metaOf(b);
    if (meta.version === st.version) {
      reapplyHidden(); // eco de la misma version: no repetir
      return;
    }
    var first = st.version < 0 || meta.version < st.version;
    st.version = meta.version;
    cancelAll();
    // Partida nueva desde la sala de espera o desde la revancha: reparto.
    var isNew = prev && (prev.lobby || prev.finished) && table.getAttribute('data-phase') !== 'finished';
    if (isNew && !reduced()) {
      if (meta.playFresh) {
        st.playCard = meta.playCard;
      }
      deal(b);
      return;
    }
    if (first || !prev || !prev.ok || reduced()) {
      if (meta.playFresh) {
        st.playCard = meta.playCard;
      }
      if (!first && prev && prev.ok && canAnimate && !document.hidden && prefersReduced()) {
        soft(prev, b);
      }
      return;
    }
    run(prev, b, meta);
  }

  // Version de mesa de un board entrante (HTML en texto); -1 si no es mesa.
  var reVersion = /<section class="table[^>]*?data-version="(\d+)"/;
  function incomingVersion(html) {
    var m = typeof html === 'string' ? reVersion.exec(html) : null;
    return m ? num(m[1]) : -1;
  }

  // lobbyKey normaliza un board de sala de espera para compararlo: la
  // respuesta del POST trae ademas el #flash fuera de banda y el SSE llega
  // recortado. '' si no es sala de espera.
  function lobbyKey(html) {
    if (typeof html !== 'string' || incomingVersion(html) >= 0 || html.indexOf('class="lobby') < 0) {
      return '';
    }
    var i = html.indexOf('<div id="flash"');
    return (i >= 0 ? html.slice(0, i) : html).replace(/\r\n?/g, '\n').trim();
  }

  // El actor recibe su board dos veces (respuesta del POST y eco SSE) con
  // la misma version y el mismo estado: el segundo no se aplica, asi no
  // corta el reacomodo ni la sacudida en curso.
  function sameVersion(html) {
    var b = board();
    var cur = b && b.querySelector('.table[data-version]');
    if (!cur) {
      // Sala de espera (sin version): el mismo HTML que el ultimo aplicado
      // es el eco del propio clic; repintarlo cortaria la entrada animada.
      return lobbyKey(html) !== '' && lobbyKey(html) === st.lobbyHtml;
    }
    var v = incomingVersion(html);
    return v >= 0 && v === num(cur.getAttribute('data-version'));
  }

  document.addEventListener('htmx:beforeSwap', function (ev) {
    if (!isBoard(ev)) {
      return;
    }
    if (ev.detail.shouldSwap && !ev.detail.isError && sameVersion(ev.detail.serverResponse)) {
      ev.detail.shouldSwap = false;
      return;
    }
    if (!ev.detail.isError) {
      st.lobbyHtml = lobbyKey(ev.detail.serverResponse);
    }
    st.pending = snapshot();
  });
  document.addEventListener('htmx:sseBeforeMessage', function (ev) {
    if (!ev.target || ev.target.id !== 'board') {
      return;
    }
    if (ev.detail && sameVersion(ev.detail.data)) {
      ev.preventDefault();
      return;
    }
    st.lobbyHtml = ev.detail ? lobbyKey(ev.detail.data) : '';
    st.pending = snapshot();
  });
  document.addEventListener('htmx:afterSwap', afterSwap);
  document.addEventListener('htmx:afterSettle', function (ev) {
    if (isBoard(ev)) {
      keepTop();
      launch();
    }
  });

  // Estado inicial (pagina completa o cambio de pagina sin recargar): no se
  // anima, solo la pila.
  function init() {
    var b = board();
    if (!b || !b.querySelector('.table')) {
      return;
    }
    var meta = metaOf(b);
    st.version = meta.version;
    if (meta.playFresh) {
      st.playCard = meta.playCard;
    }
    updatePile(document.getElementById('discard-top'));
    keepTop();
  }
  init();

  // Portada <-> sala sin recargar: se cortan los vuelos de la pagina que se
  // va y se empieza de cero con la nueva (como una carga completa).
  function freshPage() {
    cancelAll();
    st.pending = null;
    st.version = -1;
    st.topId = '';
    st.topNode = null;
    st.ghosts = [];
    init();
  }
  document.addEventListener('htmx:afterSwap', function (ev) {
    if (ev.target && ev.target.id === 'app') {
      freshPage();
    }
  });
  // Atras/adelante: htmx pide la pagina y cambia #app (sin recargar).
  document.addEventListener('htmx:historyRestore', freshPage);
})();
