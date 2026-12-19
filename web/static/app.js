// Avalancha - mejoras progresivas del cliente (archivo externo, compatible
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
      navigator.share({ title: 'Avalancha', text: 'Juega conmigo a Avalancha', url: url }).catch(function () {});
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

  // Tras cada swap (respuesta de accion o evento SSE) restaurar el estado.
  document.addEventListener('htmx:load', function (ev) {
    readClock();
    var root = ev.target;
    if (!root || !root.querySelector) {
      return;
    }
    var hand = root.querySelector('[data-keep="hand"]');
    if (hand) {
      hand.scrollLeft = saved.hand;
    }
    restoreLog(root);
  });

  // Reaplicar el historial abierto apenas se reemplaza #board (antes del
  // primer pintado; htmx:load llega recien al asentar).
  document.addEventListener('htmx:afterSwap', function (ev) {
    var t = (ev.detail && ev.detail.target) || ev.target;
    if (t && t.id === 'board') {
      restoreLog(t);
    }
  });

  readClock();
})();
