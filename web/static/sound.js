// UNOX - sonido: efectos y musica de fondo (Web Audio).
//
// Todo es opcional y local: los audios estan en /static/audio (efectos
// sintetizados con tools/sonidos y musica generada con ACE-Step o
// sintetizada con tools/sonidos/gen_arcade.py). Los
// navegadores no dejan sonar nada hasta el primer gesto del usuario, asi que
// el contexto de audio se crea en el primer click/tecla. Los dos botones de
// la barra superior (data-sound="music" | "sfx") encienden o apagan cada
// cosa y se recuerdan en localStorage.
//
// Se usan las secuencias publicas del historial para evitar repetir
// sonidos al recibir el eco SSE o cambiar el tema de la mesa.
//
// Musica: cada pantalla (portada, sala, mesa, ultimo minuto) tiene varias
// pistas (PISTAS) y al entrar en ella suena una distinta de la ultima.
(function () {
  'use strict';

  var V = '1';
  var MUSIC_VOL = 0.3;
  var SFX_VOL = 0.7;
  var KEYS = { music: 'av-music', sfx: 'av-sfx' };
  var prefs = { music: true, sfx: true };
  try {
    prefs.music = localStorage.getItem(KEYS.music) !== '0';
    prefs.sfx = localStorage.getItem(KEYS.sfx) !== '0';
  } catch (e) { /* modo privado */ }

  var ctx = null;
  var musicGain = null;
  var sfxGain = null;
  var buffers = {};
  var music = { kind: '', want: '', name: '', src: null, gain: null };

  // La navegacion a una sala nueva recarga el documento. Si ya hubo un
  // gesto en la portada, reanudar cuando el navegador lo permita.
  function unlock() {
    if (!ctx) {
      var AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) { return; }
      try { ctx = new AC(); } catch (e) { return; }
      ctx.addEventListener('statechange', applyMusic);
      try { sessionStorage.setItem('unox-audio', '1'); } catch (e) { /* privado */ }
      musicGain = ctx.createGain();
      musicGain.gain.value = MUSIC_VOL;
      musicGain.connect(ctx.destination);
      sfxGain = ctx.createGain();
      sfxGain.gain.value = prefs.sfx ? SFX_VOL : 0;
      sfxGain.connect(ctx.destination);
      // Precarga de los efectos (pesan pocos KB).
      ['jugar', 'robar', 'turno', 'especial', 'golpe', 'tic', 'clic', 'opcion', 'carta', 'ficha', 'roce', 'mult', 'fuego', 'estallido', 'sello'].forEach(load);
    }
    if (ctx.state === 'suspended' && !document.hidden) {
      ctx.resume().then(applyMusic, function () {});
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


  // play(nombre, {rate, gain}): rate cambia velocidad y tono (1 = original);
  // gain atenua (1 = original). La rafaga de cartas usa los dos.
  function play(name, o) {
    if (!prefs.sfx || !ctx || document.hidden) {
      return;
    }
    if (ctx.state !== 'running') {
      // Recien creado en este mismo gesto: suena en cuanto arranque.
      ctx.resume().then(function () { if (ctx.state === 'running') play(name, o); }, function () {});
      return;
    }
    if (name === 'chat') {
      var t = ctx.currentTime + 0.02;
      tone(620, t, 0.12, 0.16, 'sine', 980);
      tone(1240, t + 0.04, 0.1, 0.05, 'triangle');
      return;
    }
    load(name).then(function (buf) {
      if (!prefs.sfx || document.hidden) return;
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

  function tone(freq, t, dur, vol, type, endFreq) {
    var o = ctx.createOscillator();
    o.type = type || 'sine';
    o.frequency.setValueAtTime(freq, t);
    if (endFreq) {
      o.frequency.exponentialRampToValueAtTime(endFreq, t + dur);
    }
    var g = ctx.createGain();
    g.gain.setValueAtTime(0, t);
    g.gain.linearRampToValueAtTime(vol, t + 0.01);
    g.gain.exponentialRampToValueAtTime(0.0001, t + dur);
    o.connect(g);
    g.connect(sfxGain);
    o.start(t);
    o.stop(t + dur + 0.05);
    return g;
  }

  // Musica: una pista en bucle por pantalla, con fundidos al cambiar.
  function stopMusic(fade) {
    music.name = ''; // Cancela tambien una pista aun en descarga.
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
  }

  function applyMusic() {
    if (!ctx) { return; }
    var want = prefs.music ? music.want : '';
    if (want === music.name) { return; }
    stopMusic(0.8);
    if (!want || ctx.state !== 'running') { return; }
    music.name = want;
    load(want).then(function (buf) {
      if (!prefs.music || music.name !== want || music.src) { return; }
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
    }, function () { if (music.name === want) music.name = ''; });
  }

  // Pistas por pantalla (de la rama edu-avalancha). Al entrar en una
  // pantalla suena una al azar, distinta de la ultima que sono ahi (tambien
  // entre visitas: se recuerda en localStorage).
  var PISTAS = {
    portada: ['portada_b', 'portada_c'],
    sala: ['sala', 'sala_b'],
    mesa: ['mesa', 'mesa_d', 'mesa_f', 'mesa_g', 'mesa_h', 'mesa_i'],
    urgente: ['urgente', 'urgente_b', 'urgente_c']
  };
  var PISTAS_KEY = 'av-pistas';
  var ultima = {};
  try { ultima = JSON.parse(localStorage.getItem(PISTAS_KEY) || '{}') || {}; } catch (e) { ultima = {}; }

  function pickTrack(kind) {
    var list = PISTAS[kind] || [kind];
    var opts = list.filter(function (n) { return n !== ultima[kind]; });
    if (!opts.length) { opts = list; }
    var name = opts[Math.floor(Math.random() * opts.length)];
    ultima[kind] = name;
    try { localStorage.setItem(PISTAS_KEY, JSON.stringify(ultima)); } catch (e) { /* modo privado */ }
    return name;
  }

  // setMusic(pantalla): 'portada' | 'sala' | 'mesa' | 'urgente' | '' (nada).
  // Mientras no cambie la pantalla sigue la misma pista.
  function setMusic(kind) {
    if (kind !== music.kind) {
      music.kind = kind;
      music.want = kind ? pickTrack(kind) : '';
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
    var events = Array.from(table.querySelectorAll('.log-list li[data-seq]'));
    var meta = document.getElementById('anim-meta');
    var hand = table.querySelector('.hand[data-seat]');
    return {
      table: true,
      game: table.dataset.game,
      phase: table.dataset.phase,
      anim: table.dataset.version,
      mine: table.dataset.myTurn === 'true',
      low: clockLow(),
      won: !!board.querySelector('.backdrop-end.is-win'),
      seat: hand ? hand.dataset.seat : '',
      events: events,
      seq: events.length ? Number(events[events.length - 1].dataset.seq) : 0,
      stack: !!table.querySelector('.ind-stack'),
      burst: !!(meta && meta.dataset.burst),
      wait: Number(meta && meta.dataset.soundDelay) || 0
    };
  }

  function eventSound(cur, last) {
    var events = cur.events.filter(function (el) { return Number(el.dataset.seq) > last.seq; });
    function find(kind) { return events.find(function (el) { return el.dataset.event === kind; }); }
    if (find('turn_timeout')) return 'tiempo';
    if (find('eliminated')) return 'eliminado';
    if (find('out_of_turn_penalty')) return 'precoz';
    if (find('stack_taken')) return 'acumulado';
    if (find('call_last')) return 'ultima';
    var skip = find('skip');
    if (skip) return skip.dataset.player === cur.seat ? 'golpe' : 'especial';
    if (find('rotate')) return cur.seat ? 'golpe' : 'especial';
    if (find('swap') || find('accuse')) return cur.burst ? 'golpe' : 'especial';
    if (find('roulette') || find('color') || find('reverse') || find('discard_all') || (cur.stack && find('play'))) {
      return cur.mine ? 'golpe' : 'especial';
    }
    if (find('play')) return 'jugar';
    if (find('draw') && !cur.burst) return 'robar';
    return '';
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

    // Musica segun la pantalla: portada, sala de espera, mesa o fin.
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
    if (last && cur.table && (!last.table || last.game !== cur.game) && cur.phase !== 'finished') {
      play('empieza');
      return;
    }
    if (!last || !cur.table || !last.table) {
      return; // primera vista o cambio de pantalla: sin efectos
    }
    if (cur.game !== last.game || cur.anim === last.anim) return;
    var effect = cur.phase === 'finished' ? (cur.won ? 'victoria' : 'fin') : eventSound(cur, last);
    if (effect && last.phase !== 'finished') {
      if (cur.wait) {
        setTimeout(function () {
          if (prev.game === cur.game) play(effect);
        }, cur.wait);
      } else {
        play(effect);
      }
    }
    if (cur.mine && !last.mine && cur.phase !== 'finished') {
      setTimeout(function () {
        if (prev.game === cur.game && prev.mine) play('turno');
      }, effect ? 220 : 0);
    }
  }

  // Ultimos 5 s de tu turno: un tic por segundo.
  var lastTic = '';
  setInterval(function () {
    var el = document.querySelector('#board .turn.is-mine .tt-num');
    var s = el ? parseInt(el.textContent, 10) : NaN;
    var key = el ? s + ':' + el.closest('.turn-timer').dataset.turnDeadline : '';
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

  function paint() {
    var btns = document.querySelectorAll('[data-sound]');
    for (var i = 0; i < btns.length; i++) {
      var b = btns[i];
      var on = !!prefs[b.getAttribute('data-sound')];
      b.setAttribute('aria-pressed', on ? 'true' : 'false');
      b.classList.toggle('is-off', !on);
      var base = b.getAttribute('data-sound') === 'music' ? 'Musica ambiente' : 'Efectos de sonido';
      b.title = base + (on ? ': activada' : ': apagada') + '. Pulsa para ' + (on ? 'silenciar' : 'activar');
    }
  }

  function set(name, on) {
    prefs[name] = on;
    try { localStorage.setItem(KEYS[name], on ? '1' : '0'); } catch (e) { /* modo privado */ }
    paint();
    unlock();
    if (name === 'sfx' && sfxGain) {
      sfxGain.gain.value = on ? SFX_VOL : 0;
      if (on) play('clic');
    }
  }

  document.addEventListener('click', function (ev) {
    var b = ev.target && ev.target.closest ? ev.target.closest('[data-sound]') : null;
    if (b) {
      set(b.getAttribute('data-sound'), !prefs[b.getAttribute('data-sound')]);
    }
  });

  // Atajo: M alterna la musica (fuera de campos de texto).
  document.addEventListener('keyup', function (ev) {
    if (ev.ctrlKey || ev.metaKey || ev.altKey || String(ev.key).toLowerCase() !== 'm') {
      return;
    }
    var t = ev.target;
    if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) {
      return;
    }
    set('music', !prefs.music);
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
    if (!ctx) return;
    if (document.hidden) ctx.suspend();
    else ctx.resume().then(applyMusic, function () {});
  });
  document.addEventListener('htmx:afterSwap', function (ev) {
    var target = (ev.detail && ev.detail.target) || ev.target;
    if (target && target.id === 'board') onBoard();
  });

  onBoard();
  try {
    if (sessionStorage.getItem('unox-audio') === '1' && (prefs.music || prefs.sfx)) unlock();
  } catch (e) { /* esperar el primer gesto */ }
  window.AvSound = {
    play: play,
    prefs: function () { return { music: prefs.music, sfx: prefs.sfx }; },
    set: set
  };
  paint();
})();
