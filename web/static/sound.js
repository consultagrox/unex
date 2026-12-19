// UNOX - musica ambiente y efectos de sonido (musica sintetizada y efectos de mesa locales).
//
// API global: window.AvSound.play(nombre) con nombre en
//   shuffle  barajado y reparto (riffle de cartas)
//   turn     aviso de "tu turno"
//   tick     tic del contador de turno (ultimos segundos)
//   timeout  turno vencido por tiempo
//   chat     mensaje nuevo en el chat
//
// Preferencias (localStorage): musica y efectos, ambos activados por
// defecto. Los navegadores no dejan sonar audio hasta que el usuario toca la
// pagina: la musica arranca con el primer toque o tecla. Los botones
// [data-sound="music"|"sfx"] alternan cada preferencia.
(function () {
  'use strict';

  var KEYS = { music: 'av-music', sfx: 'av-sfx' };
  var MUSIC_VOL = 0.32;
  var AC = window.AudioContext || window.webkitAudioContext;

  function load(name) {
    try {
      var v = window.localStorage.getItem(KEYS[name]);
      return v === null ? true : v === '1';
    } catch (e) {
      return true;
    }
  }

  function save(name, on) {
    try {
      window.localStorage.setItem(KEYS[name], on ? '1' : '0');
    } catch (e) { /* modo privado: solo en memoria */ }
  }

  var prefs = { music: load('music'), sfx: load('sfx') };
  var ctx = null;
  var out = null;     // salida general
  var musicBus = null;
  var sfxBus = null;
  var echoIn = null;  // eco suave para campanas y efectos
  var noise = null;   // buffer de ruido blanco (1 s)
  var unlocked = false;

  // ---------- Contexto de audio ----------
  function audio() {
    if (!AC) {
      return null;
    }
    if (!ctx) {
      try {
        ctx = new AC();
      } catch (e) {
        AC = null;
        return null;
      }
      out = ctx.createDynamicsCompressor();
      out.threshold.value = -14;
      out.ratio.value = 3;
      out.connect(ctx.destination);

      musicBus = ctx.createGain();
      musicBus.gain.value = 0;
      musicBus.connect(out);
      sfxBus = ctx.createGain();
      sfxBus.gain.value = 0.7;
      sfxBus.connect(out);

      // Eco: delay con realimentacion filtrada (sensacion de valle nevado).
      echoIn = ctx.createGain();
      echoIn.gain.value = 0.5;
      var d = ctx.createDelay(2);
      d.delayTime.value = 0.42;
      var fb = ctx.createGain();
      fb.gain.value = 0.38;
      var lp = ctx.createBiquadFilter();
      lp.type = 'lowpass';
      lp.frequency.value = 2400;
      echoIn.connect(d);
      d.connect(lp);
      lp.connect(fb);
      fb.connect(d);
      lp.connect(musicBus);

      noise = ctx.createBuffer(1, ctx.sampleRate, ctx.sampleRate);
      var data = noise.getChannelData(0);
      for (var i = 0; i < data.length; i++) {
        data[i] = Math.random() * 2 - 1;
      }
    }
    if (ctx.state === 'suspended') {
      ctx.resume();
    }
    return ctx;
  }

  function unlock() {
    if (unlocked) {
      return;
    }
    if (!audio()) {
      return;
    }
    unlocked = true;
    if (prefs.music) {
      startMusic();
    }
  }
  ['pointerdown', 'keydown', 'touchend'].forEach(function (t) {
    document.addEventListener(t, unlock, { capture: true, passive: true });
  });

  function midi(n) {
    return 440 * Math.pow(2, (n - 69) / 12);
  }

  // ---------- Musica ambiente generativa ----------
  // Pads lentos sobre una progresion en re menor (Dm9 - Bbmaj7 - Fmaj7 -
  // Csus2), un bajo suave, campanas al azar con eco y un viento filtrado.
  var CHORDS = [
    { bass: 38, notes: [50, 57, 60, 64, 65], bells: [62, 65, 69, 72, 74, 76, 77] },
    { bass: 34, notes: [46, 53, 57, 62, 65], bells: [62, 65, 69, 70, 74, 77] },
    { bass: 41, notes: [53, 57, 60, 64, 67], bells: [60, 64, 67, 69, 72, 76] },
    { bass: 36, notes: [48, 55, 60, 62, 67], bells: [60, 62, 67, 69, 72, 74] }
  ];
  var CHORD_S = 8;   // segundos por acorde
  var STEP_S = 0.5;  // grilla de las campanas
  var music = { on: false, timer: 0, next: 0, chord: 0, step: 0, wind: null, stopAt: 0 };

  function startMusic() {
    var c = audio();
    if (!c) {
      return;
    }
    var now = c.currentTime;
    musicBus.gain.cancelScheduledValues(now);
    musicBus.gain.setValueAtTime(musicBus.gain.value, now);
    musicBus.gain.linearRampToValueAtTime(MUSIC_VOL, now + 2.5);
    music.stopAt = 0;
    if (music.on) {
      return;
    }
    music.on = true;
    music.next = now + 0.1;
    music.step = 0;
    startWind();
    music.timer = window.setInterval(schedule, 250);
    schedule();
  }

  function stopMusic() {
    if (!ctx || !music.on) {
      return;
    }
    var now = ctx.currentTime;
    musicBus.gain.cancelScheduledValues(now);
    musicBus.gain.setValueAtTime(musicBus.gain.value, now);
    musicBus.gain.linearRampToValueAtTime(0, now + 0.8);
    music.stopAt = now + 0.9;
  }

  // schedule programa notas hasta 2 s adelante (los intervalos de fondo se
  // frenan a 1 s, asi no hay huecos con la pestana oculta).
  function schedule() {
    if (!ctx) {
      return;
    }
    var now = ctx.currentTime;
    if (music.stopAt && now >= music.stopAt) {
      window.clearInterval(music.timer);
      music.on = false;
      music.stopAt = 0;
      if (music.wind) {
        try { music.wind.stop(); } catch (e) { /* ya detenido */ }
        music.wind = null;
      }
      return;
    }
    if (music.next < now) {
      music.next = now + 0.05;
    }
    while (music.next < now + 2) {
      var t = music.next;
      var perChord = CHORD_S / STEP_S;
      if (music.step % perChord === 0) {
        music.chord = (music.step / perChord) % CHORDS.length;
        pad(CHORDS[music.chord], t);
      }
      var ch = CHORDS[music.chord];
      // Campanas: mas probables en tiempos fuertes, nunca dos seguidas iguales.
      var p = music.step % 4 === 0 ? 0.42 : 0.2;
      if (Math.random() < p) {
        bell(midi(ch.bells[Math.floor(Math.random() * ch.bells.length)]), t, 0.055);
      }
      music.step++;
      music.next += STEP_S;
    }
  }

  function pad(chord, t) {
    var dur = CHORD_S + 3;
    var f = ctx.createBiquadFilter();
    f.type = 'lowpass';
    f.frequency.setValueAtTime(700, t);
    f.frequency.linearRampToValueAtTime(1500, t + CHORD_S * 0.5);
    f.frequency.linearRampToValueAtTime(800, t + dur);
    f.Q.value = 0.4;
    var g = ctx.createGain();
    g.gain.setValueAtTime(0, t);
    g.gain.linearRampToValueAtTime(0.06, t + 2.8);
    g.gain.setValueAtTime(0.06, t + CHORD_S - 0.5);
    g.gain.linearRampToValueAtTime(0, t + dur);
    f.connect(g);
    g.connect(musicBus);
    chord.notes.forEach(function (n, i) {
      [-6, 6].forEach(function (cents) {
        var o = ctx.createOscillator();
        o.type = i === 0 ? 'sine' : 'triangle';
        o.frequency.value = midi(n);
        o.detune.value = cents;
        o.connect(f);
        o.start(t);
        o.stop(t + dur + 0.1);
      });
    });
    // Bajo.
    var b = ctx.createOscillator();
    b.type = 'sine';
    b.frequency.value = midi(chord.bass);
    var bg = ctx.createGain();
    bg.gain.setValueAtTime(0, t);
    bg.gain.linearRampToValueAtTime(0.11, t + 1.5);
    bg.gain.setValueAtTime(0.11, t + CHORD_S - 0.5);
    bg.gain.linearRampToValueAtTime(0, t + CHORD_S + 1.5);
    b.connect(bg);
    bg.connect(musicBus);
    b.start(t);
    b.stop(t + CHORD_S + 1.6);
  }

  // bell: campana suave (fundamental + parcial inarmonico) con eco.
  function bell(freq, t, vol) {
    [[1, 1, 2.6], [2.76, 0.28, 1.2], [5.4, 0.09, 0.6]].forEach(function (pt) {
      var o = ctx.createOscillator();
      o.type = 'sine';
      o.frequency.value = freq * pt[0];
      var g = ctx.createGain();
      g.gain.setValueAtTime(0, t);
      g.gain.linearRampToValueAtTime(vol * pt[1], t + 0.012);
      g.gain.exponentialRampToValueAtTime(0.0001, t + pt[2]);
      o.connect(g);
      g.connect(musicBus);
      g.connect(echoIn);
      o.start(t);
      o.stop(t + pt[2] + 0.05);
    });
  }

  // startWind: ruido filtrado con barrido lento (viento de montana).
  function startWind() {
    var src = ctx.createBufferSource();
    src.buffer = noise;
    src.loop = true;
    var f = ctx.createBiquadFilter();
    f.type = 'bandpass';
    f.frequency.value = 500;
    f.Q.value = 0.9;
    var lfo = ctx.createOscillator();
    lfo.frequency.value = 0.07;
    var depth = ctx.createGain();
    depth.gain.value = 260;
    lfo.connect(depth);
    depth.connect(f.frequency);
    var g = ctx.createGain();
    g.gain.value = 0.035;
    src.connect(f);
    f.connect(g);
    g.connect(musicBus);
    src.start();
    lfo.start();
    src.onended = function () {
      try { lfo.stop(); } catch (e) { /* ya detenido */ }
    };
    music.wind = src;
  }

  // ---------- Efectos ----------
  // burst: rafaga corta de ruido filtrado (golpe de carta).
  function burst(t, dur, freq, q, vol, type) {
    var s = ctx.createBufferSource();
    s.buffer = noise;
    var f = ctx.createBiquadFilter();
    f.type = type || 'bandpass';
    f.frequency.value = freq;
    f.Q.value = q;
    var g = ctx.createGain();
    g.gain.setValueAtTime(0, t);
    g.gain.linearRampToValueAtTime(vol, t + 0.003);
    g.gain.exponentialRampToValueAtTime(0.0001, t + dur);
    s.connect(f);
    f.connect(g);
    g.connect(sfxBus);
    s.start(t, Math.random() * 0.5, dur + 0.02);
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
    g.connect(sfxBus);
    o.start(t);
    o.stop(t + dur + 0.05);
    return g;
  }

  var effects = {
    // Dos riffles (cartas que caen una sobre otra, cada vez mas rapido), el
    // puente que las junta y unos golpes para cuadrar el mazo.
    shuffle: function (t) {
      for (var r = 0; r < 2; r++) {
        var t0 = t + r * 0.95;
        var n = 26;
        for (var i = 0; i < n; i++) {
          var k = i / n;
          var at = t0 + 0.62 * (1 - Math.pow(1 - k, 1.6));
          burst(at, 0.018 + Math.random() * 0.01, 2600 + Math.random() * 1800, 1.4, 0.32 + Math.random() * 0.12);
        }
        // Puente: siseo que sube.
        var s = ctx.createBufferSource();
        s.buffer = noise;
        var f = ctx.createBiquadFilter();
        f.type = 'bandpass';
        f.Q.value = 1.2;
        f.frequency.setValueAtTime(900, t0 + 0.64);
        f.frequency.exponentialRampToValueAtTime(3800, t0 + 0.9);
        var g = ctx.createGain();
        g.gain.setValueAtTime(0, t0 + 0.64);
        g.gain.linearRampToValueAtTime(0.16, t0 + 0.72);
        g.gain.exponentialRampToValueAtTime(0.0001, t0 + 0.92);
        s.connect(f);
        f.connect(g);
        g.connect(sfxBus);
        s.start(t0 + 0.64, 0, 0.3);
      }
      // Cuadrar el mazo.
      burst(t + 2.0, 0.06, 380, 0.8, 0.5, 'lowpass');
      burst(t + 2.14, 0.05, 420, 0.8, 0.35, 'lowpass');
      return 2.3;
    },
    turn: function (t) {
      var a = tone(880, t, 0.5, 0.22, 'sine');
      a.connect(echoIn);
      tone(1760, t, 0.25, 0.05, 'triangle');
      var b = tone(1318.5, t + 0.14, 0.7, 0.22, 'sine');
      b.connect(echoIn);
      tone(2637, t + 0.14, 0.3, 0.04, 'triangle');
      return 0.9;
    },
    tick: function (t) {
      tone(1500, t, 0.05, 0.12, 'square');
      burst(t, 0.02, 3000, 2, 0.12);
      return 0.1;
    },
    timeout: function (t) {
      tone(330, t, 0.45, 0.16, 'sawtooth', 110);
      tone(165, t, 0.5, 0.14, 'triangle', 70);
      burst(t, 0.25, 600, 0.7, 0.2, 'lowpass');
      return 0.6;
    },
    chat: function (t) {
      tone(620, t, 0.12, 0.16, 'sine', 980);
      tone(1240, t + 0.04, 0.1, 0.05, 'triangle');
      return 0.2;
    }
  };

  // Una sola descarga por efecto. Todas las voces usan el control SFX de UNOX.
  var clips = ["carta","ficha","mult","roce","golpe","fuego","sello","estallido"];
  var samples = Object.create(null);
  function sample(name) {
    if (!samples[name]) {
      samples[name] = fetch('/static/audio/' + name + '.mp3')
        .then(function (r) { return r.arrayBuffer(); })
        .then(function (data) { return ctx.decodeAudioData(data); })
        .catch(function () { return null; });
    }
    return samples[name];
  }
  function play(name, options) {
    if (!prefs.sfx || (!effects[name] && clips.indexOf(name) < 0)) {
      return;
    }
    var c = audio();
    if (!c || c.state !== 'running') {
      return; // sin toque previo del usuario el navegador no deja sonar
    }
    if (effects[name]) {
      effects[name](c.currentTime + 0.02);
      return;
    }
    var started = performance.now();
    sample(name).then(function (buffer) {
      if (!buffer || !prefs.sfx || document.hidden || performance.now() - started > 350) return;
      var src = c.createBufferSource();
      var level = c.createGain();
      src.buffer = buffer;
      src.playbackRate.value = (options && options.rate) || 1;
      level.gain.value = .55 * ((options && options.gain) || 1);
      src.connect(level);
      level.connect(sfxBus);
      src.start();
    });
  }

  // ---------- Botones ----------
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
    save(name, on);
    paint();
    if (name === 'music') {
      if (on) {
        unlocked = true;
        startMusic();
      } else {
        stopMusic();
      }
    } else if (on) {
      play('chat');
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

  window.AvSound = {
    play: play,
    prefs: function () { return { music: prefs.music, sfx: prefs.sfx }; },
    set: set
  };
  paint();
})();
