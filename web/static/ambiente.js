// Espectáculos locales del paño. Solo se lee el historial público.
// No se envían acciones, ni se alteran cartas, contadores o tiempos.
(() => {
  'use strict';
  const board = document.querySelector('#board');
  const toggle = document.querySelector('[data-ambience]');
  const preview = document.querySelector('[data-ambience-preview]');
  const picker = document.querySelector('[data-ambience-picker]');
  if (!board || !toggle || !preview || !picker) return;

  const key = 'unox-ambience';
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const scenes = [
    ['volcano', 'Erupción volcánica', volcano],
    ['mist', 'Niebla', mist],
    ['wave', 'Tsunami', wave],
    ['eclipse', 'Eclipse', eclipse],
    ['gifts', 'Lluvia de regalos', gifts],
    ['magnet', 'Magnetismo', magnet],
    ['invasion', 'Invasión', invasion],
    // La cuarta columna indica cuántos muñecos necesita la escena.
    ['shark', 'Tiburón al acecho', shark, 1],
    ['dino', 'Dinosaurio gigante', dino, 2],
    ['abduction', 'Abducción', abduction, 1],
    ['football', 'Fútbol', football, 2],
    ['brawl', 'Pelea cómica', brawl, 2],
    ['nap', 'Siesta', nap, 1]
  ];
  const rotation = scenes.filter(effect => effect[2] !== nap);
  const solo = scenes.filter(effect => !effect[3]);
  const cast = [];
  let napTimer;
  for (const [id, name] of scenes) picker.add(new Option(name, id));
  const puppetsOn = () => !!document.querySelector('[data-munecos][aria-pressed="true"]');
  const canvas = document.createElement('canvas');
  canvas.className = 'table-weather';
  canvas.setAttribute('aria-hidden', 'true');
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const tau = Math.PI * 2;
  const {sin, cos} = Math;
  const fract = n => n - Math.floor(n);
  const fade = t => Math.max(0, Math.min(1, t * 6, (1 - t) * 5));
  let enabled = true, game = '', lastSeq = -1, demo = 0;
  let scene = null, start = 0, frame = 0, lastPaint = 0;
  let a, b, unit;
  try { enabled = localStorage.getItem(key) !== '0'; } catch (_) {}

  // Azar común por partida: la siesta se reserva para turnos largos.
  function random(seed) {
    let n = 2166136261;
    for (const c of seed) n = Math.imul(n ^ c.charCodeAt(0), 16777619);
    return () => {
      n ^= n << 13; n ^= n >>> 17; n ^= n << 5;
      return (n >>> 0) / 4294967296;
    };
  }
  function choose(block) {
    const bag = (puppetsOn() ? rotation : solo).slice();
    const rand = random(game + ':' + Math.floor(block / bag.length));
    for (let i = bag.length - 1; i > 0; --i) {
      const j = Math.floor(rand() * (i + 1));
      [bag[i], bag[j]] = [bag[j], bag[i]];
    }
    return bag[block % bag.length];
  }

  function controls() {
    toggle.setAttribute('aria-pressed', String(enabled && !reduced.matches));
    toggle.disabled = reduced.matches;
    toggle.querySelector('small').textContent = reduced.matches
      ? 'Movimiento reducido del sistema' : 'Solo cambia el aspecto del paño';
    preview.hidden = !enabled || reduced.matches || !board.querySelector('.table:not([data-phase="finished"])');
    const visible = puppetsOn();
    picker.hidden = preview.hidden;
    scenes.forEach((effect, i) => { picker.options[i].disabled = !!effect[3] && !visible; });
    if (picker.options[demo].disabled) demo = 0;
    picker.selectedIndex = demo;
    preview.querySelector('small').textContent = visible ? 'Solo para ti' : 'Activa Muñecos para ver los demás';
  }
  function stop() {
    cancelAnimationFrame(frame);
    for (const w of cast) w.show(null);
    cast.length = 0;
    canvas.remove();
    scene = null;
  }
  function resize() {
    if (!canvas.isConnected) return;
    const w = canvas.clientWidth, h = canvas.clientHeight;
    if (!w || !h) return;
    const ratio = Math.min(1.5, window.devicePixelRatio || 1, 1600 / Math.max(w, h));
    canvas.width = Math.round(w * ratio);
    canvas.height = Math.round(h * ratio);
    ctx.setTransform(ratio, 0, 0, ratio, canvas.width / 2, canvas.height / 2);
    a = w / 2.12;
    b = h / 2.12;
    unit = Math.min(a, b);
  }
  const observer = new ResizeObserver(resize);
  observer.observe(canvas);

  function play(effect) {
    const svg = board.querySelector('.table:not([data-phase="finished"]) .table-svg');
    if (!svg || !enabled || reduced.matches || document.hidden) return;
    stop();
    if (effect[3]) {
      const available = [];
      board.dispatchEvent(new CustomEvent('table-cast', {detail: available}));
      const actors = effect[2] === nap ? available.filter(w => !w.actor) : available.slice(0, effect[3]);
      if (actors.length < effect[3]) return;
      cast.push(...actors);
    }
    scene = effect;
    canvas.dataset.scene = effect[0];
    svg.after(canvas);
    resize();
    start = performance.now();
    lastPaint = 0;
    frame = requestAnimationFrame(draw);
    board.dispatchEvent(new CustomEvent('table-ambience', {detail: effect[0]}));
  }
  function draw(now) {
    const t = (now - start) / (cast.length ? 4400 : 3600);
    if (!scene || !canvas.isConnected || t >= 1 || cast.some(w => !w.ready())) { stop(); return; }
    frame = requestAnimationFrame(draw);
    if (!unit || now - lastPaint < 32) return;
    lastPaint = now;
    ctx.clearRect(-a * 1.1, -b * 1.1, a * 2.2, b * 2.2);
    ctx.save();
    ctx.beginPath();
    ctx.ellipse(0, 0, a * .97, b * .97, 0, 0, tau);
    ctx.clip();
    ctx.globalAlpha = fade(t);
    ctx.lineCap = 'round';
    scene[2](t, random(scene[0]));
    ctx.restore();
  }

  function dot(x, y, r, color) {
    ctx.fillStyle = color;
    ctx.beginPath();
    ctx.arc(x, y, r, 0, tau);
    ctx.fill();
  }
  function halo(x, y, radius, color) {
    const g = ctx.createRadialGradient(x, y, 0, x, y, radius);
    g.addColorStop(0, color);
    g.addColorStop(1, color.slice(0, 7) + '00');
    ctx.fillStyle = g;
    ctx.fillRect(x - radius, y - radius, radius * 2, radius * 2);
  }
  function rim(color) {
    ctx.save();
    ctx.scale(a, b);
    const g = ctx.createRadialGradient(0, 0, .41, 0, 0, 1);
    g.addColorStop(0, color.slice(0, 7) + '00');
    g.addColorStop(1, color);
    ctx.fillStyle = g;
    ctx.fillRect(-1, -1, 2, 2);
    ctx.restore();
  }

  // Grietas y brasas. Cada ascua describe un arco y se apaga al caer.
  function volcano(t, rand) {
    rim('#ff47119c');
    for (let i = 0; i < 14; i++) {
      const q = (i + rand()) * tau / 14;
      ctx.beginPath();
      for (let j = 0; j < 6; ++j) {
        const r = 1 - j * .069, angle = q + (rand() - .5) * .12;
        ctx.lineTo(a * r * cos(angle), b * r * sin(angle));
      }
      ctx.lineWidth = 5;
      ctx.strokeStyle = '#ff522699'; ctx.stroke();
      ctx.lineWidth = 1.6;
      ctx.strokeStyle = '#ffdc7d'; ctx.stroke();
    }
    for (let i = 0; i < 64; ++i) {
      const p = fract(t * 1.8 + rand()), q = rand() * tau;
      const x = a * (.9 * cos(q) + (rand() - .5) * p * .26);
      const y = b * .9 * sin(q) - unit * (1 + rand()) * p * (1 - p);
      const r = (.6 + rand() * 2.4) * fade(p);
      if (r > .1) {
        halo(x, y, r * 5, '#ff6215af');
        dot(x, y, r, '#fff4a3');
      }
    }
  }

  function mist(t, rand) {
    rim('#bcf5ff65');
    for (let i = 0; i < 24; i++) {
      const q = i * tau / 24 + t * .8, r = .8 + .12 * sin(i + 5 * t);
      ctx.save();
      ctx.translate(a * r * cos(q), b * r * sin(q));
      ctx.scale(1.6, .7);
      halo(0, 0, unit * (.3 + rand() * .32), '#d1f7ff48');
      ctx.restore();
    }
    for (let i = 0; i < 28; i++) {
      const q = rand() * tau + t, r = .52 + .4 * rand();
      dot(a * cos(q) * r, b * sin(q) * r, 1.4 + sin(t * 10 + i), '#eefffcbb');
    }
  }

  function wave(t, rand) {
    rim('#008cf2a0');
    for (let i = 0; i < 3; ++i) {
      const p = fract(t * 1.12 + i / 3);
      const crest = q => 1.05 - .62 * p + .038 * sin(8 * q - 9 * t) + .021 * sin(18 * q + 5 * t);
      ctx.save();
      ctx.globalAlpha *= fade(p) * (1 - p * .72);
      ctx.beginPath();
      for (let k = 0; k <= 160; ++k) {
        const q = k * tau / 160, r = crest(q);
        ctx.lineTo(a * cos(q) * r, b * sin(q) * r);
      }
      ctx.closePath();
      ctx.lineWidth = unit * .11; ctx.strokeStyle = '#17c6ff70'; ctx.stroke();
      ctx.lineWidth = 2.6; ctx.strokeStyle = '#b5fffc'; ctx.stroke();
      for (let k = 0; k < 45; ++k) {
        const q = rand() * tau + t * .45, r = crest(q) - rand() * .09;
        dot(a * cos(q) * r, b * sin(q) * r, 1 + rand() * 2, '#ddffffc7');
      }
      ctx.restore();
    }
  }

  function eclipse(t, rand) {
    rim('#171044df');
    for (let i = 0; i < 58; i++) {
      const q = rand() * tau, r = .46 + rand() * .5;
      dot(a * r * cos(q), b * r * sin(q), 1 + .8 * sin(i + t * 9), '#fff3d6ca');
    }
    const x = -.39 * a, y = -.54 * b, r = unit * .134;
    halo(x, y, r * 2.5, '#ffb846dd');
    dot(x, y, r, '#ffe78e');
    dot(x + 2.8 * (t - .5) * r, y, .92 * r, '#21183b');
  }

  function gifts(t, rand) {
    rim('#f48ad34d');
    for (let i = 0; i < 55; i++) {
      const p = fract(t + rand()), x = a * (rand() * 2 - 1), y = b * (2.2 * p - 1.1);
      const size = Math.min(19, unit * .082) * (.8 + rand() * .5);
      ctx.save();
      ctx.translate(x + sin(i + t * 9) * 12, y);
      ctx.rotate(.34 * sin(i + t * 10));
      ctx.scale(size, size);
      ctx.fillStyle = ['#ff558f', '#59e4ed', '#ffbf38', '#be90ff'][i % 4];
      if (i < 15) {
        ctx.fillRect(-.45, -.36, .9, .8);
        ctx.fillRect(-.53, -.47, 1.06, .25);
        ctx.fillStyle = '#fff0b6';
        ctx.fillRect(-.09, -.47, .18, .91);
        ctx.strokeStyle = '#fff0b6'; ctx.lineWidth = .1;
        ctx.beginPath();
        for (const d of [-1, 1]) {
          ctx.moveTo(0, -.47);
          ctx.bezierCurveTo(d * .7, -.46, d * .19, -1.12, 0, -.47);
        }
        ctx.stroke();
      } else ctx.fillRect(0, 0, .13, .29);
      ctx.restore();
    }
  }

  function magnet(t, rand) {
    rim('#805dfd63');
    for (const d of [-1, 1]) {
      const x = a * d * .72, y = b * .13 * sin(t * tau) * d;
      const color = d === 1 ? '#ff648f' : '#6ce8ff';
      halo(x, y, unit * .32, color + 'a0');
      for (let i = 0; i < 32; ++i) {
        const p = fract(rand() + t * 1.6), q = rand() * tau + p * 4;
        const r = unit * .36 * (1 - p);
        ctx.beginPath();
        ctx.moveTo(x + r * cos(q), y + r * sin(q));
        ctx.lineTo(x + (r + 9) * cos(q - .1), y + (r + 9) * sin(q - .1));
        ctx.strokeStyle = color; ctx.lineWidth = 1.8; ctx.stroke();
      }
      ctx.save();
      ctx.translate(x, y); ctx.rotate(d * 1.2);
      const r = unit * .063;
      ctx.lineWidth = r * .67; ctx.lineCap = 'butt';
      ctx.strokeStyle = color;
      ctx.beginPath(); ctx.arc(0, 0, r, 0, Math.PI); ctx.stroke();
      for (const side of [-1, 1]) {
        ctx.beginPath(); ctx.moveTo(side * r, 0); ctx.lineTo(side * r, -r * .84); ctx.stroke();
        ctx.fillStyle = '#f9f6ff'; ctx.fillRect(side * r - r * .34, -r * 1.22, r * .68, r * .41);
      }
      ctx.restore();
    }
  }

  function invasion(t) {
    rim('#83da6245');
    const q = tau * t + .2, x = a * .7 * cos(q), y = b * .7 * sin(q);
    saucer(x, y, q);
  }
  function saucer(x, y, q) {
    ctx.save();
    ctx.translate(x, y); ctx.rotate(.18 * sin(q * 3));
    const s = Math.min(1.15, unit / 240);
    ctx.scale(s, s);
    halo(0, 5, 64, '#b9fe7c88');
    ctx.fillStyle = '#95f8f080';
    ctx.beginPath(); ctx.arc(0, 0, 23, Math.PI, tau); ctx.fill();
    dot(0, -6, 15, '#b3ff72');
    for (const d of [-1, 1]) {
      dot(6 * d, -9, 4, '#292049');
      dot(6 * d - 1, -10, 1.4, '#ffffff');
    }
    ctx.beginPath(); ctx.ellipse(0, 3, 34, 11, 0, 0, tau);
    ctx.fillStyle = '#575381'; ctx.fill();
    ctx.strokeStyle = '#bcbdff'; ctx.lineWidth = 2; ctx.stroke();
    for (let i = 0; i < 5; i++) dot((i - 2) * 12, 8 - (i - 2) ** 2, 2.6, '#feec77');
    ctx.restore();
  }


  // Coordenadas relativas a los radios del paño. Al entrar y salir de la
  // escena se interpola con el paseo normal, que nunca se detiene.
  function smooth(t) {
    const p = Math.max(0, Math.min(1, t));
    return p * p * (3 - 2 * p);
  }
  function place(i, t, x, y, pose, face, scale = 1, kick) {
    const mix = smooth(t / .16) * smooth((1 - t) / .16);
    cast[i].show({x, y, pose, face, mix, scale, kick});
  }
  function shape(path, fill, stroke, width = 2) {
    const p = new Path2D(path);
    if (fill) { ctx.fillStyle = fill; ctx.fill(p); }
    if (stroke) { ctx.strokeStyle = stroke; ctx.lineWidth = width; ctx.stroke(p); }
  }

  function shark(t) {
    rim('#1d9aff68');
    const q = tau * (t + .13), chase = q + .57;
    place(0, t, .72 * cos(chase), .72 * sin(chase) - .04 * Math.abs(sin(58 * t)),
      'cower', -Math.sign(sin(chase)), 1, 45 * sin(65 * t));
    for (let i = 1; i <= 15; ++i) {
      const p = q - .035 * i, r = .72 + .065 * sin(i * 3 + q * 6);
      dot(a * r * cos(p), b * r * sin(p), (16 - i) * .24, '#bbfaff99');
    }
    ctx.save();
    ctx.translate(.72 * a * cos(q), .72 * b * sin(q));
    ctx.rotate(Math.atan2(b * cos(q), -a * sin(q)));
    const s = unit / 185;
    ctx.scale(s, s);
    halo(0, 0, 75, '#249cffe0');
    ctx.save();
    ctx.translate(-34, 0); ctx.rotate(.4 * sin(42 * t));
    shape('M5 0Q-10 -16 -23 -18L-15 0L-23 18Q-10 16 5 0', '#103e63');
    ctx.restore();
    shape('M-37 0Q8 -39 43 0Q8 39 -37 0M5 -9L-20 -33L-13 -9M5 9L-20 33L-13 9', '#103552e6');
    shape('M-23 4Q0 -5 11 1Q-3 -17 -20 -21Z', '#486faa', '#92eaff');
    for (const d of [-1, 1]) {
      dot(19, d * 8, 4, '#e4fcff'); dot(20, d * 8, 2, '#11223b');
      ctx.save(); ctx.scale(1, d);
      shape('M-29 19Q18 39 44 4M-8 30Q17 35 30 24', null, '#ddfcffbd');
      ctx.restore();
    }
    ctx.restore();
  }

  function dino(t) {
    const roar = Math.abs(sin(t * tau * 2));
    // En vertical hay más espacio del lado del mazo.
    const side = a < b ? -1 : 1;
    const peek = smooth(t / .2) * smooth((1 - t) / .2);
    for (let i = 0; i < cast.length; ++i) {
      place(i, t, side * (.43 - .08 * roar), (i ? -.54 : .65) - .06 * roar, 'cower', side);
    }
    ctx.save();
    ctx.scale(side, 1);
    ctx.translate(a * (1.23 - peek * .49), -.09 * b);
    const size = unit / (side < 0 ? 245 : 205);
    ctx.scale(size, size); ctx.rotate(-.12 * roar);
    halo(10, 0, 95, '#baf235a8');
    const ink = '#143e39';
    shape('M0 -36L11 -62L29 -38L47 -52L50 -24L72 -30L63 7L85 8L63 42', '#ff9645', ink, 3);
    shape('M76 64Q30 62 3 38L-42 22L-45 -20Q13 -69 50 -21Q66 -5 76 64', '#65c446', ink, 3);
    ctx.save(); ctx.translate(6, 8); ctx.rotate(-.54 * roar);
    shape('M0 -4L-58 -4Q-70 24 -37 24L6 15', '#c6e875', ink, 3);
    shape('M0 -6L-57 -4Q-55 17 -5 10Z', '#702141');
    shape('M-52 3L-50 -7L-43 4L-36 -6L-33 6', '#fffcea');
    ctx.restore();
    shape('M-57 2L-51 17L-44 2L-36 15L-30 1L-22 13L-17 1', '#ffffe6', ink);
    shape('M17 9Q-3 1 -61 4Q-73 -23 -50 -26L-30 -28Q-12 -67 29 -31', '#91de53', ink, 3);
    dot(-51, -13, 4, ink); dot(-39, -15, 2.7, ink);
    dot(-5, -29, 15, ink); dot(-5, -29, 12, '#fff6d5');
    dot(-9, -28, 7, ink); dot(-11, -31, 2.5, '#fff');
    dot(17, -9, 6, '#ffac71'); dot(40, -10, 5, '#428c4c'); dot(48, 0, 3, '#428c4c');
    if (roar > .55) shape('M-78 8L-95 2M-78 18L-96 21M-73 26L-87 37', null, '#ffed80', 4);
    ctx.restore();
  }

  function abduction(t) {
    const lift = smooth((t - .21) / .24) * smooth((.79 - t) / .24);
    const x = -.65 + .035 * sin(t * tau * 2), y = -.39 + .035 * cos(t * tau * 3);
    place(0, t, x, .43 + (y - .33) * lift, 'spin', 1, 1 - smooth((lift - .6) / .4));
    ctx.save();
    ctx.translate(a * x, b * y);
    ctx.globalAlpha *= smooth((t - .11) / .1) * smooth((.89 - t) / .1);
    const h = (.43 - y) * b, r = unit * .21;
    const beam = ctx.createLinearGradient(0, 0, 0, h);
    beam.addColorStop(0, '#ffffb7'); beam.addColorStop(1, '#6bfceb32');
    ctx.beginPath(); ctx.moveTo(-8, 0); ctx.lineTo(8, 0);
    ctx.ellipse(0, h, r, r / 3, 0, 0, Math.PI); ctx.fillStyle = beam; ctx.fill();
    for (let i = 0; i < 5; ++i) {
      const p = fract(i / 5 - t * 2);
      ctx.beginPath(); ctx.ellipse(0, p * h, 7 + r * .8 * p, r * p / 3, 0, 0, tau);
      ctx.strokeStyle = '#c5ffeed9'; ctx.lineWidth = 1.5; ctx.stroke();
    }
    ctx.restore();
    saucer(a * x, b * y, t * tau);
  }

  function football(t) {
    // Pases por el lateral, fuera del pozo incluso en pantallas estrechas.
    const phase = Math.max(0, Math.min(4, (t - .14) / .18));
    const hop = Math.abs(sin(Math.PI * phase));
    const side = -cos(Math.PI * phase);
    for (let i = 0; i < 2; i++) {
      const d = i * 2 - 1, kick = Math.max(0, d * side) ** 6;
      place(i, t, -.62 + .045 * kick, d * .43 - kick * .03, 'laugh', 1, 1, 60 * kick);
    }
    const r = Math.max(8, unit * .068);
    ctx.save();
    ctx.translate(-.54 * a, .39 * b * side);
    ctx.beginPath(); ctx.ellipse(-.17 * a * hop, r, r, r * .36, 0, 0, tau);
    ctx.fillStyle = '#08192373'; ctx.fill();
    ctx.translate(-.19 * a * hop, -r * hop); ctx.rotate(phase * 5);
    ctx.scale(r, r);
    dot(0, 0, 1.09, '#152441'); dot(0, 0, 1, '#fff');
    for (let i = 0; i < 5; i++) {
      shape('M0 0L-.23 -.32L0 -.47L.23 -.32ZM-.32 -.94L0 -.68L.32 -.94Z', '#152441');
      shape('M0 -.37V-.75', null, '#152441', .065);
      ctx.rotate(tau / 5);
    }
    ctx.restore();
  }

  function brawl(t) {
    const clash = smooth((t - .16) / .1) * smooth((.84 - t) / .1);
    const x = (a < b ? -.71 : .66) + .04 * sin(t * 42), y = .26 + .05 * cos(t * 36);
    for (let i = 0; i < 2; i++) {
      const side = i * 2 - 1;
      place(i, t, x + side * (.2 - .135 * clash), y + .08 * side * sin(t * 53),
        'dizzy', -side, 1 - .55 * clash);
    }
    ctx.save(); ctx.translate(a * x, b * (y - .08));
    const s = clash * unit / (a < b ? 243 : 200);
    ctx.scale(s, s);
    halo(0, 0, 70, '#ffc57191');
    for (let i = 0; i < 10; ++i) {
      const q = tau * i / 10 + t * 8, r = 31 + sin(i + t * 40) * 6;
      dot(r * cos(q), r * sin(q), 16, '#c5cadd');
      dot(r * cos(q), r * sin(q) - 3, 15, '#fff4de');
      if (i % 2) {
        ctx.save(); ctx.rotate(q); ctx.translate(r + 27, 0);
        shape('M0 -11L3 -4L11 -3L5 2L7 10L0 6L-7 10L-5 2L-11 -3L-3 -4Z', '#ffdc40', '#9a441c');
        ctx.restore();
      }
    }
    dot(0, 0, 32, '#fff4de');
    ctx.rotate(.32 * sin(52 * t));
    shape('M-18 -13L7 -17L-2 -3L19 -7L-10 20L-3 4L-22 7Z', '#ffab29', '#ca441c', 3);
    ctx.restore();
  }

  function nap(t, rand) {
    rim('#373798a1');
    cast.forEach((w, i) => place(i, t, w.x, w.y + .008 * sin(t * tau * 2), 'sleep'));
    for (let i = 0; i < 26; ++i) {
      const q = rand() * tau, r = .58 + .32 * rand();
      const size = 2 + 1.6 * sin(t * 14 + i);
      dot(a * r * cos(q), b * r * sin(q), size, '#fff3aa');
    }
    ctx.save(); ctx.translate(.61 * a, -.44 * b);
    const s = unit / 185;
    ctx.scale(s, s); ctx.rotate(.18 * sin(t * tau));
    halo(0, 0, 54, '#fff5aa91');
    shape('M4 -24A24 24 0 1 0 22 9A22 22 0 0 1 4 -24', '#ffe494', '#fff9d0');
    ctx.restore();
  }

  // El primer descarte, paso o robo acumulado de cada bloque sirve de señal.
  // El historial incluye hasta 24 entradas: podemos reconocer el inicio del
  // bloque aun si el cliente recibe varias jugadas juntas o se reconecta.
  function update() {
    const table = board.querySelector('.table');
    controls();
    const id = table?.dataset.game || '';
    if (id !== game) {
      stop();
      game = id;
      lastSeq = -1;
    }
    if (!table || table.dataset.phase === 'finished') { clearTimeout(napTimer); stop(); return; }
    const svg = table.querySelector('.table-svg');
    if (scene && svg && canvas.parentNode !== svg.parentNode) {
      svg.after(canvas);
      resize();
    }
    const entries = [...table.querySelectorAll('.log-list li[data-seq]')];
    const top = Math.max(lastSeq, ...entries.map(li => +li.dataset.seq));
    const previous = lastSeq;
    lastSeq = top;
    if (previous < 0 || top > previous) {
      if (scene?.[2] === nap) stop();
      clearTimeout(napTimer);
      napTimer = setTimeout(() => {
        if (!scene && puppetsOn() && board.querySelector('.table[data-phase="play"]')) {
          play(scenes.find(effect => effect[2] === nap));
        }
      }, 10000);
    }
    if (previous < 0 || top <= previous || scene) return;
    const block = Math.floor(top / 8);
    if (!block) return;
    const trigger = entries.filter(li => +li.dataset.seq >= block * 8 &&
      ['play', 'pass', 'stack_taken', 'turn_timeout'].includes(li.dataset.event))
      .reduce((first, li) => Math.min(first, +li.dataset.seq), Infinity);
    if (trigger > previous && trigger <= top) play(choose(block - 1));
  }

  toggle.addEventListener('click', () => {
    enabled = !enabled;
    try { localStorage.setItem(key, enabled ? '1' : '0'); } catch (_) {}
    if (!enabled) stop();
    controls();
  });
  picker.addEventListener('change', () => { demo = picker.selectedIndex; });
  document.addEventListener('click', e => {
    if (!e.target.closest('[data-munecos]')) return;
    if (cast.length) stop();
    controls();
  });
  preview.addEventListener('click', () => {
    preview.closest('dialog').close();
    play(scenes[demo]);
    demo = (demo + 1) % scenes.length;
    controls();
  });
  reduced.addEventListener('change', () => { stop(); controls(); });
  document.addEventListener('visibilitychange', () => { if (document.hidden) stop(); });
  new MutationObserver(() => queueMicrotask(update)).observe(board, {childList: true});
  update();
})();
