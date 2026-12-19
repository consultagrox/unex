// Capa de particulas (three.js, WebGPU con respaldo WebGL2).
//
// Un lienzo fijo a pantalla completa, por encima de las cartas en vuelo y
// sin eventos de puntero. Las particulas se simulan en la CPU y se dibujan
// como instancias (una sola llamada de dibujo por tipo); el bucle solo
// corre mientras queda alguna viva. Lo carga fx.js bajo demanda.
//
// Coordenadas: pixeles CSS del viewport (las mismas que getBoundingClientRect),
// con una camara ortografica de y hacia abajo.
import * as THREE from '/static/vendor/three-0.187.0/three.webgpu.js';
import { Fn, uniform, uv, vec2, vec3, vec4, float, sin, cos, atan, length, mix, smoothstep } from '/static/vendor/three-0.187.0/three.tsl.js';

// Colores de asiento (los mismos que .zc-N en app.css).
const SEAT = ['#4dabf7', '#f06595', '#ff922b', '#9775fa', '#22b8cf', '#adb5bd'].map((c) => new THREE.Color(c));
const HOT = new THREE.Color('#ffd43b');
const RED = new THREE.Color('#ff3b1f');
const WHITE = new THREE.Color('#ffffff');
const CONFETTI = ['#ffd43b', '#ff6b6b', '#4dabf7', '#69db7c', '#f06595', '#9775fa', '#ff922b'].map((c) => new THREE.Color(c));

const rnd = (a, b) => a + Math.random() * (b - a);
const seatColor = (s) => SEAT[((Number(s) % SEAT.length) + SEAT.length) % SEAT.length] || WHITE;

// Mancha redonda y suave: chispas y brasas (con mezcla aditiva se ven como luz).
function glowTexture() {
  const c = document.createElement('canvas');
  c.width = c.height = 64;
  const g = c.getContext('2d');
  const r = g.createRadialGradient(32, 32, 0, 32, 32, 32);
  r.addColorStop(0, 'rgba(255,255,255,1)');
  r.addColorStop(0.35, 'rgba(255,255,255,0.75)');
  r.addColorStop(1, 'rgba(255,255,255,0)');
  g.fillStyle = r;
  g.fillRect(0, 0, 64, 64);
  const t = new THREE.CanvasTexture(c);
  t.colorSpace = THREE.SRGBColorSpace;
  return t;
}

// ---------- Tapete en remolino ----------
// Fondo de pantalla completa detras de la mesa: pintura verde que gira
// despacio y, con cada carta de una rafaga, se acelera y se calienta hacia
// naranja y oro; luego se enfria sola. Shader propio (TSL -> WGSL o GLSL),
// dibujado a media resolucion porque es suave por naturaleza.
const SWIRL_KEY = 'av-swirl';
const SWIRL_FRESH_MS = 15000;

function readSwirl() {
  try {
    const v = JSON.parse(sessionStorage.getItem(SWIRL_KEY) || 'null');
    return v && Date.now() - v.t < SWIRL_FRESH_MS && isFinite(v.phase) ? v : null;
  } catch (err) {
    return null;
  }
}

