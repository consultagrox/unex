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
// prefers-reduced-motion no se anima nada. Un board con la misma version
// que el actual (eco SSE de mi propio POST, o la respuesta del POST si el
// eco llego antes) no se aplica: es el mismo estado. Una version ya vista
// no se repite; una version nueva cancela los vuelos en curso.
(function () {
  'use strict';

  var MAX_FLY = 12;      // cartas animadas por robo; el resto aparece directo
  var MAX_BACKS = 10;    // dorsos hacia un rival
  var FLY_MS = 560;      // duracion de un vuelo
  var PLAY_MS = 520;     // jugada hasta el tope
  var STEP_MS = 120;     // paso de la cascada sin pausa del servidor
  var FLIP_MS = 300;     // reacomodo de la mano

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
    pending: null  // foto previa al swap
  };

  function reduced() {
    return !canAnimate || !!(mq && mq.matches) || document.hidden;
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
    var s = { ok: false, hand: {}, order: [], topId: '', top: null, deck: null, deckCount: -1, opps: {}, scroll: 0, oppsBox: null };
    var table = b && b.querySelector('.table');
    if (!table) {
      return s;
    }
    s.ok = true;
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
      s.opps[li.getAttribute('data-seat')] = { box: chipBox(li), count: oppCount(li) };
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
    // Cartas oscuras de Extremo tambien en vuelo (la capa esta fuera de #board).
    l.classList.toggle('deck-dark', !!document.querySelector('#board .deck-dark'));
    return l;
  }

  // Copia inerte de una carta para la capa (sin ids, htmx ni foco).
  function cleanClone(el) {
    var c = el.cloneNode(true);
    each(['id', 'data-card', 'data-top-card', 'hx-post', 'hx-vals', 'hx-target', 'hx-swap', 'hx-disabled-elt', 'role', 'aria-label', 'disabled', 'style'], function (a) {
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
    var w = o.fade ? o.from.w : o.to.w;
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
    var end = o.fade ? 0 : 1;
    var frames = [
      { transform: tf(dx, dy, a0, s0), opacity: o.appear ? 0 : 1, offset: 0 },
      { opacity: 1, offset: 0.08 },
      { transform: tf(dx * 0.45, dy * 0.45 - arc, (a0 + a1) / 2 + jit, (s0 + s1) / 2 * 1.08), opacity: 1, offset: 0.45 }
    ];
    if (o.land) {
      frames.push({ transform: tf(0, 0, a1, 1), offset: 0.8 });
      frames.push({ transform: tf(0, -5, a1, 1.035), offset: 0.9 });
      frames.push({ transform: tf(0, 0, a1, 1), opacity: 1, offset: 1 });
    } else {
      frames.push({ transform: tf(0, 0, a1, s1 * (o.fade ? 0.85 : 1)), opacity: end, offset: 1 });
    }
    var opts = { duration: o.dur, delay: o.delay || 0, fill: 'both', easing: 'cubic-bezier(.3,.7,.25,1)' };
    var flight = { node: node, anims: [] };
    var main = node.animate(frames, opts);
    flight.anims.push(main);
    if (o.flip && o.front) {
      flight.anims.push(inner.animate([
        { transform: 'rotateY(180deg)', offset: 0 },
        { transform: 'rotateY(180deg)', offset: 0.12 },
        { transform: 'rotateY(0deg)', offset: 0.7 },
        { transform: 'rotateY(0deg)', offset: 1 }
      ], { duration: o.dur, delay: o.delay || 0, fill: 'both', easing: 'ease-in-out' }));
    }
    st.flights.push(flight);
    main.onfinish = function () {
      var i = st.flights.indexOf(flight);
      if (i < 0) {
        return; // cancelado
      }
      st.flights.splice(i, 1);
      if (o.key) {
        unhide(o.key);
      }
      if (node.parentNode) {
        node.parentNode.removeChild(node);
      }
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
  function cascade(meta, seat, n) {
    var vis = Math.min(n, MAX_FLY);
    var delay = 0;
    var span = 0;
    if (meta.drawCount > 0 && meta.drawSeat === String(seat) && meta.leftMs > 0) {
      delay = Math.max(0, meta.delayMs);
      span = meta.leftMs - delay;
    }
    var step = STEP_MS;
    if (span > FLY_MS && vis > 1) {
      step = Math.max(45, Math.min((span - FLY_MS) / (vis - 1), Math.max(meta.perCard, STEP_MS)));
    } else if (span > 0 && vis > 1) {
      step = 60;
    }
    return { vis: vis, delay: delay, step: step };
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
          if (src) {
            queue({ front: src.el, from: src.box, to: tgt, fade: true, dur: PLAY_MS, delay: 90 + i * 80 });
          } else if (from) {
            queue({ front: null, from: from, to: tgt, fade: true, appear: true, dur: PLAY_MS, delay: 90 + i * 80 });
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
      var cz = cascade(meta, mySeat, fresh.length);
      each(fresh.slice(0, cz.vis), function (id, k) {
        var el = now[id];
        var t = box(el);
        var half = t.w / 2;
        t.cx = Math.min(Math.max(t.cx, hr.left + half), hr.right - half);
        if (origin) {
          queue({ key: 'card:' + id, front: el, from: origin, to: t, flip: flipIn, appear: true, dur: FLY_MS, delay: cz.delay + k * cz.step, jitter: jitter() });
        }
      });
    }

    // c) Robo de rivales: dorsos del mazo a su chip (solo si el mazo cambio).
    each(b.querySelectorAll('li.opp[data-seat]'), function (li) {
      var seat = li.getAttribute('data-seat');
      var p = prev.opps[seat];
      var c = oppCount(li);
      if (!p || p.count < 0 || c <= p.count || !drew || !deck) {
        return;
      }
      var n = Math.min(c - p.count, MAX_BACKS);
      var cz = cascade(meta, seat, n);
      var to = chipBox(li);
      for (var k = 0; k < n; k++) {
        var t = { cx: to.cx, cy: to.cy, w: to.w, h: to.h, a: jitter() };
        queue({ front: null, from: deck, to: t, fade: true, appear: true, dur: FLY_MS, delay: cz.delay + k * cz.step, jitter: jitter() });
      }
    });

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
      // Sala de espera: sin mesa no hay nada que animar.
      cancelAll();
      st.version = -1;
      st.topId = '';
      st.topNode = null;
      st.ghosts = [];
      return;
    }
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
    if (first || !prev || !prev.ok || reduced()) {
      if (meta.playFresh) {
        st.playCard = meta.playCard;
      }
      return;
    }
    run(prev, b, meta);
  }

  // Version y diseno de mesa de un board entrante (HTML en texto);
  // version -1 si no es mesa.
  var reVersion = /<section class="table[^>]*?data-version="(\d+)"/;
  var reTheme = /<section class="table[^>]*?data-theme="([a-z]+)"/;
  function incomingVersion(html) {
    var m = typeof html === 'string' ? reVersion.exec(html) : null;
    return m ? num(m[1]) : -1;
  }
  function incomingTheme(html) {
    var m = typeof html === 'string' ? reTheme.exec(html) : null;
    return m ? m[1] : '';
  }

  // El actor recibe su board dos veces (respuesta del POST y eco SSE) con
  // la misma version y el mismo estado: el segundo no se aplica, asi no
  // corta el reacomodo ni la sacudida en curso. Un cambio de diseno de mesa
  // (v11) no sube la version de la partida, asi que tambien se compara.
  function sameVersion(html) {
    var b = board();
    var cur = b && b.querySelector('.table[data-version]');
    if (!cur) {
      return false;
    }
    var v = incomingVersion(html);
    return v >= 0 && v === num(cur.getAttribute('data-version')) &&
      incomingTheme(html) === (cur.getAttribute('data-theme') || '');
  }

  document.addEventListener('htmx:beforeSwap', function (ev) {
    if (!isBoard(ev)) {
      return;
    }
    if (ev.detail.shouldSwap && !ev.detail.isError && sameVersion(ev.detail.serverResponse)) {
      ev.detail.shouldSwap = false;
      return;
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
    st.pending = snapshot();
  });
  document.addEventListener('htmx:afterSwap', afterSwap);
  document.addEventListener('htmx:afterSettle', function (ev) {
    if (isBoard(ev)) {
      keepTop();
      launch();
    }
  });

  // Estado inicial (pagina completa): no se anima, solo la pila.
  (function init() {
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
  })();
})();
