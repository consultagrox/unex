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
  const RESULT_MS = 3000;
  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
  let shown = {};
  try { shown = JSON.parse(sessionStorage.getItem(KEY) || '{}') || {}; } catch (e) { shown = {}; }
  let open = null, timer = 0, queued = 0, game = null;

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
    requestAnimationFrame(() => {
      if (open !== wrap) return;
      wrap.classList.add('is-on');
      timer = setTimeout(close, RESULT_MS);
    });
  }

  function check() {
    const table = document.querySelector('#board .table');
    const nextGame = table ? table.dataset.game : null;
    if (game !== nextGame) {
      game = nextGame;
      clearTimeout(queued);
      close();
      document.getElementById('roulette-history-dialog')?.close();
    }
    const d = document.querySelector('#board #reveal-data');
    if (!d) return;
    const key = game + ':' + d.dataset.key;
    if (shown[key]) return;
    remember(key);
    // Espera a que termine el robo animado (la pausa del servidor) y a que
    // aterrice la ultima carta.
    const wait = reduce ? 0 : Math.max(0, parseInt(d.dataset.wait, 10) || 0) + 800;
    clearTimeout(queued);
    queued = setTimeout(() => {
      const cur = document.querySelector('#board #reveal-data');
      show(cur && cur.dataset.key === d.dataset.key ? cur : d);
    }, wait);
  }

  document.addEventListener('click', e => {
    if (!e.target.closest) return;
    if (e.target.closest('[data-reveal-close]')) close();
    const source = e.target.closest('[data-roulette-history]');
    if (source && !document.getElementById('roulette-history-dialog')) {
      close();
      const dlg = document.createElement('dialog');
      dlg.id = 'roulette-history-dialog';
      dlg.className = 'dlg';
      dlg.setAttribute('aria-labelledby', 'roulette-history-title');
      dlg.innerHTML = '<div class="dlg-head"><h2 id="roulette-history-title" class="dlg-title">Resultado de la ruleta</h2></div><div class="dlg-body"><p></p><form method="dialog"><button class="btn rv-ok" autofocus>Cerrar</button></form></div>';
      dlg.querySelector('p').textContent = source.dataset.rouletteHistory;
      dlg.addEventListener('close', () => {
        dlg.remove();
        const fallback = document.querySelector('.log-drawer[open] .log-toggle');
        (source.isConnected ? source : fallback)?.focus();
      }, { once: true });
      document.body.appendChild(dlg);
      dlg.showModal();
    }
  });
  document.addEventListener('keydown', e => { if (e.key === 'Escape') close(); });
  // #board cambia por clics (htmx) y por SSE: se mira despues de cada cambio.
  let pending = false;
  const board = document.getElementById('board');
  if (board) new MutationObserver(() => { if (!pending) { pending = true; queueMicrotask(() => { pending = false; check(); }); } }).observe(board, { childList: true });
  check();
})();
