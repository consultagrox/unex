// Sensacion de juego (inspirada en el "juice" de los juegos de cartas
// modernos; todo propio):
//  - Cartas vivas: la mano flota sola (CSS) y cada carta se inclina en 3D
//    hacia el raton al pasar por encima; el brillo de los comodines sigue al
//    raton (--mx/--my).
//  - Humor del remolino: el fondo vira al color activo y se agita con el
//    acumulado (window.avalanchaFx.mood).
//  - Acumulado que arde: el "+N" cuenta hacia arriba paso a paso y, cuanto
//    mayor, mas tiembla y mas fuego echa (data-heat 1..4).
//  - Texto que ondula: los avisos entran letra a letra y se mecen.
// Con movimiento reducido no se inclina ni se cuenta (solo color y valor).
(function () {
  var mq = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;
  var fine = window.matchMedia ? window.matchMedia('(hover: hover) and (pointer: fine)') : null;

  function still() {
    return !!(mq && mq.matches);
  }

  // ---------- Cartas vivas: inclinacion 3D ----------
  var tiltEl = null;
  var tiltRaf = 0;
  var tiltPos = null;

  function untilt() {
    if (tiltEl) {
      tiltEl.classList.remove('is-tilt');
      tiltEl.style.removeProperty('--rx');
      tiltEl.style.removeProperty('--ry');
      tiltEl.style.removeProperty('--mx');
      tiltEl.style.removeProperty('--my');
      tiltEl = null;
    }
  }

  function applyTilt() {
    tiltRaf = 0;
    if (!tiltPos) {
      return;
    }
    var el = tiltPos.el;
    if (el !== tiltEl) {
      untilt();
      tiltEl = el;
      el.classList.add('is-tilt');
    }
    var r = el.getBoundingClientRect();
    var px = Math.min(1, Math.max(0, (tiltPos.x - r.left) / r.width));
    var py = Math.min(1, Math.max(0, (tiltPos.y - r.top) / r.height));
    el.style.setProperty('--ry', ((px - 0.5) * 22).toFixed(2) + 'deg');
    el.style.setProperty('--rx', ((0.5 - py) * 18).toFixed(2) + 'deg');
    el.style.setProperty('--mx', (px * 100).toFixed(1) + '%');
    el.style.setProperty('--my', (py * 100).toFixed(1) + '%');
  }

  document.addEventListener('pointermove', function (ev) {
    if (ev.pointerType === 'touch' || still() || (fine && !fine.matches)) {
      return;
    }
    var el = ev.target.closest ? ev.target.closest('#board .hand .card, #board .card-top') : null;
    if (!el) {
      tiltPos = null;
      untilt();
      return;
    }
    tiltPos = { el: el, x: ev.clientX, y: ev.clientY };
    if (!tiltRaf) {
      tiltRaf = requestAnimationFrame(applyTilt);
    }
  }, { passive: true });
  document.addEventListener('pointerleave', function () {
    tiltPos = null;
    untilt();
  });

  // ---------- Humor del remolino ----------
  var COLORS = { red: 1, blue: 1, green: 1, yellow: 1 };

  function mood() {
    var fx = window.avalanchaFx;
    if (!fx || !fx.mood) {
      return;
    }
    var b = document.getElementById('board');
    var table = b && b.querySelector('.table');
    if (!table || table.getAttribute('data-phase') === 'finished') {
      fx.mood('', 0);
      return;
    }
    var felt = table.querySelector('.felt');
    var m = felt && /\bcur-(\w+)/.exec(felt.className);
    var color = m && COLORS[m[1]] ? m[1] : '';
    fx.mood(color, Math.min(1, stackValue(b) / 20));
  }

  // ---------- Acumulado que arde ----------
  var stack = { n: 0, version: '' };
  var countTimer = 0;

  function stackValue(b) {
    var el = b && b.querySelector('.stack-n');
    var n = el ? parseInt(el.textContent.replace(/[^0-9]/g, ''), 10) : 0;
    return isFinite(n) ? n : 0;
  }

  function heatLevel(n) {
    return n >= 20 ? 4 : n >= 12 ? 3 : n >= 6 ? 2 : n > 0 ? 1 : 0;
  }

  function setHeat(box, n) {
    var h = heatLevel(n);
    if (h) {
      box.setAttribute('data-heat', String(h));
    } else {
      box.removeAttribute('data-heat');
    }
  }

  function burstAt(el, h) {
    var fx = window.avalanchaFx;
    if (!fx || !el.isConnected) {
      return;
    }
    var r = el.getBoundingClientRect();
    fx.land(r.left + r.width / 2, r.top + r.height / 2, 0, 0.25 + h * 0.18);
  }

  function stackUpdate(b) {
    clearInterval(countTimer);
    var box = b.querySelector('.ind-stack');
    var to = stackValue(b);
    var from = stack.n;
    stack.n = to;
    if (!box) {
      return;
    }
    var num = box.querySelector('.stack-n');
    if (!num || still() || to <= from || from <= 0) {
      setHeat(box, to);
      if (num && to > from && !still()) {
        num.classList.remove('is-pop');
        void num.offsetWidth;
        num.classList.add('is-pop');
        if (heatLevel(to) >= 3) {
          burstAt(num, heatLevel(to));
        }
      }
      return;
    }
    // Cuenta paso a paso desde el valor anterior: un golpe por paso, mas
    // agudo y caliente a medida que sube.
    var steps = to - from;
    var by = steps > 12 ? 2 : 1;
    var cur = from;
    setHeat(box, cur);
    num.textContent = '+' + cur;
    var snd = window.avalanchaSonido;
    var k = 0;
    countTimer = setInterval(function () {
      if (!num.isConnected) {
        clearInterval(countTimer);
        return;
      }
      cur = Math.min(to, cur + by);
      k++;
      num.textContent = '+' + cur;
      setHeat(box, cur);
      num.classList.remove('is-pop');
      void num.offsetWidth;
      num.classList.add('is-pop');
      if (snd && snd.play) {
        snd.play('ficha', { rate: Math.min(2, 0.9 + k * 0.07), gain: 0.55 });
      }
      if (cur >= to) {
        clearInterval(countTimer);
        if (heatLevel(to) >= 2) {
          burstAt(num, heatLevel(to));
        }
      }
    }, Math.max(45, Math.min(110, 700 / Math.ceil(steps / by))));
  }

  // ---------- Texto que ondula ----------
  // Parte el texto en palabras (no se cortan) y letras con su indice --k
  // para la entrada escalonada y el vaiven. El texto completo queda en
  // aria-label (los lectores no deletrean).
  function wave(el, text, fresh) {
    if (!el || el.hasAttribute('data-wave')) {
      return;
    }
    text = text == null ? el.textContent : text;
    el.setAttribute('data-wave', fresh ? 'in' : '');
    el.setAttribute('aria-label', text);
    el.textContent = '';
    var k = 0;
    text.split(/(\s+)/).forEach(function (part) {
      if (!part) {
        return;
      }
      if (/^\s+$/.test(part)) {
        el.appendChild(document.createTextNode(' '));
        return;
      }
      var w = document.createElement('span');
      w.className = 'wv-w';
      w.setAttribute('aria-hidden', 'true');
      for (var i = 0; i < part.length; i++) {
        var ch = document.createElement('span');
        ch.className = 'wv';
        ch.style.setProperty('--k', String(k++));
        ch.textContent = part.charAt(i);
        w.appendChild(ch);
      }
      el.appendChild(w);
    });
  }
  window.avalanchaWave = wave;

  function waveNotice(b) {
    var n = b.querySelector('.notice[data-notice]');
    var t = n && n.querySelector('.notice-text');
    if (t && !still()) {
      wave(t, null, !n.classList.contains('is-seen'));
    }
  }

  // ---------- Ciclo de vida ----------
  function onBoard() {
    var b = document.getElementById('board');
    if (!b) {
      stack.n = 0;
      mood();
      return;
    }
    untilt();
    var table = b.querySelector('.table');
    var v = table ? table.getAttribute('data-version') : '';
    // Partida nueva (revancha) o sala de espera: el acumulado empieza de 0.
    if (!table || table.getAttribute('data-phase') === 'finished' || Number(v) < Number(stack.version || 0)) {
      stack.n = 0;
    }
    stack.version = v;
    if (table) {
      stackUpdate(b);
      waveNotice(b);
    }
    mood();
  }

  document.addEventListener('htmx:afterSwap', function (ev) {
    var id = ev.target && ev.target.id;
    if (id === 'app') {
      stack = { n: 0, version: '' };
    }
    if (id === 'board' || id === 'app') {
      onBoard();
    }
  });
  document.addEventListener('htmx:historyRestore', function () {
    stack = { n: 0, version: '' };
    onBoard();
  });

  // Estado inicial: sin contar (el acumulado ya estaba), solo calor y humor.
  (function init() {
    var b = document.getElementById('board');
    stack.n = stackValue(b);
    var table = b && b.querySelector('.table');
    stack.version = table ? table.getAttribute('data-version') : '';
    var box = b && b.querySelector('.ind-stack');
    if (box) {
      setHeat(box, stack.n);
    }
    if (b && table && !still()) {
      waveNotice(b);
    }
    mood();
  })();
})();
