// UNOX - ayuda, texto de las cartas y avatar (v6; archivo externo,
// compatible con la CSP script-src 'self'; sin dependencias).
//   - Dialogos nativos: [data-dlg-open="id"] abre con showModal (foco
//     atrapado, Escape cierra), [data-dlg-close] o un clic fuera cierran.
//     La tecla "?" abre la ayuda.
//   - Ayuda: las pestanas filtran las cartas por modo; al abrirla en una
//     partida arranca en el modo de la mesa.
//   - Texto de la carta: en tu turno, pasar el puntero o enfocar una carta
//     de la mano muestra data-tip (lo arma el servidor: que hara la carta o
//     por que no se puede jugar). En pantallas tactiles se ve manteniendo
//     pulsada la carta (y ese toque no la juega).
//   - Avatar: el formulario se envia solo (htmx); aca solo se actualizan al
//     instante las vistas previas [data-my-av].
(function () {
  'use strict';

  function closest(el, sel) {
    return el && el.closest ? el.closest(sel) : null;
  }

  // ---------- Dialogos ----------
  function openDialog(id) {
    var d = document.getElementById(id);
    if (!d || d.open) {
      return;
    }
    hideTip();
    // v13: desde un dialogo abierto (el menu) se pasa al otro: se cierra
    // primero, asi nunca quedan dos modales apilados.
    var cur = document.querySelector('dialog[open]');
    if (cur && cur !== d) {
      closeDialog(cur);
    }
    if (id === 'menu-dlg') {
      fillMenuTheme(d);
    }
    if (id === 'help-dlg') {
      var t = document.querySelector('#board .table');
      var mode = t ? t.getAttribute('data-mode') : '';
      filterHelp(mode === 'classic' || mode === 'no_mercy' ? mode : 'all');
    }
    if (typeof d.showModal === 'function') {
      d.showModal();
    } else {
      d.setAttribute('open', '');
    }
    var body = d.querySelector('.dlg-body');
    if (body) {
      body.scrollTop = 0;
    }
  }

  // v13: el menu muestra el selector de diseno de mesa del tablero (solo
  // existe si el jugador puede cambiarlo). Se copia al abrir, asi refleja
  // el diseno actual, y htmx enlaza la copia.
  function fillMenuTheme(d) {
    var box = d.querySelector('[data-menu-theme]');
    var slot = d.querySelector('[data-menu-theme-slot]');
    if (!box || !slot) {
      return;
    }
    slot.textContent = '';
    var src = document.querySelector('#board .theme-pick');
    box.hidden = !src;
    if (!src) {
      return;
    }
    var copy = src.cloneNode(true);
    slot.appendChild(copy);
    if (window.htmx && typeof window.htmx.process === 'function') {
      window.htmx.process(copy);
    }
  }

  // Elegir un diseno desde el menu: marcarlo al instante (el tablero llega
  // despues por la respuesta y por SSE).
  document.addEventListener('click', function (ev) {
    var sw = closest(ev.target, '[data-menu-theme-slot] .theme-sw');
    if (!sw) {
      return;
    }
    var all = sw.parentNode.querySelectorAll('.theme-sw');
    for (var i = 0; i < all.length; i++) {
      all[i].setAttribute('aria-pressed', String(all[i] === sw));
    }
  });

  function closeDialog(d) {
    if (!d) {
      return;
    }
    if (typeof d.close === 'function') {
      d.close();
    } else {
      d.removeAttribute('open');
    }
  }

  document.addEventListener('click', function (ev) {
    var t = ev.target;
    var opener = closest(t, '[data-dlg-open]');
    if (opener) {
      ev.preventDefault();
      openDialog(opener.getAttribute('data-dlg-open'));
      return;
    }
    if (closest(t, '[data-dlg-close]')) {
      closeDialog(closest(t, 'dialog'));
      return;
    }
    // Clic en el fondo: el evento llega al propio <dialog>.
    if (t && t.tagName === 'DIALOG' && t.open) {
      var r = t.getBoundingClientRect();
      var inside = ev.clientX >= r.left && ev.clientX <= r.right && ev.clientY >= r.top && ev.clientY <= r.bottom;
      if (!inside) {
        closeDialog(t);
      }
    }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key !== '?' || ev.ctrlKey || ev.metaKey || ev.altKey) {
      return;
    }
    var t = ev.target;
    if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) {
      return;
    }
    if (document.querySelector('dialog[open]')) {
      return;
    }
    ev.preventDefault();
    openDialog('help-dlg');
  });

  // ---------- Ayuda: filtro por modo ----------
  function filterHelp(mode) {
    var d = document.getElementById('help-dlg');
    if (!d) {
      return;
    }
    var tabs = d.querySelectorAll('[data-help-filter]');
    for (var i = 0; i < tabs.length; i++) {
      tabs[i].setAttribute('aria-pressed', String(tabs[i].getAttribute('data-help-filter') === mode));
    }
    var cards = d.querySelectorAll('.help-card');
    for (var k = 0; k < cards.length; k++) {
      var m = cards[k].getAttribute('data-modes');
      cards[k].hidden = !(mode === 'all' || m === 'all' || m === 'house' || m === mode);
    }
    // v9: un titulo de grupo se oculta si todas sus cartas quedaron ocultas.
    var groups = d.querySelectorAll('.help-group');
    for (var g = 0; g < groups.length; g++) {
      var any = false;
      for (var n = groups[g].nextElementSibling; n && !n.classList.contains('help-group'); n = n.nextElementSibling) {
        if (!n.hidden) {
          any = true;
          break;
        }
      }
      groups[g].hidden = !any;
    }
  }

  document.addEventListener('click', function (ev) {
    var tab = closest(ev.target, '[data-help-filter]');
    if (tab) {
      filterHelp(tab.getAttribute('data-help-filter'));
    }
  });

  // ---------- Texto de la carta ----------
  var tip = { el: null, anchor: null, press: 0, pressed: false, x: 0, y: 0, hideT: 0 };

  function tipEl() {
    if (!tip.el) {
      tip.el = document.getElementById('card-tip');
    }
    return tip.el;
  }

  // tipCard devuelve la carta con texto bajo el elemento, solo si es tu
  // turno (la mano lleva .is-turn y el servidor solo pone data-tip ahi).
  function tipCard(el) {
    var c = closest(el, '[data-tip]');
    return c && closest(c, '#board .hand.is-turn') ? c : null;
  }

  function showTip(card) {
    var box = tipEl();
    if (!box || !card) {
      return;
    }
    window.clearTimeout(tip.hideT);
    if (tip.anchor === card && !box.hidden) {
      return;
    }
    tip.anchor = card;
    var ok = card.classList.contains('playable');
    box.textContent = '';
    var head = document.createElement('strong');
    head.textContent = ok ? 'Si la juegas' : 'No se puede jugar';
    box.appendChild(head);
    box.appendChild(document.createTextNode(card.getAttribute('data-tip')));
    box.classList.toggle('is-blocked', !ok);
    box.hidden = false;
    placeTip(card, box);
  }

  function placeTip(card, box) {
    var r = card.getBoundingClientRect();
    var vw = document.documentElement.clientWidth;
    var w = box.offsetWidth;
    var h = box.offsetHeight;
    var cx = r.left + r.width / 2;
    var left = Math.max(8, Math.min(vw - w - 8, cx - w / 2));
    var top = Math.max(8, r.top - h - 12);
    box.style.left = Math.round(left) + 'px';
    box.style.top = Math.round(top) + 'px';
    box.style.setProperty('--ax', Math.round(Math.max(14, Math.min(w - 14, cx - left))) + 'px');
  }

  function hideTip() {
    var box = tipEl();
    tip.anchor = null;
    if (box && !box.hidden) {
      box.hidden = true;
    }
  }

  document.addEventListener('pointerover', function (ev) {
    if (ev.pointerType === 'touch') {
      return;
    }
    var c = tipCard(ev.target);
    if (c) {
      showTip(c);
    } else if (tip.anchor && !closest(ev.target, '[data-tip]')) {
      hideTip();
    }
  });
  document.addEventListener('pointerout', function (ev) {
    if (ev.pointerType === 'touch' || !tip.anchor) {
      return;
    }
    var to = ev.relatedTarget;
    if (!to || closest(to, '[data-tip]') !== tip.anchor) {
      hideTip();
    }
  });
  document.addEventListener('focusin', function (ev) {
    var c = tipCard(ev.target);
    if (c && c.matches(':focus-visible')) {
      showTip(c);
    } else {
      hideTip();
    }
  });
  document.addEventListener('focusout', function () {
    hideTip();
  });
  window.addEventListener('scroll', hideTip, true);
  window.addEventListener('resize', hideTip);

  // Tactil: mantener pulsada la carta muestra el texto y ese toque no juega.
  document.addEventListener('pointerdown', function (ev) {
    if (ev.pointerType !== 'touch') {
      return;
    }
    var c = tipCard(ev.target);
    window.clearTimeout(tip.press);
    tip.pressed = false;
    if (!c) {
      hideTip();
      return;
    }
    tip.x = ev.clientX;
    tip.y = ev.clientY;
    tip.press = window.setTimeout(function () {
      tip.pressed = true;
      showTip(c);
    }, 450);
  });
  document.addEventListener('pointermove', function (ev) {
    if (ev.pointerType === 'touch' && Math.abs(ev.clientX - tip.x) + Math.abs(ev.clientY - tip.y) > 12) {
      window.clearTimeout(tip.press);
    }
  });
  function endPress(ev) {
    if (ev.pointerType !== 'touch') {
      return;
    }
    window.clearTimeout(tip.press);
    if (tip.pressed) {
      window.clearTimeout(tip.hideT);
      tip.hideT = window.setTimeout(hideTip, 2500);
    }
  }
  document.addEventListener('pointerup', endPress);
  document.addEventListener('pointercancel', endPress);
  // El clic que sigue a una pulsacion larga no juega la carta (fase de
  // captura: corta antes de que htmx lo vea).
  document.addEventListener('click', function (ev) {
    if (tip.pressed && closest(ev.target, '[data-tip]')) {
      ev.preventDefault();
      ev.stopPropagation();
    }
    tip.pressed = false;
  }, true);
  document.addEventListener('contextmenu', function (ev) {
    if (tipCard(ev.target)) {
      ev.preventDefault();
    }
  });

  // Un tablero nuevo reemplaza la carta: el texto viejo se va.
  function afterBoard() {
    if (tip.anchor && !document.contains(tip.anchor)) {
      hideTip();
    }
  }
  document.addEventListener('htmx:afterSwap', afterBoard);
  document.addEventListener('htmx:sseMessage', afterBoard);

  // ---------- Avatar: vista previa inmediata ----------
  document.addEventListener('change', function (ev) {
    var form = closest(ev.target, '.av-form');
    if (!form) {
      return;
    }
    var icon = form.querySelector('input[name="icon"]:checked');
    var color = form.querySelector('input[name="color"]:checked');
    var mascot = icon && icon.parentNode.querySelector('.av-mascot');
    var key = color ? color.value : '';
    var choice = form.querySelector('.av-choice');
    if (choice && icon) {
      choice.textContent = icon.parentNode.title;
    }
    var avs = document.querySelectorAll('[data-my-av]');
    for (var i = 0; i < avs.length; i++) {
      var av = avs[i];
      var cls = av.className.replace(/\s*\bavc-[a-z]+\b/g, '');
      av.className = key ? cls + ' avc-' + key : cls;
      if (mascot) {
        av.replaceChildren(mascot.cloneNode(true));
      } else {
        av.textContent = av.getAttribute('data-initial') || '';
      }
    }
  });

  // Unirse: el nombre escrito pasa a la inicial de la vista previa.
  document.addEventListener('input', function (ev) {
    var t = ev.target;
    if (!t || !t.hasAttribute || !t.hasAttribute('data-av-name')) {
      return;
    }
    var form = closest(t, '.av-form');
    var av = form && form.querySelector('[data-my-av]');
    if (!av) {
      return;
    }
    var ini = (t.value || '').trim().slice(0, 1);
    av.setAttribute('data-initial', ini);
    if (!av.querySelector('.av-mascot')) {
      av.textContent = ini;
    }
  });

  // v8: dialogo que se abre solo al cargar (p.ej. /?code=ABCDE abre
  // "Unirme con codigo" con el codigo ya escrito).
  var auto = document.querySelector('dialog[data-autoopen]');
  if (auto && auto.id) {
    openDialog(auto.id);
  }
})();
