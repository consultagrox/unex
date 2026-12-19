'use strict';
// Ruleta de color: despues de la animacion del robo se abre una ventana con
// las cartas en el orden en que salieron del mazo, numeradas, y la ultima
// (la que trajo el color, o la que llego al limite) marcada. La victima ve
// las caras; los demas, dorsos. El servidor manda los datos (#reveal-data)
// unos segundos despues de cada ruleta; la ventana se abre una sola vez por
// ruleta (tambien al recargar: queda anotada en sessionStorage) y se cierra
// sola, con "Entendido" o con Escape. No tapa nada: solo la caja recibe clics.
(() => {
  const KEY = 'unox-ruleta';
  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
  let shown = {};
  try { shown = JSON.parse(sessionStorage.getItem(KEY) || '{}') || {}; } catch (e) { shown = {}; }
  let open = null, timer = 0;

  function remember(key) {
    shown[key] = Date.now();
    const keys = Object.keys(shown).sort((a, b) => shown[b] - shown[a]);
    keys.slice(30).forEach(k => delete shown[k]);
    try { sessionStorage.setItem(KEY, JSON.stringify(shown)); } catch (e) { /* modo privado */ }
  }

  function close() {
    if (!open) return;
    const el = open;
    open = null;
    clearTimeout(timer);
    el.classList.remove('is-on');
    setTimeout(() => el.remove(), reduce ? 0 : 260);
  }

  function show(d) {
    close();
    const wrap = document.createElement('div');
    wrap.className = 'reveal';
    wrap.innerHTML = d.innerHTML.replace('id="rv-title"', 'id="rv-title-open"').replace('aria-labelledby="rv-title"', 'aria-labelledby="rv-title-open"');
    wrap.querySelectorAll('.rv-item').forEach((li, i) => li.style.setProperty('--i', i));
    document.body.appendChild(wrap);
    open = wrap;
    requestAnimationFrame(() => wrap.classList.add('is-on'));
    const n = parseInt(d.dataset.count, 10) || 1;
    timer = setTimeout(close, Math.min(15000, 5500 + n * 350));
  }

  function check() {
    const d = document.querySelector('#board #reveal-data');
    if (!d) return;
    const table = document.querySelector('#board .table');
    const key = (table ? table.dataset.game : '') + ':' + d.dataset.key;
    if (shown[key]) return;
    remember(key);
    // Espera a que termine el robo animado (la pausa del servidor) y a que
    // aterrice la ultima carta.
    const wait = reduce ? 0 : Math.max(0, parseInt(d.dataset.wait, 10) || 0) + 800;
    setTimeout(() => {
      const cur = document.querySelector('#board #reveal-data');
      show(cur && cur.dataset.key === d.dataset.key ? cur : d);
    }, wait);
  }

  document.addEventListener('click', e => {
    if (e.target.closest && e.target.closest('[data-reveal-close]')) close();
  });
  document.addEventListener('keydown', e => { if (e.key === 'Escape') close(); });
  // #board cambia por clics (htmx) y por SSE: se mira despues de cada cambio.
  let pending = false;
  const board = document.getElementById('board');
  if (board) new MutationObserver(() => { if (!pending) { pending = true; queueMicrotask(() => { pending = false; check(); }); } }).observe(board, { childList: true });
  check();
})();