async function startSwirl() {
  const canvas = document.createElement('canvas');
  canvas.className = 'fx-swirl';
  canvas.setAttribute('aria-hidden', 'true');
  document.body.prepend(canvas);
  const renderer = new THREE.WebGPURenderer({ canvas, antialias: false });
  try {
    await renderer.init();
  } catch (err) {
    canvas.remove();
    throw err;
  }
  const scene = new THREE.Scene();
  const cam = new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1);
  const uT = uniform(0);
  const uHeat = uniform(0);
  const uAsp = uniform(1);
  // Humor: tinte del color activo (mid y light en lineal; uMix 0 = verde
  // del tapete) y presion del acumulado (0 a 1: mas giro y mas oscuro).
  const uMid = uniform(new THREE.Color(0.006, 0.2, 0.085));
  const uLight = uniform(new THREE.Color(0.009, 0.35, 0.15));
  const uPress = uniform(0);

  const paint = Fn(() => {
    const p = uv().sub(0.5).mul(vec2(uAsp, 1)).mul(2.4).toVar();
    const r = length(p).toVar();
    const a = atan(p.y, p.x).add(r.mul(float(1.8).add(uHeat.mul(2.6)).add(uPress.mul(1.4)))).sub(uT.mul(0.3)).toVar();
    p.assign(vec2(cos(a), sin(a)).mul(r));
    for (let i = 0; i < 4; i++) {
      const fy = 1.6 + i * 0.45;
      const fx = 1.9 + i * 0.35;
      p.addAssign(vec2(
        sin(p.y.mul(fy).add(uT.mul(0.5)).add(i)),
        cos(p.x.mul(fx).sub(uT.mul(0.42)).add(i * 1.3))
      ).mul(0.55 / (i + 1)));
    }
    const v = sin(p.x.mul(2.3).add(p.y.mul(1.7))).mul(0.5).add(0.5);
    const w = sin(length(p).mul(3.0).sub(uT)).mul(0.5).add(0.5);
    // Colores en lineal (los del tapete: #033621, #0c7d52, #17a06d).
    const dark = vec3(0.001, 0.037, 0.015);
    const mid = uMid;
    const light = uLight;
    const hot = mix(vec3(0.3, 0.02, 0.003), vec3(0.8, 0.32, 0.012), w);
    const c1 = mix(dark, mid, smoothstep(0.15, 0.85, v));
    const c2 = mix(c1, light, w.mul(v).mul(0.4));
    const c3 = mix(c2, hot, uHeat.mul(smoothstep(0.3, 0.9, v)).mul(0.6));
    // Presion: el acumulado oscurece los bordes y enciende un rojo sordo.
    const c4 = mix(c3, c3.mul(vec3(1.25, 0.55, 0.5)), uPress.mul(0.55));
    const vig = smoothstep(float(2.1).sub(uPress.mul(0.5)), 0.5, r).mul(0.6).add(0.4);
    return vec4(c4.mul(vig), 1);
  });
  const mat = new THREE.MeshBasicNodeMaterial();
  mat.colorNode = paint();
  scene.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), mat));

  const resize = () => {
    renderer.setPixelRatio(0.5);
    renderer.setSize(window.innerWidth, window.innerHeight, false);
    uAsp.value = window.innerWidth / Math.max(1, window.innerHeight);
  };
  resize();
  window.addEventListener('resize', resize);

  // Continuidad entre paginas (crear sala, entrar, volver a la portada): la
  // pagina anterior dejo su fase y calor en sessionStorage; se sigue desde
  // ahi como si el remolino no se hubiera detenido.
  // Colores del humor (lineal), el verde es el del tapete.
  const MOODS = {
    '': [[0.006, 0.2, 0.085], [0.009, 0.35, 0.15]],
    red: [[0.2, 0.018, 0.02], [0.42, 0.04, 0.035]],
    blue: [[0.008, 0.06, 0.24], [0.016, 0.15, 0.45]],
    yellow: [[0.22, 0.13, 0.004], [0.46, 0.3, 0.012]],
    green: [[0.006, 0.2, 0.085], [0.009, 0.35, 0.15]]
  };
  const moodNow = { mid: MOODS[''][0].slice(), light: MOODS[''][1].slice(), press: 0 };
  let moodWant = { mid: MOODS[''][0], light: MOODS[''][1], press: 0 };
  let heat = 0;
  let target = 0;
  let phase = Math.random() * 50;
  const prev = readSwirl();
  if (prev) {
    const gone = Math.max(0, (Date.now() - prev.t) / 1000);
    phase = prev.phase + gone * 0.22;
    heat = target = Math.max(0, prev.heat - gone * 0.3);
  }
  let last = performance.now();
  let acc = 0;
  const frame = (now) => {
    const dt = Math.min(0.1, (now - last) / 1000);
    last = now;
    target = Math.max(0, target - dt * 0.3);
    heat += (target - heat) * Math.min(1, dt * 5);
    // El humor cambia despacio (~1.5 s), como pintura que se mezcla.
    const k = Math.min(1, dt * 1.6);
    let moving = false;
    for (let i = 0; i < 3; i++) {
      const dm = moodWant.mid[i] - moodNow.mid[i];
      const dl = moodWant.light[i] - moodNow.light[i];
      moodNow.mid[i] += dm * k;
      moodNow.light[i] += dl * k;
      moving = moving || Math.abs(dm) > 0.002 || Math.abs(dl) > 0.002;
    }
    moodNow.press += (moodWant.press - moodNow.press) * k;
    uMid.value.setRGB(moodNow.mid[0], moodNow.mid[1], moodNow.mid[2]);
    uLight.value.setRGB(moodNow.light[0], moodNow.light[1], moodNow.light[2]);
    uPress.value = moodNow.press;
    phase += dt * (0.22 + heat * 2.4 + moodNow.press * 0.5);
    acc += dt;
    // En calma, ~20 fps bastan; caliente, cada cuadro.
    if (heat > 0.05 || moving || acc >= 0.05) {
      acc = 0;
      uT.value = phase;
      uHeat.value = heat;
      renderer.render(scene, cam);
    }
    requestAnimationFrame(frame);
  };
  renderer.render(scene, cam);
  document.documentElement.classList.add('has-swirl');
  requestAnimationFrame(frame);
  // Al salir, foto del ultimo cuadro (jpeg pequeno: se dibuja a media
  // resolucion) y fase: fx.js la pone de fondo en la pagina siguiente
  // mientras el remolino vuelve a arrancar.
  window.addEventListener('pagehide', () => {
    try {
      uT.value = phase;
      uHeat.value = heat;
      renderer.render(scene, cam);
      const img = canvas.toDataURL('image/jpeg', 0.82);
      sessionStorage.setItem(SWIRL_KEY, JSON.stringify({ t: Date.now(), phase, heat, img }));
    } catch (err) {
      // sin foto: la pagina siguiente arranca sobre el degradado del tapete
    }
  });
  return {
    heat(h) {
      target = Math.min(1, Math.max(target, h));
    },
    mood(color, press) {
      const m = MOODS[color] || MOODS[''];
      moodWant = { mid: m[0], light: m[1], press: Math.min(1, Math.max(0, press || 0)) };
    }
  };
}

