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
(function () {
  'use strict';

  var V = '1';
  var KEY = 'avalancha-sonido';
  var MUSIC_VOL = 0.3;
  var SFX_VOL = 0.7;
  var MESA = ['mesa_a', 'mesa_b', 'mesa_c'];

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
  var music = { want: '', name: '', src: null, gain: null };
  var mesaIdx = Math.floor(Math.random() * MESA.length);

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
      ['jugar', 'robar', 'turno', 'especial', 'golpe', 'tic'].forEach(load);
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

  function play(name) {
    if (!prefs.sfx || !ctx || ctx.state !== 'running') {
      return;
    }
    played.push(name);
    if (played.length > 50) { played.shift(); }
    load(name).then(function (buf) {
      var s = ctx.createBufferSource();
      s.buffer = buf;
      s.connect(sfxGain);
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
    }, function () { music.name = ''; });
  }

  function setMusic(name) {
    music.want = name;
    applyMusic();
  }

  // --- Lectura del tablero ------------------------------------------------

  function snapshot() {
    var board = document.getElementById('board');
    var table = board && board.querySelector('.table');
    if (!table) {
      return { table: false };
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

  function onBoard() {
    var cur = snapshot();
    var last = prev;
    prev = cur;

    // Musica segun la pantalla: sala de espera, mesa o fin.
    if (!cur.table) {
      setMusic('sala');
    } else if (cur.phase === 'finished') {
      setMusic('');
    } else {
      if (!last || !last.table || last.phase === 'finished') {
        mesaIdx = (mesaIdx + 1) % MESA.length;
      }
      setMusic(MESA[mesaIdx]);
    }

    if (!last || !cur.table || !last.table) {
      return; // primera vista o cambio de pantalla: sin efectos
    }
    if (cur.phase === 'finished') {
      if (last.phase !== 'finished') { play(cur.won ? 'victoria' : 'fin'); }
      return;
    }
    var fx = '';
    if (cur.notice && cur.notice !== last.notice) {
      fx = noticeSound(cur.kind, cur.tone);
    } else if (cur.anim !== last.anim && cur.oot && cur.oot !== '0') {
      fx = 'precoz';
    } else if (cur.anim !== last.anim && cur.draw > 1) {
      fx = 'robar';
    } else if (cur.anim !== last.anim && cur.play && cur.play !== last.play && cur.play !== '0') {
      fx = 'jugar';
    } else if (cur.hand > last.hand) {
      fx = 'robar';
    }
    if (fx) { play(fx); }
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
    if (s > 0 && s <= 5 && key !== lastTic) {
      play('tic');
    }
    lastTic = key;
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

  ['pointerdown', 'keydown'].forEach(function (t) {
    document.addEventListener(t, unlock, { capture: true, passive: true });
  });
  document.addEventListener('visibilitychange', function () {
    if (!ctx) { return; }
    if (document.hidden) { ctx.suspend(); } else { ctx.resume(); }
  });
  document.addEventListener('htmx:afterSwap', function (ev) {
    if (ev.target && ev.target.id === 'board') { onBoard(); }
  });

  syncButtons();
  onBoard();

  // Para pruebas (consola): ultimo efecto y estado.
  window.avalanchaSonido = {
    play: play,
    prefs: prefs,
    played: played,
    state: function () { return { ctx: ctx && ctx.state, music: music.name, want: music.want }; }
  };
}());
