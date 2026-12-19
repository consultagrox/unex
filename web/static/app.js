// Avalancha - mejoras progresivas del cliente (archivo externo, compatible
// con la CSP script-src 'self'). No contiene reglas del juego: solo
// atajos de teclado, copiar enlace, abrir/cerrar el historial, conservar el
// estado visual (scroll de la mano, historial abierto) entre los reemplazos
// de #board por htmx/SSE, interpolar la cuenta regresiva del reloj y mostrar
// la ayuda de cada carta (los textos vienen del servidor) y bloquear la
// mesa mientras se reparte un robo multiple.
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
    if (!board) {
      return;
    }
    var scope = board.querySelector('.modal') || board;
    var btn = scope.querySelector('[data-key="' + key + '"]');
    if (btn && !btn.disabled) {
      ev.preventDefault();
      btn.click();
    }
  });

  // Copiar el enlace de invitacion.
  document.addEventListener('click', function (ev) {
    var btn = ev.target.closest ? ev.target.closest('[data-copy]') : null;
    if (!btn) {
      return;
    }
    var url = location.origin + btn.getAttribute('data-copy');
    var done = function () {
      btn.textContent = 'Copiado';
      setTimeout(function () { btn.textContent = 'Copiar enlace'; }, 1800);
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(url).then(done, function () {});
    }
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
      handEdges(el);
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

  // Limite por turno: cuenta atras en la linea de turno (data-turn-* del
  // servidor). El servidor aplica el vencimiento; esto solo lo muestra.
  var turnT = { el: null, deadline: 0, limit: 0, skew: 0 };

  function readTurn() {
    var el = document.querySelector('#board .turn-timer[data-turn-deadline]');
    turnT.el = el;
    if (!el) {
      return;
    }
    turnT.deadline = num(el, 'data-turn-deadline');
    turnT.limit = num(el, 'data-turn-limit');
    var now = num(el, 'data-server-now');
    turnT.skew = now > 0 ? Date.now() - now : 0;
    tickTurn();
  }

  function tickTurn() {
    var el = turnT.el;
    if (!el) {
      return;
    }
    if (!el.isConnected) {
      turnT.el = null;
      return;
    }
    var left = Math.max(0, turnT.deadline - (Date.now() - turnT.skew));
    var secs = el.querySelector('.turn-secs');
    var text = Math.ceil(left / 1000) + ' s';
    if (secs && secs.textContent !== text) {
      secs.textContent = text;
    }
    var frac = turnT.limit > 0 ? Math.min(1, left / turnT.limit) : 0;
    el.style.setProperty('--turn-frac', frac.toFixed(3));
    setClass(el, 'is-low', left <= 10000);
  }

  // Reparto en curso: mientras el servidor anima un robo multiple
  // (data-paused-until de #anim-meta) nadie puede actuar; el servidor lo
  // rechaza igual, aqui solo se evita el intento. Los botones siguen
  // enfocables (aria-disabled) y el clic se descarta antes de llegar a htmx.
  var deal = { until: 0, skew: 0, on: false };

  function readDeal() {
    var m = document.querySelector('#board #anim-meta');
    deal.until = m ? num(m, 'data-paused-until') : 0;
    var now = m ? num(m, 'data-server-now') : 0;
    deal.skew = now > 0 ? Date.now() - now : 0;
    tickDeal(true);
  }

  function tickDeal(force) {
    var b = document.getElementById('board');
    var on = !!b && deal.until > 0 && Date.now() - deal.skew < deal.until;
    if (!b || (on === deal.on && !force)) {
      return;
    }
    deal.on = on;
    setClass(b, 'is-dealing', on);
    // Solo se tocan (y luego se restauran) los botones que el servidor no
    // marco ya como no disponibles.
    b.querySelectorAll('button[hx-post]').forEach(function (btn) {
      if (on && !btn.hasAttribute('aria-disabled')) {
        btn.setAttribute('aria-disabled', 'true');
        btn.setAttribute('data-deal-lock', '');
      } else if (!on && btn.hasAttribute('data-deal-lock')) {
        btn.removeAttribute('aria-disabled');
        btn.removeAttribute('data-deal-lock');
      }
    });
  }

  document.addEventListener('click', function (ev) {
    if (!deal.on) {
      return;
    }
    var btn = ev.target.closest ? ev.target.closest('#board button[hx-post]') : null;
    if (btn) {
      ev.preventDefault();
      ev.stopImmediatePropagation();
    }
  }, true);

  // Cuenta atras de la votacion de revancha (data-rematch-left en ms, desde
  // que llego el tablero). Al llegar a 0 el servidor arranca la partida.
  var rematchEnd = 0;

  function readRematch() {
    var el = document.querySelector('#board [data-rematch-left]');
    rematchEnd = el ? Date.now() + num(el, 'data-rematch-left') : 0;
    tickRematch();
  }

  function tickRematch() {
    var el = rematchEnd ? document.querySelector('#board .rematch-secs') : null;
    if (el) {
      var s = Math.max(0, Math.ceil((rematchEnd - Date.now()) / 1000));
      el.textContent = s + ' s';
      setClass(el, 'is-low', s <= 3);
    }
  }

  // Un solo intervalo global para toda la vida de la pagina.
  setInterval(function () {
    tickClock();
    tickTurn();
    tickDeal(false);
    tickRematch();
  }, 250);

  // Ayuda de cartas: un unico tooltip con lo que hace la carta y si se puede
  // jugar (textos del servidor en data-tip-*). Raton: al pasar por encima
  // tras una breve espera. Teclado: al enfocar. Tactil: mantener pulsada la
  // carta; al soltar se oculta y ese toque no juega la carta.
  var TIP_DELAY = 260;
  var PRESS_MS = 430;
  var tip = { el: null, key: '', timer: 0, press: 0, sx: 0, sy: 0, mx: -1, my: -1, quiet: 0, suppress: false };

  function tipTarget(t) {
    return t && t.closest ? t.closest('[data-tip-title]') : null;
  }

  function tipKey(el) {
    return el.id === 'discard-top' ? 'top' : el.getAttribute('data-card') || '';
  }

  function tipEl() {
    if (!tip.el) {
      var el = document.createElement('div');
      el.className = 'card-tip';
      el.setAttribute('aria-hidden', 'true'); // los lectores usan aria-describedby
      el.innerHTML = '<strong class="tip-title"></strong><span class="tip-body"></span><span class="tip-hint"></span>';
      document.body.appendChild(el);
      tip.el = el;
    }
    return tip.el;
  }

  function showTip(card) {
    clearTimeout(tip.timer);
    var body = card.getAttribute('data-tip') || '';
    var hint = card.getAttribute('data-tip-hint') || '';
    if (!body && !hint) {
      hideTip();
      return;
    }
    var el = tipEl();
    el.children[0].textContent = card.getAttribute('data-tip-title') || '';
    el.children[1].textContent = body;
    el.children[2].textContent = hint;
    setClass(el, 'is-ok', card.hasAttribute('data-tip-ok'));
    setClass(el, 'is-plain', card.id === 'discard-top');
    var r = card.getBoundingClientRect();
    var w = el.offsetWidth;
    var h = el.offsetHeight;
    var vw = document.documentElement.clientWidth;
    var cx = r.left + r.width / 2;
    var left = Math.min(Math.max(8, cx - w / 2), vw - w - 8);
    var top = r.top - h - 12;
    var below = top < 8;
    if (below) {
      top = r.bottom + 12;
    }
    el.style.left = Math.round(left) + 'px';
    el.style.top = Math.round(top) + 'px';
    el.style.setProperty('--ax', Math.round(Math.min(Math.max(14, cx - left), w - 14)) + 'px');
    setClass(el, 'is-below', below);
    setClass(el, 'is-on', true);
    tip.key = tipKey(card);
  }

  function hideTip() {
    clearTimeout(tip.timer);
    tip.key = '';
    if (tip.el) {
      setClass(tip.el, 'is-on', false);
    }
  }

  document.addEventListener('pointerover', function (ev) {
    if (ev.pointerType === 'touch') {
      return;
    }
    var card = tipTarget(ev.target);
    if (!card) {
      return;
    }
    clearTimeout(tip.timer);
    if (tip.key) {
      showTip(card); // ya habia uno abierto: pasar de carta en carta sin espera
      return;
    }
    tip.timer = setTimeout(function () {
      if (card.isConnected && card.matches(':hover')) {
        showTip(card);
      }
    }, TIP_DELAY);
  });

  document.addEventListener('pointerout', function (ev) {
    if (ev.pointerType === 'touch') {
      return;
    }
    var from = tipTarget(ev.target);
    if (from && tipTarget(ev.relatedTarget) !== from) {
      hideTip();
    }
  });

  document.addEventListener('focusin', function (ev) {
    var card = tipTarget(ev.target);
    if (card && card.matches(':focus-visible')) {
      showTip(card);
    }
  });

  document.addEventListener('focusout', function (ev) {
    if (tipTarget(ev.target)) {
      hideTip();
    }
  });

  document.addEventListener('pointerdown', function (ev) {
    if (ev.pointerType !== 'touch') {
      return;
    }
    var card = tipTarget(ev.target);
    clearTimeout(tip.press);
    if (!card) {
      hideTip();
      return;
    }
    tip.sx = ev.clientX;
    tip.sy = ev.clientY;
    tip.press = setTimeout(function () {
      if (card.isConnected) {
        showTip(card);
        tip.suppress = true;
      }
    }, PRESS_MS);
  });

  document.addEventListener('pointermove', function (ev) {
    if (ev.pointerType !== 'touch') {
      tip.mx = ev.clientX;
      tip.my = ev.clientY;
      return;
    }
    if ( Math.abs(ev.clientX - tip.sx) + Math.abs(ev.clientY - tip.sy) > 10) {
      clearTimeout(tip.press); // es un deslizamiento de la mano, no una pulsacion
    }
  });

  function endPress(ev) {
    if (ev.pointerType !== 'touch') {
      return;
    }
    clearTimeout(tip.press);
    if (tip.suppress) {
      hideTip();
    }
  }
  document.addEventListener('pointerup', endPress);
  document.addEventListener('pointercancel', function (ev) {
    endPress(ev);
    tip.suppress = false;
  });

  // La pulsacion larga solo muestra la ayuda: el click que sigue no juega.
  // Tocar una carta que no se puede jugar muestra por que, unos segundos.
  document.addEventListener('click', function (ev) {
    if (tip.suppress) {
      tip.suppress = false;
      ev.preventDefault();
      ev.stopPropagation();
      return;
    }
    var card = tipTarget(ev.target);
    if (card && card.getAttribute('aria-disabled') === 'true') {
      showTip(card);
      tip.timer = setTimeout(hideTip, 2600);
    }
  }, true);

  document.addEventListener('contextmenu', function (ev) {
    if (tipTarget(ev.target)) {
      ev.preventDefault();
    }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') {
      hideTip();
    }
  });

  document.addEventListener('scroll', function () {
    // El scroll restaurado de la mano tras un swap no cierra la ayuda.
    if (tip.key && Date.now() > tip.quiet) {
      hideTip();
    }
  }, true);

  // Tras un reemplazo de #board la carta es otro nodo: reabrir la ayuda sobre
  // la misma carta si sigue bajo el puntero, con foco o pulsada.
  function restoreTip(root) {
    if (!tip.key || !root.querySelector) {
      return;
    }
    var key = tip.key;
    var card = key === 'top' ? root.querySelector('#discard-top') :
      root.querySelector('[data-card="' + key + '"]');
    var under = tip.mx >= 0 ? document.elementFromPoint(tip.mx, tip.my) : null;
    var hovered = card && (card.matches(':hover') || card.contains(under));
    if (card && (hovered || card.matches(':focus-visible') || tip.suppress)) {
      showTip(card);
    } else {
      hideTip();
    }
  }

  // Mano mas ancha que la pantalla (movil): al empezar el turno, si ninguna
  // carta jugable se ve entera, desplazar hasta la primera. Solo al empezar
  // el turno, para no pelear con el scroll del jugador durante su turno.
  var wasTurn = false;

  function showPlayable(hand) {
    var turn = hand.classList.contains('is-turn');
    var starts = turn && !wasTurn;
    wasTurn = turn;
    if (!starts || hand.scrollWidth <= hand.clientWidth) {
      return;
    }
    var box = hand.getBoundingClientRect();
    var cards = hand.querySelectorAll('.card.playable');
    for (var i = 0; i < cards.length; i++) {
      var r = cards[i].getBoundingClientRect();
      if (r.left >= box.left && r.right <= box.right) {
        return;
      }
    }
    if (cards.length) {
      hand.scrollLeft += cards[0].getBoundingClientRect().left - box.left - 12;
      saved.hand = hand.scrollLeft;
    }
  }

  // Difuminado en el borde de la mano cuando hay cartas fuera de la vista.
  function handEdges(hand) {
    var max = hand.scrollWidth - hand.clientWidth;
    hand.classList.toggle('more-left', max > 1 && hand.scrollLeft > 1);
    hand.classList.toggle('more-right', max > 1 && hand.scrollLeft < max - 1);
  }

  // Tras cada swap (respuesta de accion o evento SSE) restaurar el estado.
  document.addEventListener('htmx:load', function (ev) {
    readClock();
    readTurn();
    readDeal();
    readRematch();
    var root = ev.target;
    if (!root || !root.querySelector) {
      return;
    }
    var hand = root.querySelector('[data-keep="hand"]');
    if (hand) {
      hand.scrollLeft = saved.hand;
      showPlayable(hand);
      handEdges(hand);
    }
    restoreLog(root);
    tip.quiet = Date.now() + 200;
    restoreTip(root);
  });

  // Conservar el foco del teclado entre reemplazos de #board: sin esto cada
  // jugada de un rival (SSE) devolveria el foco al inicio de la pagina.
  var focusSel = '';
  var focusIdx = -1; // posicion en la mano, por si la carta enfocada se jugo

  function focusSelector(el) {
    if (el.getAttribute('data-card')) {
      return '[data-card="' + el.getAttribute('data-card') + '"]';
    }
    if (el.id) {
      return '#' + el.id;
    }
    if (el.getAttribute('data-key')) {
      return '[data-key="' + el.getAttribute('data-key') + '"]';
    }
    return el.matches('.log-toggle') ? '.log-toggle' : '';
  }

  // Se anota en cada focusin (los swaps por SSE no pasan por beforeSwap).
  document.addEventListener('focusin', function (ev) {
    var t = ev.target;
    var board = document.getElementById('board');
    focusSel = board && t && t.closest && board.contains(t) && !t.closest('.modal') ? focusSelector(t) : '';
    focusIdx = focusSel && t.parentNode && t.parentNode.matches('[data-keep="hand"]') ?
      Array.prototype.indexOf.call(t.parentNode.querySelectorAll('[data-card]'), t) : -1;
  });

  // Aviso de evento (v5): cada redibujado trae el mismo aviso mientras dure.
  // Solo el primero anima la entrada y el pulso del asiento, y solo ese se
  // anuncia al lector de pantalla (#notice-live, fuera de #board).
  var lastNotice = '';

  function markNotice(root) {
    var n = root.querySelector('[data-notice]');
    if (!n) {
      return;
    }
    var id = n.getAttribute('data-notice') + ':' + n.getAttribute('data-notice-kind');
    if (id === lastNotice) {
      n.classList.add('is-seen');
      root.querySelectorAll('.is-hit').forEach(function (el) {
        el.classList.add('is-seen');
      });
      return;
    }
    lastNotice = id;
    var live = document.getElementById('notice-live');
    var text = n.querySelector('.notice-text');
    if (live && text) {
      live.textContent = '';
      // En el siguiente cuadro, para que el lector note el cambio.
      requestAnimationFrame(function () {
        live.textContent = text.textContent;
      });
    }
  }

  // Reaplicar el historial abierto, el aviso y el foco apenas se reemplaza
  // #board (antes del primer pintado; htmx:load llega recien al asentar).
  document.addEventListener('htmx:afterSwap', function (ev) {
    var t = (ev.detail && ev.detail.target) || ev.target;
    if (t && t.id === 'board') {
      restoreLog(t);
      markNotice(t);
      var lost = !document.activeElement || document.activeElement === document.body;
      var el = lost && focusSel && !t.querySelector('.modal') ? t.querySelector(focusSel) : null;
      if (lost && !el && focusIdx >= 0 && !t.querySelector('.modal')) {
        var cards = t.querySelectorAll('[data-keep="hand"] [data-card]');
        el = cards[Math.min(focusIdx, cards.length - 1)] || t.querySelector('[data-key="d"]');
      }
      if (el) {
        el.focus({ preventScroll: true });
      }
    }
  });

  readClock();
  readTurn();
  readDeal();
  readRematch();
  var board0 = document.getElementById('board');
  if (board0) {
    markNotice(board0);
  }
})();
