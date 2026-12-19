// Avalancha - turno, reparto y chat en vivo (archivo externo, compatible con
// la CSP script-src 'self'; sin dependencias). No contiene reglas del juego:
//   - Contador de turno: interpola data-turn-deadline (unix ms del servidor)
//     como app.js hace con el reloj de partida. El servidor decide el
//     vencimiento; aqui solo se muestra y suenan los ultimos segundos.
//   - Aviso de turno: cuando la mesa pasa a data-my-turn="true" suena un
//     timbre, aparece un cartel, vibra el movil y parpadea el titulo si la
//     pestana esta oculta.
//   - Reparto: si llega una mesa de otra partida (data-game distinto, p.ej.
//     al iniciar o en la revancha) suena el barajado.
//   - Chat: abre/cierra el panel, inserta emojis, limpia el campo al enviar,
//     descarta mensajes repetidos (al reconectar el SSE reenvia el
//     historial), cuenta no leidos y muestra la hora local.
(function () {
  'use strict';

  function sound(name) {
    if (window.AvSound) {
      window.AvSound.play(name);
    }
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

  var reduced = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;

  // ---------- Estado de la mesa ----------
  var st = {
    gameId: null,   // partida mostrada (null = aun no se leyo; '' = sala de espera)
    myTurn: false,
    hadTimeout: false,
    timer: null,    // { el, deadline, ms, skew, mine, lastSec }
    title: document.title,
    blink: 0
  };

  function table() {
    return document.querySelector('#board .table');
  }

  // readTable lee la mesa nueva. fromSwap = llego por htmx (no es la carga
  // inicial de la pagina): solo entonces se avisa y suena.
  function readTable(fromSwap) {
    var t = table();
    var gameId = t ? t.getAttribute('data-game') || '' : '';
    var mine = !!(t && t.getAttribute('data-my-turn') === 'true');
    var hasTimeout = !!(t && t.querySelector('.alert-turn_timeout'));
    var dealt = false;

    if (fromSwap && st.gameId !== null && t && gameId && gameId !== st.gameId) {
      sound('shuffle');
      dealt = true;
    }
    if (fromSwap && hasTimeout && !st.hadTimeout) {
      sound('timeout');
    }
    if (fromSwap && mine && !st.myTurn) {
      // Tras el barajado, el aviso espera a que termine.
      window.setTimeout(alertTurn, dealt ? 2300 : 0);
    }
    st.gameId = gameId;
    st.myTurn = mine;
    st.hadTimeout = hasTimeout;
    if (!mine) {
      stopBlink();
    }
    readTimer(t, mine);
  }

  // ---------- Aviso de turno ----------
  function alertTurn() {
    if (!st.myTurn) {
      return;
    }
    sound('turn');
    if (navigator.vibrate) {
      try { navigator.vibrate([90, 60, 90]); } catch (e) { /* sin permiso */ }
    }
    toast();
    if (document.hidden) {
      startBlink();
    }
  }

  function toast() {
    var old = document.getElementById('turn-toast');
    if (old) {
      old.parentNode.removeChild(old);
    }
    var el = document.createElement('div');
    el.id = 'turn-toast';
    el.className = 'turn-toast' + (reduced && reduced.matches ? ' is-still' : '');
    el.setAttribute('role', 'status');
    el.textContent = '\u00a1Tu turno!';
    document.body.appendChild(el);
    window.setTimeout(function () {
      if (el.parentNode) {
        el.parentNode.removeChild(el);
      }
    }, 1900);
  }

  function startBlink() {
    stopBlink();
    var on = false;
    st.blink = window.setInterval(function () {
      on = !on;
      document.title = on ? '\u25B6 Tu turno - Avalancha' : st.title;
    }, 900);
  }

  function stopBlink() {
    if (st.blink) {
      window.clearInterval(st.blink);
      st.blink = 0;
      document.title = st.title;
    }
  }

  document.addEventListener('visibilitychange', function () {
    if (!document.hidden) {
      stopBlink();
    }
  });

  // ---------- Contador de turno ----------
  function readTimer(t, mine) {
    var el = t && t.querySelector('.turn-timer[data-turn-deadline]');
    if (!el || t.getAttribute('data-phase') === 'finished') {
      st.timer = null;
      return;
    }
    var serverNow = num(el.getAttribute('data-server-now'));
    st.timer = {
      el: el,
      deadline: num(el.getAttribute('data-turn-deadline')),
      ms: num(el.getAttribute('data-turn-ms')),
      skew: serverNow > 0 ? Date.now() - serverNow : 0,
      mine: mine,
      lastSec: -1
    };
    tickTimer();
  }

  function tickTimer() {
    var tm = st.timer;
    if (!tm) {
      return;
    }
    if (!tm.el.isConnected) {
      st.timer = null;
      return;
    }
    var left = tm.deadline - (Date.now() - tm.skew);
    left = Math.max(0, Math.min(tm.ms, left));
    var sec = Math.ceil(left / 1000);
    var frac = tm.ms > 0 ? left / tm.ms : 0;
    var n = tm.el.querySelector('.tt-num');
    if (n && n.textContent !== String(sec)) {
      n.textContent = String(sec);
    }
    var fill = tm.el.querySelector('.tt-fill');
    if (fill) {
      fill.style.transform = 'scaleX(' + frac.toFixed(3) + ')';
    }
    tm.el.classList.toggle('is-low', left <= 10000);
    // Anillo de tiempo en el avatar de quien juega (elementos sin id).
    each(document.querySelectorAll('#board .is-actor .seat-av'), function (av) {
      av.style.setProperty('--tp', frac.toFixed(3));
    });
    if (tm.mine && sec !== tm.lastSec) {
      if (sec > 0 && sec <= 5 && tm.lastSec !== -1) {
        sound('tick');
      }
      tm.lastSec = sec;
    }
  }

  window.setInterval(tickTimer, 200);

  // ---------- Chat ----------
  var chat = { primed: false, seen: {}, maxId: 0, unread: 0 };

  function chatEl() {
    return document.getElementById('chat');
  }

  function isOpen() {
    var c = chatEl();
    return !!(c && !c.hidden);
  }

  function setUnread(n) {
    chat.unread = n;
    each(document.querySelectorAll('.chat-unread'), function (b) {
      b.textContent = n > 9 ? '9+' : String(n);
      b.hidden = n === 0;
    });
    each(document.querySelectorAll('[data-chat-toggle]'), function (b) {
      b.setAttribute('aria-label', n > 0 ? 'Abrir el chat: ' + n + ' sin leer' : (isOpen() ? 'Cerrar el chat' : 'Abrir el chat'));
    });
  }

  function scrollBottom(force) {
    var list = document.getElementById('chat-list');
    if (!list) {
      return;
    }
    var near = list.scrollHeight - list.scrollTop - list.clientHeight < 80;
    if (force || near) {
      list.scrollTop = list.scrollHeight;
    }
  }

  function openChat(open) {
    var c = chatEl();
    if (!c) {
      return;
    }
    c.hidden = !open;
    document.body.classList.toggle('chat-open', open);
    each(document.querySelectorAll('[data-chat-toggle]'), function (b) {
      b.setAttribute('aria-expanded', open ? 'true' : 'false');
    });
    if (open) {
      setUnread(0);
      hidePeek();
      scrollBottom(true);
      if (window.matchMedia && window.matchMedia('(pointer: fine)').matches) {
        var input = document.getElementById('chat-input');
        if (input) {
          input.focus();
        }
      }
    } else {
      showPicker(false);
      setUnread(chat.unread);
    }
  }

  function showPicker(show) {
    var p = document.getElementById('emoji-pick');
    if (!p) {
      return;
    }
    p.hidden = !show;
    each(document.querySelectorAll('[data-emoji-toggle]'), function (b) {
      b.setAttribute('aria-expanded', show ? 'true' : 'false');
    });
  }

  // v13: pestanas del selector de emojis. La activa sigue al grupo visible.
  function markTab(id) {
    each(document.querySelectorAll('[data-emoji-tab]'), function (b) {
      b.setAttribute('aria-selected', b.getAttribute('data-emoji-tab') === id ? 'true' : 'false');
    });
  }
  (function () {
    var box = document.querySelector('[data-emoji-scroll]');
    if (!box) {
      return;
    }
    var ticking = false;
    box.addEventListener('scroll', function () {
      if (ticking) {
        return;
      }
      ticking = true;
      window.requestAnimationFrame(function () {
        ticking = false;
        var cur = '';
        each(box.querySelectorAll('.emoji-sec'), function (sec) {
          if (sec.offsetTop - box.offsetTop <= box.scrollTop + 24) {
            cur = sec.id;
          }
        });
        if (cur) {
          markTab(cur);
        }
      });
    }, { passive: true });
  })();

  function insertEmoji(text) {
    var input = document.getElementById('chat-input');
    if (!input) {
      return;
    }
    var start = input.selectionStart === null ? input.value.length : input.selectionStart;
    var end = input.selectionEnd === null ? start : input.selectionEnd;
    var v = input.value.slice(0, start) + text + input.value.slice(end);
    if (v.length > input.maxLength && input.maxLength > 0) {
      return;
    }
    input.value = v;
    var pos = start + text.length;
    input.focus();
    try { input.setSelectionRange(pos, pos); } catch (e) { /* tipo sin seleccion */ }
  }

  // Vista previa del ultimo mensaje ajeno con el chat cerrado.
  var peekTimer = 0;
  function peek(li) {
    var name = li.querySelector('.chat-name');
    var text = li.querySelector('.chat-text');
    if (!name || !text) {
      return;
    }
    var el = document.getElementById('chat-peek');
    if (!el) {
      el = document.createElement('button');
      el.type = 'button';
      el.id = 'chat-peek';
      el.className = 'chat-peek';
      el.setAttribute('data-chat-toggle', '');
      document.body.appendChild(el);
    }
    el.textContent = '';
    var b = document.createElement('strong');
    b.textContent = name.textContent + ': ';
    el.appendChild(b);
    el.appendChild(document.createTextNode(text.textContent));
    el.hidden = false;
    window.clearTimeout(peekTimer);
    peekTimer = window.setTimeout(hidePeek, 4000);
  }

  function hidePeek() {
    var el = document.getElementById('chat-peek');
    if (el) {
      el.hidden = true;
    }
  }

  function fmtTime(li) {
    var t = li.querySelector('time[data-ts]');
    if (!t) {
      return;
    }
    var d = new Date(num(t.getAttribute('data-ts')));
    if (!isNaN(d.getTime())) {
      t.textContent = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
      t.setAttribute('datetime', d.toISOString());
    }
  }

  // Tras cada evento "chat": descartar repetidos y avisar de los nuevos.
  function onChat() {
    var list = document.getElementById('chat-list');
    if (!list) {
      return;
    }
    var fresh = [];
    each(list.querySelectorAll('li[data-id]'), function (li) {
      var id = li.getAttribute('data-id');
      if (li.hasAttribute('data-seen')) {
        return;
      }
      if (chat.seen[id]) {
        li.parentNode.removeChild(li);
        return;
      }
      chat.seen[id] = true;
      li.setAttribute('data-seen', '');
      fmtTime(li);
      if (num(id) > chat.maxId) {
        chat.maxId = num(id);
        fresh.push(li);
      }
    });
    if (!chat.primed) {
      // Primer evento: es el historial, no hay nada que avisar.
      chat.primed = true;
      scrollBottom(true);
      return;
    }
    var others = fresh.filter(function (li) { return !li.hasAttribute('data-me'); });
    var mineSent = fresh.length > others.length;
    scrollBottom(mineSent);
    if (others.length === 0) {
      return;
    }
    sound('chat');
    if (!isOpen()) {
      setUnread(chat.unread + others.length);
      peek(others[others.length - 1]);
    }
  }

  document.addEventListener('htmx:sseMessage', function (ev) {
    if (ev.target && ev.target.id === 'chat-list') {
      onChat();
    }
  });

  document.addEventListener('click', function (ev) {
    var t = ev.target;
    if (!t || !t.closest) {
      return;
    }
    if (t.closest('[data-chat-toggle]')) {
      openChat(!isOpen());
      return;
    }
    if (t.closest('[data-chat-close]')) {
      openChat(false);
      var tg = document.querySelector('.topbar [data-chat-toggle]');
      if (tg) {
        tg.focus();
      }
      return;
    }
    var tab = t.closest('[data-emoji-tab]');
    if (tab) {
      var sec = document.getElementById(tab.getAttribute('data-emoji-tab'));
      var box = document.querySelector('[data-emoji-scroll]');
      if (sec && box) {
        box.scrollTo({ top: sec.offsetTop - box.offsetTop, behavior: 'smooth' });
      }
      markTab(tab.getAttribute('data-emoji-tab'));
      return;
    }
    if (t.closest('[data-emoji-toggle]')) {
      var p = document.getElementById('emoji-pick');
      showPicker(!!(p && p.hidden));
      return;
    }
    var e = t.closest('[data-emoji]');
    if (e) {
      insertEmoji(e.getAttribute('data-emoji'));
    }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key !== 'Escape' || !isOpen()) {
      return;
    }
    var p = document.getElementById('emoji-pick');
    if (p && !p.hidden) {
      showPicker(false);
    } else {
      openChat(false);
    }
    ev.preventDefault();
  });

  // Enviar con exito (204): limpiar el campo y cerrar el selector.
  document.addEventListener('htmx:afterRequest', function (ev) {
    var form = ev.target && ev.target.closest ? ev.target.closest('form') : null;
    if (!form || !form.closest('#chat')) {
      return;
    }
    var xhr = ev.detail && ev.detail.xhr;
    if (xhr && xhr.status === 204) {
      if (form.id === 'chat-form') {
        form.reset();
        showPicker(false);
        var input = document.getElementById('chat-input');
        if (input && window.matchMedia && window.matchMedia('(pointer: fine)').matches) {
          input.focus();
        }
      }
    }
  });

  // ---------- Flujo del anillo (sentido de giro) ----------
  // Cada actualizacion recrea el anillo; un retardo negativo segun el reloj
  // (--sync en .felt, sin id) retoma el giro donde iba en vez de reiniciarlo.
  var FLOW_MS = 9000;
  function syncFlow() {
    var felt = document.querySelector('#board .felt');
    if (felt) {
      felt.style.setProperty('--sync', '-' + (Date.now() % FLOW_MS) + 'ms');
    }
  }

  // ---------- Enganche con htmx ----------
  document.addEventListener('htmx:afterSwap', function (ev) {
    var t = (ev.detail && ev.detail.target) || ev.target;
    if (t && t.id === 'board') {
      syncFlow();
      readTable(true);
    }
  });

  syncFlow();
  readTable(false);
  setUnread(0);
})();