export async function start() {
  const canvas = document.createElement('canvas');
  canvas.className = 'fx-layer';
  canvas.setAttribute('aria-hidden', 'true');
  document.body.appendChild(canvas);

  const renderer = new THREE.WebGPURenderer({ canvas, alpha: true, antialias: true });
  try {
    await renderer.init();
  } catch (err) {
    canvas.remove();
    throw err;
  }
  renderer.setClearColor(0x000000, 0);
  const scene = new THREE.Scene();
  const cam = new THREE.OrthographicCamera(0, 1, 0, 1, -100, 100);
  const resize = () => {
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(window.innerWidth, window.innerHeight, false);
    cam.right = window.innerWidth;
    cam.bottom = window.innerHeight;
    cam.updateProjectionMatrix();
  };
  resize();
  window.addEventListener('resize', resize);

  let swirl = null;
  try {
    swirl = await startSwirl();
  } catch (err) {
    swirl = null; // sin remolino: las particulas siguen
  }
  const warm = (h) => {
    if (swirl) {
      swirl.heat(h);
    }
  };

  const glow = glowTexture();
  const plane = new THREE.PlaneGeometry(1, 1);

  // pool: un InstancedMesh con su lista de particulas vivas.
  const pool = (cap, opts) => {
    const mat = new THREE.MeshBasicMaterial({
      transparent: true, depthWrite: false, depthTest: false, side: THREE.DoubleSide,
      blending: opts.additive ? THREE.AdditiveBlending : THREE.NormalBlending,
      map: opts.additive ? glow : null
    });
    const mesh = new THREE.InstancedMesh(plane, mat, cap);
    mesh.instanceMatrix.setUsage(THREE.DynamicDrawUsage);
    mesh.setColorAt(0, WHITE);
    mesh.instanceColor.setUsage(THREE.DynamicDrawUsage);
    mesh.frustumCulled = false;
    mesh.count = 0;
    mesh.renderOrder = opts.order || 0;
    scene.add(mesh);
    return { mesh, cap, ps: [] };
  };
  const sparks = pool(2400, { additive: true, order: 2 });
  const bits = pool(700, { additive: false, order: 1 });

  // Ondas expansivas: anillos aditivos con opacidad propia.
  const ringGeo = new THREE.RingGeometry(0.82, 1, 64);
  const rings = [];
  const ring = (x, y, r, color, life, width) => {
    const mat = new THREE.MeshBasicMaterial({ color, transparent: true, depthWrite: false, depthTest: false, blending: THREE.AdditiveBlending, side: THREE.DoubleSide });
    const m = new THREE.Mesh(width ? new THREE.RingGeometry(1 - width, 1, 64) : ringGeo, mat);
    m.position.set(x, y, 0);
    m.renderOrder = 3;
    m.scale.setScalar(1);
    scene.add(m);
    rings.push({ m, r, life, max: life, own: !!width });
  };

  const add = (p, list, opts) => {
    if (p.ps.length >= p.cap) {
      return;
    }
    p.ps.push(Object.assign({ x: 0, y: 0, vx: 0, vy: 0, g: 0, drag: 0, life: 1, max: 1, size: 4, rot: 0, vr: 0, flip: 0, vf: 0, w: 1, h: 1, color: WHITE, sway: 0 }, opts));
  };

  const mtx = new THREE.Matrix4();
  const pos = new THREE.Vector3();
  const quat = new THREE.Quaternion();
  const eul = new THREE.Euler();
  const scl = new THREE.Vector3();
  const col = new THREE.Color();
  let clock = 0;

  const stepPool = (p, dt, draw) => {
    const out = [];
    for (const q of p.ps) {
      q.life -= dt;
      if (q.life <= 0) {
        continue;
      }
      const k = Math.exp(-q.drag * dt);
      q.vx *= k;
      q.vy = q.vy * k + q.g * dt;
      if (q.sway) {
        q.vx += Math.sin(clock * 3 + q.flip) * q.sway * dt;
      }
      q.x += q.vx * dt;
      q.y += q.vy * dt;
      q.rot += q.vr * dt;
      q.flip += q.vf * dt;
      out.push(q);
    }
    p.ps = out;
    let i = 0;
    for (const q of out) {
      draw(q, i++);
    }
    p.mesh.count = i;
    p.mesh.instanceMatrix.needsUpdate = true;
    if (p.mesh.instanceColor) {
      p.mesh.instanceColor.needsUpdate = true;
    }
  };

  // Chispa: alargada en la direccion de su velocidad y apagandose.
  const drawSpark = (q, i) => {
    const t = q.life / q.max;
    const sp = Math.hypot(q.vx, q.vy);
    eul.set(0, 0, Math.atan2(q.vy, q.vx));
    quat.setFromEuler(eul);
    scl.set(q.size * (1.4 + sp * 0.025), q.size, 1);
    pos.set(q.x, q.y, 0);
    sparks.mesh.setMatrixAt(i, mtx.compose(pos, quat, scl));
    col.copy(q.color).multiplyScalar(Math.pow(t, 0.8) * 1.6);
    sparks.mesh.setColorAt(i, col);
  };

  // Trozo o confeti: rectangulo que gira y "voltea" (escala en x).
  const drawBit = (q, i) => {
    const t = q.life / q.max;
    const fade = t < 0.25 ? t / 0.25 : 1;
    eul.set(0, q.flip, q.rot);
    quat.setFromEuler(eul);
    scl.set(q.w * fade, q.h * fade, 1);
    pos.set(q.x, q.y, 0);
    bits.mesh.setMatrixAt(i, mtx.compose(pos, quat, scl));
    bits.mesh.setColorAt(i, q.color);
  };

  let running = false;
  let last = 0;
  const alive = () => sparks.ps.length || bits.ps.length || rings.length;
  const frame = (now) => {
    const dt = Math.min(0.05, Math.max(0, (now - last) / 1000));
    last = now;
    clock += dt;
    stepPool(sparks, dt, drawSpark);
    stepPool(bits, dt, drawBit);
    for (let i = rings.length - 1; i >= 0; i--) {
      const r = rings[i];
      r.life -= dt;
      if (r.life <= 0) {
        scene.remove(r.m);
        r.m.material.dispose();
        if (r.own) {
          r.m.geometry.dispose();
        }
        rings.splice(i, 1);
        continue;
      }
      const t = 1 - r.life / r.max;
      const e = 1 - Math.pow(1 - t, 3);
      r.m.scale.setScalar(8 + r.r * e);
      r.m.material.opacity = (1 - t) * 0.9;
    }
    renderer.render(scene, cam);
    if (alive()) {
      requestAnimationFrame(frame);
    } else {
      running = false;
      renderer.render(scene, cam); // deja el lienzo limpio
    }
  };
  const kick = () => {
    if (!running) {
      running = true;
      last = performance.now();
      requestAnimationFrame(frame);
    }
  };

  // Color de una chispa: el del asiento que se calienta (amarillo, rojo).
  const heatColor = (seat, h) => {
    const c = seatColor(seat).clone().lerp(HOT, Math.min(1, h * 1.3));
    if (h > 0.55) {
      c.lerp(RED, (h - 0.55) * 1.6 * Math.random());
    }
    return c;
  };

  const api = {
    swirl: !!swirl,
    backend: renderer.backend && renderer.backend.isWebGPUBackend ? 'webgpu' : 'webgl2',

    // land: una carta aterriza; chispas hacia arriba, mas y mas calientes
    // segun h (0 a 1, lo largo de la rafaga).
    land(x, y, seat, h) {
      h = Math.max(0, Math.min(1, h || 0));
      warm(0.15 + h * 0.65);
      const n = 6 + Math.round(h * 30);
      for (let i = 0; i < n; i++) {
        const a = -Math.PI / 2 + rnd(-0.85, 0.85) * Math.PI;
        const s = rnd(110, 230 + h * 520);
        const life = rnd(0.3, 0.55 + h * 0.4);
        add(sparks, null, {
          x: x + rnd(-10, 10), y: y + rnd(-6, 6), vx: Math.cos(a) * s, vy: Math.sin(a) * s,
          g: 900, drag: 2.2, size: rnd(2.5, 4.5 + h * 3), life, max: life, color: heatColor(seat, h)
        });
      }
      if (h > 0.3) {
        ring(x, y, 40 + h * 70, heatColor(seat, h), 0.35, 0.12);
      }
      kick();
    },

    // slam: golpe final de una rafaga larga; estallido en todas direcciones,
    // doble onda y brasas que suben.
    slam(x, y, h, seat) {
      h = Math.max(0, Math.min(1, h || 0));
      warm(1);
      const n = 90 + Math.round(h * 300);
      for (let i = 0; i < n; i++) {
        const a = rnd(0, Math.PI * 2);
        const s = rnd(180, 420 + h * 700);
        const life = rnd(0.45, 0.8 + h * 0.6);
        add(sparks, null, {
          x, y, vx: Math.cos(a) * s, vy: Math.sin(a) * s, g: 500, drag: 2.6,
          size: rnd(3, 6 + h * 4), life, max: life, color: heatColor(seat, 0.5 + h * 0.5)
        });
      }
      for (let i = 0; i < 24 + h * 40; i++) {
        const life = rnd(0.9, 1.6);
        add(sparks, null, {
          x: x + rnd(-30, 30), y: y + rnd(-20, 20), vx: rnd(-40, 40), vy: rnd(-160, -60), g: -40, drag: 1.2,
          size: rnd(3, 6), life, max: life, color: HOT.clone().lerp(RED, Math.random() * h)
        });
      }
      ring(x, y, 160 + h * 260, WHITE.clone().lerp(HOT, 0.4), 0.55, 0.08);
      ring(x, y, 110 + h * 160, heatColor(seat, h), 0.7, 0.22);
      kick();
    },

    // shatter: eliminado; la ficha se parte en trozos que caen y se apagan.
    shatter(rect, seat) {
      const base = seatColor(seat);
      const cx = rect.left + rect.width / 2;
      const cy = rect.top + rect.height / 2;
      for (let i = 0; i < 34; i++) {
        const life = rnd(1.0, 1.7);
        const c = base.clone().lerp(new THREE.Color('#212529'), rnd(0, 0.7));
        add(bits, null, {
          x: rect.left + rnd(0, rect.width), y: rect.top + rnd(0, rect.height),
          vx: rnd(-260, 260), vy: rnd(-420, -80), g: 1300, drag: 0.6,
          w: rnd(6, 16), h: rnd(5, 13), rot: rnd(0, 6), vr: rnd(-12, 12), flip: rnd(0, 6), vf: rnd(-10, 10),
          life, max: life, color: c
        });
      }
      for (let i = 0; i < 60; i++) {
        const a = rnd(0, Math.PI * 2);
        const s = rnd(120, 520);
        const life = rnd(0.35, 0.8);
        add(sparks, null, {
          x: cx, y: cy, vx: Math.cos(a) * s, vy: Math.sin(a) * s, g: 600, drag: 2.5,
          size: rnd(2.5, 5), life, max: life, color: Math.random() < 0.6 ? RED.clone() : base.clone()
        });
      }
      ring(cx, cy, 120, RED.clone(), 0.5, 0.15);
      kick();
    },

    // mood: tinte del color activo ('' = tapete) y presion del acumulado.
    mood(color, press) {
      if (swirl) {
        swirl.mood(color, press);
      }
    },
    // heat: calienta el tapete (0 a 1) sin particulas.
    heat(h) {
      warm(h);
    },

    // firework: fuego artificial de victoria; esfera lenta de chispas que
    // cae despacio, con colores que van rotando segun i.
    firework(x, y, i) {
      const pal = [HOT, WHITE, SEAT[1], SEAT[0], SEAT[2], SEAT[3]];
      const a1 = pal[(i || 0) % pal.length];
      const a2 = pal[((i || 0) + 2) % pal.length];
      for (let k = 0; k < 170; k++) {
        const a = rnd(0, Math.PI * 2);
        const sp = rnd(140, 430) * (k % 3 ? 1 : 0.55);
        const life = rnd(1.0, 1.9);
        add(sparks, null, {
          x, y, vx: Math.cos(a) * sp, vy: Math.sin(a) * sp, g: 140, drag: 1.5,
          size: rnd(3, 6), life, max: life, color: (k % 2 ? a1 : a2).clone()
        });
      }
      ring(x, y, 150, a1.clone(), 0.6, 0.1);
      warm(1);
      kick();
    },

    // confetti: victoria; dos canones desde abajo y lluvia desde arriba.
    confetti() {
      const W = window.innerWidth;
      const H = window.innerHeight;
      const piece = (o) => {
        const life = rnd(3.2, 4.6);
        add(bits, null, Object.assign({
          g: 380, drag: 1.1, w: rnd(7, 12), h: rnd(4, 7), rot: rnd(0, 6), vr: rnd(-8, 8),
          flip: rnd(0, 6), vf: rnd(-14, 14), sway: rnd(40, 120), life, max: life,
          color: CONFETTI[Math.floor(Math.random() * CONFETTI.length)]
        }, o));
      };
      for (let i = 0; i < 110; i++) {
        piece({ x: rnd(-10, 30), y: H + 10, vx: rnd(250, 700), vy: rnd(-1250, -700) });
        piece({ x: W - rnd(-10, 30), y: H + 10, vx: -rnd(250, 700), vy: rnd(-1250, -700) });
      }
      for (let i = 0; i < 160; i++) {
        piece({ x: rnd(0, W), y: rnd(-260, -10), vx: rnd(-40, 40), vy: rnd(60, 180), g: 120 });
      }
      kick();
    }
  };
  return api;
}
