// Avatares pixel art: una cara de frente (24x28 pixeles) por jugador que
// reacciona a la partida. Todo propio y dibujado en codigo: cada nombre da
// siempre la misma combinacion de cabeza, piel, pelo, barba y ojos; las
// expresiones cambian cejas, ojos y boca, y el desgaste (0 a 4) suma sudor,
// ojeras, moratones, vendas y un ojo morado.
//
// API: avalanchaAvatar.spec(nombre) -> rasgos
//      avalanchaAvatar.svg(rasgos, {expr, dmg, look}) -> <svg> como texto
// expr: idle, pain, angry, evil, shock, yell, win, dead. look: -1, 0, 1.
(function (root) {
  'use strict';

  var W = 24;
  var H = 28;

  // Piel: luz, base, sombra, hondo.
  var SKINS = [
    ['#f6d3b3', '#e8b48e', '#c98b66', '#8f5638'],
    ['#f0c08e', '#d89a63', '#b2733f', '#74441f'],
    ['#d79a68', '#b97848', '#94582f', '#5e351b'],
    ['#a86f48', '#8a5534', '#683c22', '#3e2213'],
    ['#ecc898', '#cfa56e', '#a87d4b', '#6d4c28'],
    ['#ffe1d2', '#f3c0a8', '#d79b84', '#9b6452']
  ];
  // Pelo: luz, base, oscuro.
  var HAIRS = [
    ['#4a3d35', '#2b2420', '#14100d'],
    ['#93603a', '#6b4226', '#41271a'],
    ['#f4d888', '#d9b04c', '#9c7a2a'],
    ['#de8250', '#b5532a', '#7a3417'],
    ['#d0d0d0', '#a0a0a0', '#6a6a6a'],
    ['#6a98ef', '#3d6fd1', '#22428f'],
    ['#f28cbf', '#de5a99', '#9e3066'],
    ['#7fd68a', '#3fae55', '#22703a']
  ];
  var IRIS = ['#3b2a1e', '#2c5d9e', '#2f7a4b', '#5a4632', '#1e1e28'];
  var STYLES = ['short', 'flat', 'spiky', 'bald', 'long', 'mohawk', 'curly', 'bun', 'part'];
  var SHAPES = {
    round: { top: 3, rows: [4, 6, 7, 8, 8, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 8, 8, 7, 6, 5, 4, 3] },
    square: { top: 3, rows: [4, 6, 7, 8, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 8, 8, 7, 6, 5] },
    long: { top: 2, rows: [3, 5, 6, 7, 7, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 7, 7, 6, 6, 5, 4, 3] },
    wide: { top: 3, rows: [5, 7, 8, 9, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 10, 9, 9, 8, 7, 6, 5, 4] }
  };
  var SHAPE_KEYS = ['round', 'square', 'long', 'wide'];
  var BEARDS = ['none', 'none', 'none', 'none', 'none', 'stubble', 'mustache', 'beard'];

  var WHITE = '#f4f1e8';
  var MOUTH = '#5a1218';
  var TONGUE = '#d9576a';
  var SWEAT = ['#e4f6ff', '#8fd3ff', '#4f9fd6'];
  var BRUISE = ['#a774b5', '#7a4a8c', '#553062'];
  var BANDAGE = ['#fbefd2', '#e8d2a2', '#bfa06c'];
  var SCRATCH = '#b8443a';

  // ---------- utilidades ----------
  function hash(s) {
    var h = 2166136261;
    for (var i = 0; i < s.length; i++) {
      h ^= s.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return h >>> 0;
  }

  function rng(seed) {
    return function () {
      seed = (seed + 0x6d2b79f5) | 0;
      var t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  function rgb(hex) {
    var n = parseInt(hex.slice(1), 16);
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
  }

  function hex(c) {
    return '#' + c.map(function (v) {
      var s = Math.max(0, Math.min(255, Math.round(v))).toString(16);
      return s.length < 2 ? '0' + s : s;
    }).join('');
  }

  function mix(a, b, t) {
    var x = rgb(a);
    var y = rgb(b);
    return hex([0, 1, 2].map(function (i) { return x[i] + (y[i] - x[i]) * t; }));
  }

  function gray(c) {
    var x = rgb(c);
    var l = x[0] * 0.3 + x[1] * 0.59 + x[2] * 0.11;
    return mix(hex([l, l, l * 1.06]), '#8a94a6', 0.25);
  }

  // ---------- rasgos ----------
  function spec(name) {
    var r = rng(hash(String(name || '?')));
    var pick = function (n) { return Math.floor(r() * n); };
    var s = {
      skin: pick(SKINS.length),
      hair: pick(HAIRS.length),
      style: STYLES[pick(STYLES.length)],
      shape: SHAPE_KEYS[pick(SHAPE_KEYS.length)],
      beard: BEARDS[pick(BEARDS.length)],
      iris: pick(IRIS.length),
      freckles: r() < 0.22
    };
    // Colores de fantasia solo con peinados que los aguantan.
    if (s.hair >= 5 && s.style !== 'mohawk' && s.style !== 'spiky' && s.style !== 'curly') {
      s.hair = pick(5);
    }
    if (s.style === 'long' || s.hair >= 5) {
      s.beard = 'none';
    }
    return s;
  }

  // ---------- dibujo ----------
  function draw(s, o) {
    o = o || {};
    var expr = o.expr || 'idle';
    var dmg = Math.max(0, Math.min(4, o.dmg | 0));
    var look = o.look | 0;
    var px = new Array(W * H);
    var kind = new Array(W * H); // 'skin', 'hair', 'feat'
    var shp = SHAPES[s.shape] || SHAPES.round;
    var sk = SKINS[s.skin] || SKINS[0];
    var hr = HAIRS[s.hair] || HAIRS[0];

    function hw(y) {
      var i = y - shp.top;
      return i >= 0 && i < shp.rows.length ? shp.rows[i] : 0;
    }
    function inHead(x, y) {
      var w = hw(y);
      return w > 0 && x >= 12 - w && x <= 11 + w;
    }
    function set(x, y, c, k) {
      if (x < 0 || y < 0 || x >= W || y >= H) {
        return;
      }
      px[y * W + x] = c;
      kind[y * W + x] = k || 'feat';
    }
    function get(x, y) {
      return x < 0 || y < 0 || x >= W || y >= H ? undefined : px[y * W + x];
    }
    function kindAt(x, y) {
      return x < 0 || y < 0 || x >= W || y >= H ? undefined : kind[y * W + x];
    }
    // Pinta un pixel de la mitad izquierda y su espejo.
    function sym(x, y, c, k) {
      set(x, y, c, k);
      set(23 - x, y, c, k);
    }
    var top = shp.top;
    var bottom = top + shp.rows.length - 1;
    var wMax = Math.max.apply(null, shp.rows);

    // Cuello.
    for (var ny = bottom - 1; ny < H; ny++) {
      for (var nx = 9; nx <= 14; nx++) {
        set(nx, ny, nx >= 13 ? sk[3] : sk[2], 'skin');
      }
    }
    // Orejas.
    var ew = hw(13);
    for (var ey = 12; ey <= 16; ey++) {
      var ec = ey === 12 || ey === 16 ? sk[2] : sk[1];
      set(11 - ew, ey, ec, 'skin');
      set(12 + ew, ey, ey === 14 ? sk[3] : sk[2], 'skin');
      if (ey === 14) {
        set(11 - ew, ey, sk[2], 'skin');
      }
    }
    // Cabeza con luz desde arriba a la izquierda.
    for (var y = top; y <= bottom; y++) {
      var w = hw(y);
      for (var x = 12 - w; x <= 11 + w; x++) {
        var rel = (x - (12 - w) + 0.5) / (2 * w);
        var c = sk[1];
        if (rel > 0.8 || (y >= bottom - 2 && rel > 0.55)) {
          c = sk[2];
        } else if (rel < 0.34 && y < top + 9) {
          c = sk[0];
        }
        set(x, y, c, 'skin');
      }
    }
    // Volumen: pomulos, puente de la nariz, sombra bajo el labio y la barbilla.
    set(6, 15, sk[0], 'skin');
    set(7, 16, sk[0], 'skin');
    set(16, 15, sk[2], 'skin');
    set(17, 16, sk[2], 'skin');
    for (var sx = 7; sx <= 9; sx++) {
      set(sx, 11, sk[2], 'skin');
      set(23 - sx, 11, sk[2], 'skin');
    }
    set(10, 22, sk[2], 'skin');
    set(11, 22, sk[2], 'skin');
    set(12, 22, sk[2], 'skin');
    set(13, 22, sk[2], 'skin');
    set(11, bottom, sk[2], 'skin');
    set(12, bottom, sk[2], 'skin');

    // ---------- pelo ----------
    function edge(x, y) {
      // Distancia (en pixeles) al borde de la cabeza por su lado.
      var w2 = hw(y);
      var m = x < 12 ? x : 23 - x;
      return m - (12 - w2);
    }
    function hairAt(x, y) {
      var m = x < 12 ? x : 23 - x; // columna espejada (0..11)
      var head = inHead(x, y);
      var cap = head && (y <= top + 4 || (edge(x, y) <= 1 && y <= top + 6) || (edge(x, y) <= 0 && y <= top + 9));
      var vol = y === top - 1 && m >= 12 - hw(top) + 1;
      switch (s.style) {
        case 'bald':
          return head && edge(x, y) <= 0 && y >= top + 6 && y <= top + 9;
        case 'flat':
          return cap || (y >= top - 3 && y < top && m >= 12 - hw(top + 2) + 1) || (y <= top + 1 && head);
        case 'spiky':
          if (cap || vol) {
            return true;
          }
          if (y < top - 1 && y >= 0 && m >= 12 - hw(top + 1)) {
            var k = (m + (x < 12 ? 0 : 1)) % 3;
            return (k === 0 && y >= top - 3) || (k === 1 && y >= top - 2);
          }
          return false;
        case 'long':
          if (cap || vol) {
            return true;
          }
          var side = m >= 12 - wMax - 2 && m <= 12 - wMax && y >= top + 3 && y <= top + 19;
          var inner = head && edge(x, y) <= 1 && y <= top + 12;
          return side || inner;
        case 'mohawk':
          return (m >= 10 && y >= top - 4 && y <= top + 4) || (m >= 10 && head && y <= top + 5);
        case 'curly':
          if (head && (y <= top + 5 || (edge(x, y) <= 1 && y <= top + 8))) {
            return true;
          }
          if (!head && y <= top + 6 && y >= top - 2) {
            var near = inHead(x + 1, y) || inHead(x - 1, y) || inHead(x, y + 1) || inHead(x, y + 2);
            return near && (x + y) % 2 === 0 || (near && y <= top);
          }
          return false;
        case 'bun':
          return cap || vol || (y >= top - 4 && y <= top - 2 && m >= 9 && !(y === top - 4 && m === 9));
        case 'part':
          if (cap || vol) {
            return true;
          }
          // Flequillo que cae hacia la izquierda.
          return head && x < 12 && ((y === top + 5 && x <= 10) || (y === top + 6 && x <= 8) || (y === top + 7 && x <= 6 && edge(x, y) <= 1));
        default:
          return cap || vol;
      }
    }
    var hairMask = new Array(W * H);
    for (var hy = 0; hy < H; hy++) {
      for (var hx = 0; hx < W; hx++) {
        hairMask[hy * W + hx] = hairAt(hx, hy);
      }
    }
    // Pelo revuelto con desgaste alto: mechones sueltos.
    if (dmg >= 4 && s.style !== 'bald') {
      [[7, top - 2], [8, top - 1], [15, top - 2], [16, top - 1], [12, top - 2]].forEach(function (p) {
        if (p[1] >= 0) {
          hairMask[p[1] * W + p[0]] = true;
        }
      });
    }
    function isHair(x, y) {
      return x >= 0 && y >= 0 && x < W && y < H && hairMask[y * W + x];
    }
    for (var gy = 0; gy < H; gy++) {
      for (var gx = 0; gx < W; gx++) {
        if (!isHair(gx, gy)) {
          continue;
        }
        var hc = hr[1];
        if (s.style === 'mohawk' && inHead(gx, gy) && (gx < 10 || gx > 13)) {
          hc = mix(sk[2], hr[2], 0.45);
        } else if (!isHair(gx, gy + 1) || gx > 11 + hw(gy) - 2) {
          hc = hr[2];
        } else if ((gx < 11 && gy <= top + 2 && (gx + gy) % 3 !== 0) || (gx + 2 * gy) % 7 === 0) {
          hc = hr[0];
        }
        if (s.style === 'curly' && (gx * 3 + gy) % 5 === 0) {
          hc = hr[2];
        }
        set(gx, gy, hc, 'hair');
      }
    }

    // ---------- barba ----------
    var browC = s.style === 'bald' && s.beard === 'none' ? sk[3] : hr[2];
    if (s.hair === 4) {
      browC = '#6a6a6a';
    }
    if (s.beard === 'stubble') {
      for (var by = 18; by <= bottom; by++) {
        for (var bx = 0; bx < W; bx++) {
          if (inHead(bx, by) && (by >= 22 || edge(bx, by) <= 2 || (by === 18 && bx >= 9 && bx <= 14)) && (bx + by) % 2 === 0) {
            set(bx, by, mix(sk[2], hr[2], 0.5), 'skin');
          }
        }
      }
    } else if (s.beard === 'mustache' || s.beard === 'beard') {
      for (var mx = 8; mx <= 15; mx++) {
        set(mx, 19, mx === 8 || mx === 15 ? hr[2] : hr[1], 'hair');
      }
      for (var mx2 = 9; mx2 <= 14; mx2++) {
        set(mx2, 18, hr[mx2 < 12 ? 0 : 1], 'hair');
      }
      if (s.beard === 'beard') {
        for (var fy = 17; fy <= bottom + 1; fy++) {
          for (var fx = 0; fx < W; fx++) {
            var mouthBox = fx >= 9 && fx <= 14 && fy >= 19 && fy <= 21;
            if ((inHead(fx, fy) || (fy === bottom + 1 && fx >= 10 && fx <= 13)) && !mouthBox && (fy >= 20 || edge(fx, fy) <= 1)) {
              set(fx, fy, (fx + fy) % 4 === 0 ? hr[0] : fy >= bottom || fx > 15 ? hr[2] : hr[1], 'hair');
            }
          }
        }
      }
    }
    if (s.freckles) {
      [[7, 17], [9, 16], [8, 18]].forEach(function (p) {
        sym(p[0], p[1], sk[2], 'skin');
      });
    }

    // ---------- rasgos de la cara ----------
    var D = sk[3];
    var ir = IRIS[s.iris] || IRIS[0];

    function brows(kindB) {
      var pts = {
        flat: [[7, 9], [8, 9], [6, 10], [7, 10], [8, 10], [9, 10]],
        angry: [[6, 9], [7, 9], [7, 10], [8, 10], [9, 10], [9, 11]],
        worried: [[8, 9], [9, 9], [6, 10], [7, 10], [8, 10]],
        raised: [[7, 8], [8, 8], [6, 9], [7, 9], [8, 9], [9, 9]],
        none: []
      }[kindB] || [];
      pts.forEach(function (p) {
        sym(p[0], p[1], browC);
      });
    }

    function eyes(kindE) {
      var lx = 8;
      var rx = 15;
      var i;
      switch (kindE) {
        case 'narrow':
          for (i = 7; i <= 9; i++) {
            sym(i, 12, D);
            sym(i, 13, WHITE);
          }
          set(lx + look, 13, ir);
          set(rx + look, 13, ir);
          break;
        case 'shut':
          for (i = 7; i <= 9; i++) {
            sym(i, 12, sk[2]);
            sym(i, 13, D);
          }
          sym(9, 12, D);
          sym(6, 13, D);
          break;
        case 'wide':
          for (i = 7; i <= 9; i++) {
            sym(i, 11, WHITE);
            sym(i, 12, WHITE);
            sym(i, 13, WHITE);
          }
          sym(6, 12, D);
          set(lx + look, 12, '#141014');
          set(rx + look, 12, '#141014');
          break;
        case 'happy':
          for (i = 7; i <= 9; i++) {
            sym(i, 12, sk[1]);
            sym(i, 13, sk[1]);
          }
          sym(7, 13, D);
          sym(8, 12, D);
          sym(9, 13, D);
          break;
        case 'dead':
          for (i = 7; i <= 9; i++) {
            sym(i, 12, sk[1]);
          }
          sym(7, 11, D);
          sym(9, 11, D);
          sym(8, 12, D);
          sym(7, 13, D);
          sym(9, 13, D);
          break;
        default:
          for (i = 7; i <= 9; i++) {
            sym(i, 12, WHITE);
            sym(i, 13, WHITE);
          }
          set(lx + look, 12, ir);
          set(lx + look, 13, '#141014');
          set(rx + look, 12, ir);
          set(rx + look, 13, '#141014');
      }
    }

    function nose() {
      set(11, 13, sk[0]);
      set(11, 14, sk[0]);
      set(11, 15, sk[0]);
      set(12, 15, sk[2]);
      set(12, 16, sk[2]);
      set(10, 17, D);
      set(11, 17, sk[2]);
      set(12, 17, sk[2]);
      set(13, 17, D);
      set(11, 16, sk[1]);
    }

    function mouth(kindM) {
      var pts = [];
      var add = function (x, y, c) {
        pts.push([x, y, c]);
      };
      var row = function (y, x0, x1, c) {
        for (var i = x0; i <= x1; i++) {
          add(i, y, c);
        }
      };
      switch (kindM) {
        case 'frown':
          row(20, 10, 11, D);
          add(9, 21, D);
          break;
        case 'smile':
          add(8, 19, D);
          add(9, 20, D);
          row(21, 10, 11, D);
          break;
        case 'grin':
          row(19, 8, 11, D);
          add(8, 20, D);
          row(20, 9, 11, WHITE);
          add(9, 21, D);
          row(21, 10, 11, D);
          add(7, 18, D);
          break;
        case 'evil':
          add(6, 18, D);
          row(19, 7, 11, D);
          add(7, 20, D);
          row(20, 8, 11, WHITE);
          add(9, 20, sk[2]);
          row(21, 8, 11, D);
          break;
        case 'grimace':
          row(19, 8, 11, D);
          add(8, 20, D);
          row(20, 9, 11, WHITE);
          add(10, 20, sk[0]);
          row(21, 8, 11, D);
          add(7, 21, D);
          break;
        case 'o':
          row(19, 10, 11, D);
          add(9, 20, D);
          row(20, 10, 11, MOUTH);
          add(9, 21, D);
          row(21, 10, 11, MOUTH);
          row(22, 10, 11, D);
          break;
        case 'yell':
          row(18, 9, 11, D);
          add(8, 19, D);
          row(19, 9, 11, WHITE);
          add(8, 20, D);
          row(20, 9, 11, MOUTH);
          add(8, 21, D);
          row(21, 9, 11, MOUTH);
          add(8, 22, D);
          add(9, 22, MOUTH);
          row(22, 10, 11, TONGUE);
          row(23, 9, 11, D);
          break;
        case 'tongue':
          row(20, 9, 11, D);
          break;
        default:
          row(20, 9, 11, D);
          row(21, 10, 11, sk[2]);
      }
      pts.forEach(function (p) {
        sym(p[0], p[1], p[2]);
      });
      if (kindM === 'tongue') {
        set(12, 21, TONGUE);
        set(13, 21, TONGUE);
        set(12, 22, TONGUE);
        set(13, 22, mix(TONGUE, '#000000', 0.25));
      }
      // Con mucho desgaste le falta un diente.
      if (dmg >= 4 && (kindM === 'grin' || kindM === 'evil' || kindM === 'grimace')) {
        set(13, 20, MOUTH);
      }
    }

    var tired = dmg >= 3;
    var faces = {
      idle: ['flat', 'open', 'flat'],
      pain: ['worried', 'shut', 'grimace'],
      angry: ['angry', 'narrow', 'frown'],
      evil: ['angry', 'narrow', 'evil'],
      shock: ['raised', 'wide', 'o'],
      yell: ['raised', 'open', 'yell'],
      win: ['raised', 'happy', 'grin'],
      dead: ['none', 'dead', 'tongue']
    };
    var f = faces[expr] || faces.idle;
    if (expr === 'idle' && tired) {
      f = ['worried', dmg >= 4 ? 'narrow' : 'open', 'frown'];
    }
    brows(f[0]);
    eyes(f[1]);
    nose();
    mouth(f[2]);

    // ---------- desgaste ----------
    if (expr !== 'dead' && expr !== 'win') {
      if (dmg >= 1) {
        set(17, 7, SWEAT[0]);
        set(17, 8, SWEAT[1]);
        set(16, 8, SWEAT[1]);
        set(17, 9, SWEAT[2]);
      }
      if (dmg >= 2) {
        for (var bi = 7; bi <= 9; bi++) {
          sym(bi, 14, mix(sk[2], BRUISE[1], 0.35));
        }
        set(6, 9, SWEAT[1]);
        set(6, 10, SWEAT[2]);
      }
      if (dmg >= 3) {
        // Moraton en el pomulo izquierdo.
        set(6, 16, BRUISE[0]);
        set(7, 16, BRUISE[1]);
        set(6, 17, BRUISE[1]);
        set(7, 17, BRUISE[2]);
        // Venda en la frente.
        for (var vx = 13; vx <= 18; vx++) {
          if (inHead(vx, 7)) {
            set(vx, 7, vx === 13 ? BANDAGE[1] : BANDAGE[0]);
          }
          if (inHead(vx, 8)) {
            set(vx, 8, vx === 15 || vx === 16 ? BANDAGE[2] : BANDAGE[1]);
          }
        }
      }
      if (dmg >= 4) {
        // Ojo morado (derecho) y aranazo en la frente.
        // Hinchado por debajo y por fuera; el parpado, apenas tenido.
        [[13, 14], [14, 14], [15, 14], [16, 14], [17, 14], [17, 13], [17, 12], [14, 15], [15, 15], [16, 15]].forEach(function (p) {
          set(p[0], p[1], p[1] === 15 || p[0] === 17 ? BRUISE[2] : BRUISE[1]);
        });
        [14, 15, 16].forEach(function (lx2) {
          if (get(lx2, 11) !== browC) {
            set(lx2, 11, mix(sk[2], BRUISE[1], 0.6));
          }
        });
        set(8, 7, SCRATCH);
        set(9, 8, SCRATCH);
        set(10, 9, SCRATCH);
        set(5, 18, SCRATCH);
        set(6, 19, SCRATCH);
      }
    }
    if (expr === 'win') {
      // Destellos de alegria.
      set(3, 6, '#fff3a8');
      set(2, 7, '#ffd43b');
      set(4, 7, '#ffd43b');
      set(3, 8, '#ffd43b');
      set(20, 4, '#fff3a8');
      set(21, 5, '#ffd43b');
    }

    // ---------- contorno ----------
    var out = px.slice();
    for (var oy = 0; oy < H; oy++) {
      for (var ox = 0; ox < W; ox++) {
        var cur = px[oy * W + ox];
        if (!cur || kind[oy * W + ox] === 'feat') {
          continue;
        }
        var empty = !get(ox - 1, oy) || !get(ox + 1, oy) || !get(ox, oy - 1) || !get(ox, oy + 1);
        if (empty) {
          out[oy * W + ox] = mix(cur, '#1a0f0a', 0.55);
        } else if (kind[oy * W + ox] === 'skin' && kindAt(ox, oy - 1) === 'hair') {
          // Sombra del pelo sobre la frente.
          out[oy * W + ox] = mix(cur, sk[3], 0.45);
        }
      }
    }
    if (expr === 'dead') {
      out = out.map(function (c2) { return c2 ? gray(c2) : c2; });
    }
    return out;
  }

  function svg(s, o) {
    var px = draw(s, o);
    var rects = [];
    for (var y = 0; y < H; y++) {
      var x = 0;
      while (x < W) {
        var c = px[y * W + x];
        if (!c) {
          x++;
          continue;
        }
        var x0 = x;
        while (x < W && px[y * W + x] === c) {
          x++;
        }
        rects.push('<rect x="' + x0 + '" y="' + y + '" width="' + (x - x0) + '" height="1" fill="' + c + '"/>');
      }
    }
    return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ' + W + ' ' + H + '" shape-rendering="crispEdges" aria-hidden="true">' + rects.join('') + '</svg>';
  }

  // Desgaste 0..4 segun las cartas en mano: la mano inicial (7) es limpia y
  // el tope es el limite de Piedad (o 25 sin limite).
  function damage(cards, max) {
    max = max > 7 ? max : 25;
    var f = (cards - 7) / (max - 7);
    return f <= 0 ? 0 : Math.min(4, Math.ceil(f * 4));
  }

  var api = { spec: spec, svg: svg, draw: draw, damage: damage, W: W, H: H, styles: STYLES, shapes: SHAPE_KEYS };
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
    return;
  }
  root.avalanchaAvatar = api;
  if (typeof document === 'undefined') {
    return;
  }

  // ---------- caras en la mesa ----------
  // Cada .seat-av[data-face] recibe su cara. La expresion vive aqui (no en
  // el HTML, que se redibuja con cada cambio): permanentes (eliminado, gana)
  // o pasajeras (~1.6 s) segun lo que paso entre una version y la siguiente.
  var mq = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;
  var specs = {};
  var cache = {};
  var react = {}; // asiento -> {expr, until}
  var glance = {}; // asiento -> {look, until}
  var prev = null; // {seats: {asiento: {cards, out}}, notice, play}

  // Cuanto dura cada reaccion (ms).
  var HOLD = { pain: 1700, angry: 1700, evil: 1500, shock: 1900, yell: 1700 };

  function faceSvg(name, o) {
    var key = name + '|' + o.expr + '|' + o.dmg + '|' + o.look;
    if (!cache[key]) {
      specs[name] = specs[name] || spec(name);
      cache[key] = svg(specs[name], o);
    }
    return cache[key];
  }

  function seatBox(av) {
    return av.closest('.opp, .me-seat');
  }

  function exprFor(av, seat, now) {
    var box = seatBox(av);
    if (box && box.classList.contains('is-out')) {
      return 'dead';
    }
    if (box && box.classList.contains('is-winner')) {
      return 'win';
    }
    var r = react[seat];
    return r && r.until > now ? r.expr : 'idle';
  }

  function paint(av, now) {
    var name = av.getAttribute('data-face') || '?';
    var seat = av.getAttribute('data-face-seat');
    var expr = exprFor(av, seat, now);
    var g = glance[seat];
    var look = expr === 'idle' && g && g.until > now ? g.look : 0;
    var dmg = damage(Number(av.getAttribute('data-face-cards')) || 0, Number(av.getAttribute('data-face-max')) || 0);
    var html = faceSvg(name, { expr: expr, dmg: dmg, look: look });
    var face = av.querySelector('.face');
    if (!face) {
      face = document.createElement('span');
      face.className = 'face';
      av.insertBefore(face, av.firstChild);
      av.classList.add('has-face');
    }
    if (face.getAttribute('data-k') !== html.length + expr + dmg + look) {
      face.innerHTML = html;
      face.setAttribute('data-k', html.length + expr + dmg + look);
      face.setAttribute('data-expr', expr);
    }
  }

  function paintAll() {
    var now = Date.now();
    var list = document.querySelectorAll('#board .seat-av[data-face]');
    for (var i = 0; i < list.length; i++) {
      paint(list[i], now);
    }
  }

  var timer = 0;
  function schedule() {
    clearTimeout(timer);
    var now = Date.now();
    var next = Infinity;
    Object.keys(react).forEach(function (k) {
      if (react[k].until > now) {
        next = Math.min(next, react[k].until);
      }
    });
    Object.keys(glance).forEach(function (k) {
      if (glance[k].until > now) {
        next = Math.min(next, glance[k].until);
      }
    });
    if (next < Infinity) {
      timer = setTimeout(function () {
        paintAll();
        schedule();
      }, next - now + 20);
    }
  }

  function feel(seat, expr) {
    if (seat == null || seat < 0) {
      return;
    }
    var cur = react[seat];
    var now = Date.now();
    // Una reaccion fuerte no la pisa otra mas floja que llega a la vez.
    var rank = { yell: 1, evil: 2, angry: 3, shock: 4, pain: 5 };
    if (cur && cur.until > now && (rank[cur.expr] || 0) > (rank[expr] || 0)) {
      return;
    }
    react[seat] = { expr: expr, until: now + (HOLD[expr] || 1600) };
  }

  // Que siente cada uno ante cada aviso: [el que lo provoca, el afectado].
  var NOTICE = {
    skip: ['evil', 'angry'],
    skip_all: ['evil', null],
    stack: ['evil', null],
    stack_taken: [null, 'pain'],
    roulette: ['evil', 'shock'],
    roulette_reveal: [null, 'pain'],
    swap: ['evil', 'shock'],
    accuse: ['evil', 'pain'],
    call_last: ['yell', null],
    eliminated: ['evil', null],
    out_of_turn: ['evil', null],
    discard_all: ['evil', null],
    color: ['evil', null],
    timeout: ['pain', null]
  };

  function read(b) {
    var st = { seats: {}, notice: '', play: '' };
    var list = b.querySelectorAll('.seat-av[data-face]');
    for (var i = 0; i < list.length; i++) {
      var av = list[i];
      var box = seatBox(av);
      st.seats[av.getAttribute('data-face-seat')] = {
        cards: Number(av.getAttribute('data-face-cards')) || 0,
        out: !!(box && box.classList.contains('is-out'))
      };
    }
    var n = b.querySelector('.notice[data-notice]');
    if (n) {
      st.notice = n.getAttribute('data-notice') + ':' + n.getAttribute('data-notice-kind');
      st.noticeKind = n.getAttribute('data-notice-kind');
      st.noticeActor = n.getAttribute('data-notice-actor');
      st.noticeSeat = n.getAttribute('data-notice-seat');
    }
    var meta = b.querySelector('#anim-meta');
    if (meta && meta.getAttribute('data-play-fresh') === 'true') {
      st.play = meta.getAttribute('data-play-seat') + ':' + meta.getAttribute('data-play-card');
      st.playSeat = meta.getAttribute('data-play-seat');
    }
    var top = b.querySelector('#discard-top');
    st.topWild = !!(top && top.classList.contains('c-wild'));
    return st;
  }

  function onBoard() {
    var b = document.getElementById('board');
    if (!b || !b.querySelector('.seat-av[data-face]')) {
      prev = null;
      react = {};
      return;
    }
    var st = read(b);
    if (prev) {
      // Aviso nuevo: el que lo provoca y el afectado reaccionan.
      if (st.notice && st.notice !== prev.notice) {
        var m = NOTICE[st.noticeKind];
        if (m) {
          if (m[0]) {
            feel(Number(st.noticeActor), m[0]);
          }
          if (m[1] && st.noticeSeat !== st.noticeActor) {
            feel(Number(st.noticeSeat), m[1]);
          }
        }
      }
      // Jugada nueva de un comodin: sonrisa malvada.
      if (st.play && st.play !== prev.play && st.topWild) {
        feel(Number(st.playSeat), 'evil');
      }
      // Le cayeron 2 o mas cartas de golpe: dolor (o espanto si son muchas).
      Object.keys(st.seats).forEach(function (k) {
        var a = prev.seats[k];
        var c = st.seats[k];
        if (a && !c.out && c.cards - a.cards >= 2) {
          feel(Number(k), c.cards - a.cards >= 8 ? 'shock' : 'pain');
        }
      });
    }
    prev = st;
    paintAll();
    schedule();
  }

  // Miradas de reojo en reposo, como quien vigila la mesa.
  function glanceTick() {
    setTimeout(glanceTick, 1400 + Math.random() * 1800);
    if (document.hidden || (mq && mq.matches)) {
      return;
    }
    var list = document.querySelectorAll('#board .seat-av[data-face]');
    if (!list.length) {
      return;
    }
    var av = list[Math.floor(Math.random() * list.length)];
    var seat = av.getAttribute('data-face-seat');
    glance[seat] = { look: Math.random() < 0.5 ? -1 : 1, until: Date.now() + 500 + Math.random() * 700 };
    paint(av, Date.now());
    schedule();
  }

  document.addEventListener('htmx:afterSwap', function (ev) {
    var id = ev.target && ev.target.id;
    if (id === 'app') {
      prev = null;
      react = {};
    }
    if (id === 'board' || id === 'app') {
      onBoard();
    }
  });
  document.addEventListener('htmx:historyRestore', function () {
    prev = null;
    react = {};
    onBoard();
  });
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', onBoard);
  } else {
    onBoard();
  }
  setTimeout(glanceTick, 1500);
})(this);
