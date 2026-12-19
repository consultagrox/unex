// UNOX - mejoras progresivas del cliente (archivo externo, compatible
// con la CSP script-src 'self'). No contiene reglas del juego: solo
// atajos de teclado, copiar enlace, abrir/cerrar el historial, conservar el
// estado visual (scroll de la mano, historial abierto) entre los reemplazos
// de #board por htmx/SSE e interpolar la cuenta regresiva del reloj.
(function () {
  'use strict';

  var saved = { hand: 0, log: false };

  // Atajos: cualquier boton visible con data-key="x" se activa con la tecla x.
  // Si hay un modal abierto solo cuentan sus botones.
  document.addEventListener('keyup', function (ev) {
    if (ev.ctrlKey || ev.metaKey || ev.altKey) {
      return;
    }
    var t = ev.target;
    if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) {
      return;
    }
    var key = String(ev.key || '').toLowerCase();
    if (!/^[a-z0-9]$/.test(key)) {
      return;
    }
    var board = document.getElementById('board');
    if (!board || document.querySelector('dialog[open]')) {
      return; // v6: con la ayuda o el avatar abiertos no hay atajos
    }
    var scope = board.querySelector('.modal') || board;
    var btn = scope.querySelector('[data-key="' + key + '"]');
    if (btn && !btn.disabled) {
      ev.preventDefault();
      btn.click();
    }
  });

  // Copiar el enlace de invitacion. Con data-share, en el movil se abre la
  // hoja de compartir del sistema (si la hay); si no, se copia. El aviso
  // "Copiado" va en [data-copy-label] si existe (asi no se pierde el icono)
  // o en el propio boton.
  document.addEventListener('click', function (ev) {
    var btn = ev.target.closest ? ev.target.closest('[data-copy]') : null;
    if (!btn) {
      return;
    }
    var url = location.origin + btn.getAttribute('data-copy');
    var label = btn.querySelector('[data-copy-label]');
    var target = label || btn;
    var done = function () {
      if (!btn.hasAttribute('data-copy-old')) {
        btn.setAttribute('data-copy-old', target.textContent);
      }
      target.textContent = label && label.classList.contains('copy-done') ? 'Copiado' : 'Enlace copiado';
      btn.classList.add('is-copied');
      clearTimeout(btn._copyT);
      btn._copyT = setTimeout(function () {
        target.textContent = btn.getAttribute('data-copy-old');
        btn.removeAttribute('data-copy-old');
        btn.classList.remove('is-copied');
      }, 1800);
    };
    var copy = function () {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(url).then(done, function () {});
      }
    };
    var touch = window.matchMedia && window.matchMedia('(pointer: coarse)').matches;
    if (btn.hasAttribute('data-share') && touch && navigator.share) {
      navigator.share({ title: 'UNOX', text: 'Juega conmigo a UNOX', url: url }).catch(function () {});
      return;
    }
    copy();
  });

  // Historial (drawer <details data-keep="log">): el boton Cerrar y la
  // tecla Escape lo cierran; la apertura pedida por el usuario se anima
  // (clase is-anim), la restaurada tras un swap no.
  function logDrawer() {
    var b = document.getElementById('board');
    return b ? b.querySelector('details[data-keep="log"]') : null;
  }

  function closeLog(focus) {
    var d = logDrawer();
    if (!d || !d.open) {
      return false;
    }
    d.open = false;
    saved.log = false;
    if (focus) {
      var s = d.querySelector('summary');
      if (s) {
        s.focus();
      }
    }
    return true;
  }

  document.addEventListener('click', function (ev) {
    var t = ev.target;
    if (!t || !t.closest) {
      return;
    }
    if (t.closest('[data-close="log"]')) {
      closeLog(true);
      return;
    }
    var sum = t.closest('details[data-keep="log"] > summary');
    if (sum) {
      sum.parentNode.classList.toggle('is-anim', !sum.parentNode.open);
    }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape' && closeLog(true)) {
      ev.preventDefault();
    }
  });

  function restoreLog(root) {
    var log = root && root.querySelector ? root.querySelector('[data-keep="log"]') : null;
    if (log && saved.log && !log.open) {
      log.open = true;
    }
  }

  // Recordar scroll de la mano y si el historial estaba abierto.
  document.addEventListener('scroll', function (ev) {
    var el = ev.target;
    if (el && el.getAttribute && el.getAttribute('data-keep') === 'hand') {
      saved.hand = el.scrollLeft;
    }
  }, true);
  document.addEventListener('toggle', function (ev) {
    var el = ev.target;
    if (el && el.getAttribute && el.getAttribute('data-keep') === 'log') {
      saved.log = el.open;
    }
  }, true);

  // Reloj de partida. El servidor es la unica fuente de verdad: cada board
  // trae el restante (data-remaining-ms) al instante data-server-now y hasta
  // cuando esta congelado (data-paused-until, unix ms). Aqui solo se
  // interpola entre actualizaciones, corrigiendo el desfase de relojes:
  //   ahoraServidor = Date.now() - skew
  //   restante = remaining - max(0, ahoraServidor - max(serverNow, pausedUntil))
  // Mientras ahoraServidor < pausedUntil queda congelado (clase is-paused).
  // En 0 muestra 00:00 y espera: el fin lo decide el servidor.
  var clock = { el: null, rem: 0, pause: 0, now: 0, skew: 0, stop: false };

  function num(el, name) {
    var v = Number(el.getAttribute(name));
    return isFinite(v) ? v : 0;
  }

  function mmss(ms) {
    var sec = Math.ceil(Math.max(0, ms) / 1000);
    var m = Math.floor(sec / 60);
    var s = sec % 60;
    return (m < 10 ? '0' : '') + m + ':' + (s < 10 ? '0' : '') + s;
  }

  function readClock() {
    var el = document.querySelector('#board .clock[data-remaining-ms]') ||
      document.querySelector('.clock[data-remaining-ms]');
    if (!el) {
      clock.el = null;
      return;
    }
    clock.el = el;
    clock.rem = num(el, 'data-remaining-ms');
    clock.pause = num(el, 'data-paused-until');
    clock.now = num(el, 'data-server-now');
    clock.skew = clock.now > 0 ? Date.now() - clock.now : 0;
    // Partida terminada: se muestra lo que mando el servidor, sin descontar.
    clock.stop = !!el.closest('[data-end], [data-phase="finished"]');
    tickClock();
  }

  function setClass(el, name, on) {
    if (el.classList.contains(name) !== on) {
      el.classList.toggle(name, on);
    }
  }

  function tickClock() {
    var el = clock.el;
    if (!el || clock.stop) {
      return;
    }
    if (!el.isConnected) {
      clock.el = null;
      return;
    }
    var sNow = Date.now() - clock.skew;
    var paused = sNow < clock.pause;
    var left = clock.rem - Math.max(0, sNow - Math.max(clock.now, clock.pause));
    if (left < 0) {
      left = 0;
    }
    var text = mmss(left);
    if (el.textContent !== text) {
      el.textContent = text;
    }
    setClass(el, 'is-paused', paused);
    setClass(el, 'is-low', left <= 60000);
  }

  // Un solo intervalo global para toda la vida de la pagina.
  setInterval(tickClock, 250);

  // Mano en filas (celular): si las cartas no caben en una fila sin
  // taparse de mas, se reparten en varias filas parejas que se solapan
  // (cada carta deja ver su esquina con el numero). Asi nunca hay que
  // desplazar la mano de costado. En PC sigue el abanico de una fila.
  var HAND_MQ = window.matchMedia ? window.matchMedia('(max-width: 899px), (max-height: 520px) and (orientation: landscape)') : null;
  var HAND_STEP = 0.44; // parte minima visible de cada carta en su fila (de su ancho)
  function layoutHand(root) {
    var hand = (root && root.querySelector) ? root.querySelector('.hand[data-keep="hand"]') : null;
    if (!hand) {
      return;
    }
    var cards = hand.querySelectorAll('.card');
    var n = cards.length;
    var reset = function () {
      if (hand.classList.contains('is-rows')) {
        hand.classList.remove('is-rows');
        hand.style.gridTemplateColumns = '';
        hand.style.gridTemplateRows = '';
        hand.style.removeProperty('--rows');
        hand.style.removeProperty('--cw');
      }
    };
    if (!HAND_MQ || !HAND_MQ.matches || n < 2) {
      reset();
      return;
    }
    var cs = getComputedStyle(hand);
    var w = hand.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
    var cw = cards[0].offsetWidth;
    if (!w || !cw) {
      return;
    }
    if ((n - 1) * 34 + cw <= w) {
      reset(); // cabe en una fila (como antes)
      return;
    }
    var ch = cards[0].offsetHeight || cw * 1.45;
    // La mano no pasa de ~31% de la pantalla: con muchas filas las cartas
    // se achican (nunca menos de 46 px de ancho) y entran mas por fila.
    var maxH = window.innerHeight * 0.31;
    var k = 1, per, rows, rstep;
    for (var tries = 0; tries < 4; tries++) {
      var cwk = cw * k, chk = ch * k;
      per = Math.max(2, Math.floor((w - cwk) / Math.max(20, cwk * HAND_STEP)) + 1);
      rows = Math.ceil(n / per);
      rstep = Math.round(chk * (rows > 2 ? 0.4 : 0.46));
      var need = chk + (rows - 1) * rstep;
      if (need <= maxH || cwk <= 46) {
        break;
      }
      k = Math.max(46 / cw, k * Math.max(0.8, maxH / need));
    }
    cw = Math.round(cw * k);
    ch = Math.round(ch * k);
    per = Math.ceil(n / rows); // filas parejas
    var step = Math.min(cw * 0.8, (w - cw) / Math.max(1, per - 1));
    if (k < 1) {
      hand.style.setProperty('--cw', cw + 'px');
    } else {
      hand.style.removeProperty('--cw');
    }
    hand.classList.add('is-rows');
    hand.style.setProperty('--rows', rows);
    hand.style.gridTemplateColumns = 'repeat(' + (per - 1) + ', ' + step.toFixed(2) + 'px) ' + cw + 'px';
    hand.style.gridTemplateRows = 'repeat(' + (rows - 1) + ', ' + rstep + 'px) ' + ch + 'px';
  }
  var handTimer = 0;
  window.addEventListener('resize', function () {
    clearTimeout(handTimer);
    handTimer = setTimeout(function () { layoutHand(document); }, 120);
  });

  // Tras cada swap (respuesta de accion o evento SSE) restaurar el estado.
  document.addEventListener('htmx:load', function (ev) {
    readClock();
    var root = ev.target;
    if (!root || !root.querySelector) {
      return;
    }
    layoutHand(root);
    var hand = root.querySelector('[data-keep="hand"]');
    if (hand) {
      hand.scrollLeft = saved.hand;
    }
    restoreLog(root);
  });

  // Reaplicar el historial abierto apenas se reemplaza #board (antes del
  // primer pintado; htmx:load llega recien al asentar). La mano se arma
  // aca tambien, antes de que anim.js mida donde caen las cartas.
  document.addEventListener('htmx:afterSwap', function (ev) {
    var t = (ev.detail && ev.detail.target) || ev.target;
    if (t && t.id === 'board') {
      layoutHand(t);
      restoreLog(t);
    }
  });
  layoutHand(document);

  readClock();
})();
