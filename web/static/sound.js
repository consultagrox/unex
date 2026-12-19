// Avalancha - sonido: efectos y musica de fondo (Web Audio).
//
// Todo es opcional y local: los audios estan en /static/audio (efectos
// sintetizados con tools/sonidos y musica generada con ACE-Step). Los
// navegadores no dejan sonar nada hasta el primer gesto del usuario, asi que
// el contexto de audio se crea en el primer click/tecla. Los dos botones de
// la barra superior (data-sound="music" | "sfx") encienden o apagan cada
// cosa y se recuerdan en localStorage.
//
// Los efectos se deciden comparando el tablero antes y despues de cada swap
// de #board: aviso nuevo (data-notice), jugada o robo (#anim-meta), empieza
// tu turno (.turn.is-mine), fin de partida y los ultimos segundos del turno.
//
// Musica: cada pantalla (portada, sala, mesa, ultimo minuto) tiene varias
// pistas (PISTAS) y al entrar en ella suena una distinta de la ultima.
(function () {
  'use strict';

  var V = '1';
  var KEY = 'avalancha-sonido';
  var MUSIC_VOL = 0.3;
  var SFX_VOL = 0.7;

  var prefs = { music: true, sfx: true };
  try {
    var saved = JSON.parse(localStorage.getItem(KEY) || '{}');
    if (saved.music === false) { prefs.music = false; }
    if (saved.sfx === false) { prefs.sfx = false; }
  } catch (e) { /* sin localStorage: valores por defecto */ }

  var ctx = null;
  var musicGain = null;
  var sfxGain = null;
  var buffers = {};
  var music = { kind: '', want: '', name: '', src: null, gain: null };

  function save() {
    try { localStorage.setItem(KEY, JSON.stringify(prefs)); } catch (e) { /* ignorar */ }
  }

  function unlock() {
    if (!ctx) {
      var AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) { return; }
      ctx = new AC();
      musicGain = ctx.createGain();
      musicGain.gain.value = MUSIC_VOL;
      musicGain.connect(ctx.destination);
      sfxGain = ctx.createGain();
      sfxGain.gain.value = SFX_VOL;
      sfxGain.connect(ctx.destination);
      // Precarga de los efectos (pesan pocos KB).
      ['jugar', 'robar', 'turno', 'especial', 'golpe', 'tic', 'clic', 'opcion', 'carta', 'ficha', 'roce', 'mult', 'fuego', 'estallido', 'sello'].forEach(load);
    }
    if (ctx.state === 'suspended' && !document.hidden) {
      ctx.resume();
    }
    applyMusic();
  }

  function load(name) {
    if (!buffers[name]) {
      buffers[name] = fetch('/static/audio/' + name + '.mp3?v=' + V)
        .then(function (r) {
          if (!r.ok) { throw new Error('audio ' + name + ': ' + r.status); }
          return r.arrayBuffer();
        })
        .then(function (b) {
          return new Promise(function (ok, fail) { ctx.decodeAudioData(b, ok, fail); });
        });
      buffers[name].catch(function () { delete buffers[name]; });
    }
    return buffers[name];
  }

  var played = []; // ultimos efectos (para pruebas desde la consola)

  // play(nombre, {rate, gain}): rate cambia velocidad y tono (1 = original);
  // gain atenua (1 = original). La rafaga de cartas usa los dos.
  function play(name, o) {
    if (!prefs.sfx || !ctx) {
      return;
    }
    if (ctx.state !== 'running') {
      // Recien creado en este mismo gesto: suena en cuanto arranque.
      if (!document.hidden) {
        ctx.resume().then(function () { if (ctx.state === 'running') { play(name, o); } });
      }
      return;
    }
    played.push(name);
    if (played.length > 50) { played.shift(); }
    load(name).then(function (buf) {
      var s = ctx.createBufferSource();
      s.buffer = buf;
      if (o && o.rate) { s.playbackRate.value = o.rate; }
      if (o && o.gain !== undefined && o.gain !== 1) {
        var g = ctx.createGain();
        g.gain.value = o.gain;
        s.connect(g);
        g.connect(sfxGain);
      } else {
        s.connect(sfxGain);
      }
      s.start();
    }, function () { /* sin audio: el juego sigue igual */ });
  }

  // Musica: una pista en bucle por pantalla, con fundidos al cambiar.
  function stopMusic(fade) {
    if (!music.src) { return; }
    var src = music.src;
    var g = music.gain;
    var t = ctx.currentTime;
    g.gain.cancelScheduledValues(t);
    g.gain.setValueAtTime(g.gain.value, t);
    g.gain.linearRampToValueAtTime(0, t + fade);
    src.stop(t + fade + 0.05);
    music.src = null;
    music.gain = null;
    music.name = '';
  }

  function applyMusic() {
    if (!ctx || ctx.state !== 'running') { return; }
    var want = prefs.music ? music.want : '';
    if (want === music.name) { return; }
    stopMusic(0.8);
    if (!want) { return; }
    music.name = want;
    load(want).then(function (buf) {
      if (music.name !== want || music.src) { return; }
      var g = ctx.createGain();
      var t = ctx.currentTime;
      g.gain.setValueAtTime(0, t);
      g.gain.linearRampToValueAtTime(1, t + 1.5);
      g.connect(musicGain);
      var s = ctx.createBufferSource();
      s.buffer = buf;
      s.loop = true;
      s.connect(g);
      s.start();
      music.src = s;
      music.gain = g;
      music.rate = 1;
    }, function () { music.name = ''; });
  }

  // Pistas por pantalla. Al entrar en una pantalla suena una al azar,
  // distinta de la ultima que sono ahi (tambien entre visitas).
  var PISTAS = {
    portada: ['portada_b'],
    sala: ['sala', 'sala_b'],
    mesa: ['mesa', 'mesa_d', 'mesa_f', 'mesa_g'],
    urgente: ['urgente', 'urgente_b']
  };
  var PISTAS_KEY = 'avalancha-pistas';
  var ultima = {};
  try { ultima = JSON.parse(localStorage.getItem(PISTAS_KEY) || '{}') || {}; } catch (e) { ultima = {}; }

  function pick(kind) {
    var list = PISTAS[kind] || [kind];
    var opts = list.filter(function (n) { return n !== ultima[kind]; });
    if (!opts.length) { opts = list; }
    var name = opts[Math.floor(Math.random() * opts.length)];
    ultima[kind] = name;
    try { localStorage.setItem(PISTAS_KEY, JSON.stringify(ultima)); } catch (e) { /* ignorar */ }
    return name;
  }

  // setMusic(pantalla): 'portada' | 'sala' | 'mesa' | 'urgente' | '' (nada).
  // Mientras no cambie la pantalla sigue la misma pista.
  function setMusic(kind) {
    if (kind !== music.kind) {
      music.kind = kind;
      music.want = kind ? pick(kind) : '';
    }
    applyMusic();
  }

  // --- Lectura del tablero ------------------------------------------------

  function snapshot() {
    var board = document.getElementById('board');
    var table = board && board.querySelector('.table');
    if (!table) {
      // Portada (sin #board) o sala de espera: cuantos jugadores hay.
      return {
        table: false,
        players: board ? board.querySelectorAll('.players .player:not(.is-empty)').length : 0
      };
    }
    var n = table.querySelector('[data-notice]');
    var m = document.getElementById('anim-meta');
    var attr = function (el, a) { return el ? el.getAttribute(a) || '' : ''; };
    return {
      table: true,
      phase: table.getAttribute('data-phase'),
      notice: n ? attr(n, 'data-notice') + ':' + attr(n, 'data-notice-kind') : '',
      kind: attr(n, 'data-notice-kind'),
      tone: n ? (n.className.match(/tone-(\w+)/) || [])[1] || '' : '',
      anim: attr(m, 'data-version'),
      play: attr(m, 'data-play-card'),
      oot: attr(m, 'data-oot-card'),
      draw: Number(attr(m, 'data-draw-count')) || 0,
      mine: !!table.querySelector('.turn.is-mine'),
      low: clockLow(),
      hand: table.querySelectorAll('[data-keep="hand"] .card').length,
      won: !!board.querySelector('.backdrop-end.is-win')
    };
  }

  function noticeSound(kind, tone) {
    switch (kind) {
      case 'stack_taken': return 'acumulado';
      case 'eliminated': return 'eliminado';
      case 'timeout': return 'tiempo';
      case 'out_of_turn': return 'precoz';
      case 'call_last': return 'ultima';
      case 'time_up': return '';
    }
    return tone === 'me' ? 'golpe' : 'especial';
  }

  var prev = null;

  // Ultimo minuto de la partida (app.js marca .clock.is-low cada segundo).
  function clockLow() {
    return !!document.querySelector('#board .clock.is-low');
  }

  // Ritmo de la musica: un poco mas rapida en tus ultimos 5 s de turno.
  function setRate(rate) {
    if (!music.src || music.rate === rate) { return; }
    music.rate = rate;
    music.src.playbackRate.setTargetAtTime(rate, ctx.currentTime, 0.15);
  }

  function onBoard() {
    var cur = snapshot();
    var last = prev;
    prev = cur;

    // Musica segun la pantalla: sala de espera, mesa o fin.
    if (!cur.table) {
      setMusic(document.getElementById('board') ? 'sala' : 'portada');
    } else if (cur.phase === 'finished') {
      setMusic('');
    } else {
      setMusic(cur.low ? 'urgente' : 'mesa');
    }

    if (last && !cur.table && !last.table && cur.players !== last.players) {
      play(cur.players > last.players ? 'entra' : 'sale');
      return;
    }
    if (last && cur.table && !last.table && cur.phase !== 'finished') {
      play('empieza');
      return;
    }
    if (!last || !cur.table || !last.table) {
      return; // primera vista o cambio de pantalla: sin efectos
    }
    // anim.js puede pedir que los efectos de esta version esperen (la pila
    // de un robo que elimina a alguien termina antes del golpe).
    var wait = Math.max(0, (window.avalanchaEspera || 0) - Date.now());
    window.avalanchaEspera = 0;
    var later = function (name) {
      if (wait) { setTimeout(function () { play(name); }, wait); } else { play(name); }
    };
    if (cur.phase === 'finished') {
      if (last.phase !== 'finished') { later(cur.won ? 'victoria' : 'fin'); }
      return;
    }
    // anim.js ya suena carta a carta cuando anima un robo (rafaga): el
    // 'robar' unico sobraria.
    var burst = window.avalanchaRafaga && Date.now() - window.avalanchaRafaga < 300;
    window.avalanchaRafaga = 0;
    var fx = '';
    if (cur.notice && cur.notice !== last.notice) {
      fx = noticeSound(cur.kind, cur.tone);
    } else if (cur.anim !== last.anim && cur.oot && cur.oot !== '0') {
      fx = 'precoz';
    } else if (cur.anim !== last.anim && cur.draw > 1) {
      fx = burst ? '' : 'robar';
    } else if (cur.anim !== last.anim && cur.play && cur.play !== last.play && cur.play !== '0') {
      fx = 'jugar';
    } else if (cur.hand > last.hand && !burst) {
      fx = 'robar';
    }
    if (fx) { later(fx); }
    if (cur.mine && !last.mine) {
      setTimeout(function () { play('turno'); }, fx ? 220 : 0);
    }
  }

  // Ultimos 5 s de tu turno: un tic por segundo.
  var lastTic = '';
  setInterval(function () {
    var el = document.querySelector('#board .turn.is-mine .turn-secs');
    var s = el ? parseInt(el.textContent, 10) : NaN;
    var key = el ? s + ':' + (prev && prev.anim) : '';
    var hurry = s > 0 && s <= 5;
    if (hurry && key !== lastTic) {
      play('tic');
    }
    lastTic = key;
    setRate(hurry ? 1.08 : 1);
    // El reloj de partida entra en su ultimo minuto entre redibujados.
    if (prev && prev.table && prev.phase !== 'finished' && clockLow() !== prev.low) {
      prev.low = clockLow();
      setMusic(prev.low ? 'urgente' : 'mesa');
    }
  }, 200);

  // --- Controles -------------------------------------------------------------

  function syncButtons() {
    document.querySelectorAll('[data-sound]').forEach(function (b) {
      var on = prefs[b.getAttribute('data-sound')];
      b.setAttribute('aria-pressed', on ? 'true' : 'false');
    });
  }

  document.addEventListener('click', function (ev) {
    var b = ev.target.closest && ev.target.closest('[data-sound]');
    if (!b) { return; }
    var what = b.getAttribute('data-sound');
    prefs[what] = !prefs[what];
    save();
    syncButtons();
    unlock();
    applyMusic();
  });

  // Menus: clic en botones y enlaces-boton, pop al cambiar una opcion. En la
  // mesa no: las jugadas ya suenan por lo que cambia en el tablero.
  function inMenu(el) {
    return !el.closest('#board .table');
  }
  document.addEventListener('click', function (ev) {
    var b = ev.target.closest && ev.target.closest('button, a.btn');
    if (!b || b.disabled || b.hasAttribute('data-sound') || !inMenu(b)) { return; }
    unlock();
    play('clic');
  }, true); // captura: antes de que htmx deshabilite el boton
  document.addEventListener('change', function (ev) {
    var t = ev.target;
    if (t && t.matches && t.matches('input[type=radio], input[type=checkbox], select') && inMenu(t)) {
      unlock();
      play('opcion');
    }
  });

  ['pointerdown', 'keydown'].forEach(function (t) {
    document.addEventListener(t, unlock, { capture: true, passive: true });
  });
  document.addEventListener('visibilitychange', function () {
    if (!ctx) { return; }
    if (document.hidden) { ctx.suspend(); } else { ctx.resume(); }
  });
  document.addEventListener('htmx:afterSwap', function (ev) {
    if (ev.target && ev.target.id === 'board') { onBoard(); }
    // Cambio de pagina sin recargar (portada <-> sala): pantalla nueva, sin
    // efectos de "lo que cambio"; solo la musica que toque y los botones.
    if (ev.target && ev.target.id === 'app') {
      freshPage();
    }
  });
  document.addEventListener('htmx:historyRestore', freshPage);
  function freshPage() {
    prev = null;
    syncButtons();
    onBoard();
  }

  syncButtons();
  onBoard();

  // Para pruebas (consola): ultimo efecto y estado.
  window.avalanchaSonido = {
    play: play,
    prefs: prefs,
    played: played,
    state: function () { return { ctx: ctx && ctx.state, kind: music.kind, music: music.name, want: music.want, rate: music.src ? music.rate : 0 }; }
  };
}());
