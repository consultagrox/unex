"""Musica arcade de UNOX: electro rapido y saltarin para la mesa, la cuenta
atras y la portada (bombo en negras, bajo a contratiempo, arpegios,
acordes supersaw y una melodia chiptune propia).

Todo es sintesis por codigo (numpy + scipy, sin modelos ni muestras de
terceros) y las melodias son originales. Cada pieza sale como un bucle
exacto de 32 compases: la cola (reverb y ecos) se suma al comienzo, asi
que al repetirse no hay corte.

    python tools/sonidos/gen_arcade.py <carpeta_wav> [pieza ...]
    tools/sonidos/codificar_bucle.sh <carpeta_wav> web/static/audio
"""
import os
import sys
import wave

import numpy as np
from scipy.signal import butter, lfilter, sosfilt

SR = 44100
RNG = np.random.default_rng(2026)

NOTE = {"C": 0, "C#": 1, "Db": 1, "D": 2, "D#": 3, "Eb": 3, "E": 4, "F": 5, "F#": 6, "Gb": 6,
        "G": 7, "G#": 8, "Ab": 8, "A": 9, "A#": 10, "Bb": 10, "B": 11}


def midi(name):
    """'A4' -> 69."""
    p, o = name[:-1], int(name[-1])
    return 12 * (o + 1) + NOTE[p]


def hz(m):
    return 440.0 * 2 ** ((m - 69) / 12)


# ---------------------------------------------------------------- osciladores

def _blep(t, dt):
    out = np.zeros_like(t)
    a = t < dt
    x = t[a] / dt[a]
    out[a] = x + x - x * x - 1
    b = t > 1 - dt
    x = (t[b] - 1) / dt[b]
    out[b] = x * x + x + x + 1
    return out


def phase_of(f, n, ph0=0.0):
    f = np.broadcast_to(np.asarray(f, dtype=float), (n,))
    ph = (ph0 + np.cumsum(f) / SR) % 1.0
    return ph, f / SR


def saw(f, n, ph0=0.0):
    ph, dt = phase_of(f, n, ph0)
    return 2 * ph - 1 - _blep(ph, dt)


def pulse(f, n, duty=0.5, ph0=0.0):
    ph, dt = phase_of(f, n, ph0)
    ph2 = (ph + (1 - duty)) % 1.0
    s1 = 2 * ph - 1 - _blep(ph, dt)
    s2 = 2 * ph2 - 1 - _blep(ph2, dt)
    return (s1 - s2) * 0.5


def tri(f, n, ph0=0.0):
    ph, _ = phase_of(f, n, ph0)
    return 1 - 4 * np.abs(ph - 0.5)


def adsr(n, a=0.003, d=0.1, s=0.6, r=0.05):
    """Envolvente de n muestras con relajo dentro de n."""
    t = np.arange(n) / SR
    nr = max(1, int(r * SR))
    e = np.where(t < a, t / a, s + (1 - s) * np.exp(-(t - a) / max(d, 1e-4)))
    rel = np.ones(n)
    if n > nr:
        rel[-nr:] = np.linspace(1, 0, nr)
    else:
        rel[:] = np.linspace(1, 0, n)
    return e * rel


def lp(x, fc, order=2):
    sos = butter(order, min(fc, SR * 0.45) / (SR / 2), btype="low", output="sos")
    return sosfilt(sos, x)


def hp(x, fc, order=2):
    sos = butter(order, fc / (SR / 2), btype="high", output="sos")
    return sosfilt(sos, x)


def bp(x, lo, hi, order=2):
    sos = butter(order, [lo / (SR / 2), hi / (SR / 2)], btype="band", output="sos")
    return sosfilt(sos, x)


def noise(n):
    return RNG.uniform(-1, 1, n)


# ----------------------------------------------------------------- bateria

def kick(punch=1.0):
    n = int(0.32 * SR)
    t = np.arange(n) / SR
    f = 46 + 125 * np.exp(-t / 0.032) * punch
    x = np.sin(2 * np.pi * np.cumsum(f) / SR) * np.exp(-t / 0.2)
    click = hp(noise(n), 3000) * np.exp(-t / 0.004) * 0.35
    return np.tanh(1.6 * (x + click)) * 0.95


def clap():
    n = int(0.28 * SR)
    t = np.arange(n) / SR
    env = np.exp(-t / 0.09)
    for off in (0.0, 0.011, 0.022):
        k = int(off * SR)
        burst = np.zeros(n)
        burst[k:k + int(0.008 * SR)] = 1.0
        env = env + burst * 0.6
    x = bp(noise(n), 900, 5200) * env * 0.7
    tone = np.sin(2 * np.pi * 185 * t) * np.exp(-t / 0.05) * 0.35
    return x + tone


def hat(open_=False):
    n = int((0.22 if open_ else 0.05) * SR)
    t = np.arange(n) / SR
    x = hp(noise(n), 7500, 4) * np.exp(-t / (0.09 if open_ else 0.014))
    return x * (0.35 if open_ else 0.3)


def crash():
    n = int(1.6 * SR)
    t = np.arange(n) / SR
    return hp(noise(n), 4500, 2) * np.exp(-t / 0.55) * 0.28


def riser(beats, bpm):
    n = int(beats * 60 / bpm * SR)
    t = np.linspace(0, 1, n)
    x = noise(n)
    lo = hp(x, 400) * t ** 2
    hi = hp(x, 4000) * t ** 3
    return (lo * 0.12 + hi * 0.2)


def tick():
    n = int(0.03 * SR)
    t = np.arange(n) / SR
    return np.sin(2 * np.pi * 2400 * t) * np.exp(-t / 0.006) * 0.25


# -------------------------------------------------------------- instrumentos

def bass_note(m, dur, cutoff=1100):
    n = int(dur * SR)
    f = hz(m)
    x = saw(f, n) * 0.6 + pulse(f, n, 0.5) * 0.25 + np.sin(2 * np.pi * f * np.arange(n) / SR) * 0.55
    x = lp(x, cutoff, 2)
    return np.tanh(1.4 * x) * adsr(n, 0.002, 0.12, 0.55, 0.02) * 0.6


def supersaw(ms, dur, cutoff=5200, voices=7, detune=0.22, att=0.004, rel=0.12):
    n = int(dur * SR)
    left = np.zeros(n)
    right = np.zeros(n)
    for m in ms:
        for v in range(voices):
            d = (v - (voices - 1) / 2) / ((voices - 1) / 2) * detune
            x = saw(hz(m + d), n, RNG.random())
            pan = 0.5 + 0.45 * ((v % 2) * 2 - 1) * abs(d) / detune
            left += x * (1 - pan)
            right += x * pan
    env = adsr(n, att, 0.25, 0.75, rel)
    g = 0.42 / (len(ms) * voices) ** 0.5
    return lp(left, cutoff) * env * g, lp(right, cutoff) * env * g


def lead_note(m, dur, duty=0.25, vib=True, glide_from=None):
    n = int(dur * SR)
    t = np.arange(n) / SR
    f = np.full(n, hz(m))
    if glide_from is not None:
        g = np.exp(-t / 0.025)
        f = hz(m) * (2 ** ((glide_from - m) / 12)) ** g
    if vib:
        f = f * (1 + 0.006 * np.sin(2 * np.pi * 5.8 * t) * np.clip((t - 0.12) / 0.1, 0, 1))
    x = pulse(f, n, duty) * 0.55 + saw(f * 1.004, n) * 0.25
    x = lp(x, 6500)
    return x * adsr(n, 0.003, 0.18, 0.7, 0.03) * 0.42


def arp_note(m, dur):
    n = int(dur * SR)
    x = pulse(hz(m), n, 0.125) * 0.5 + tri(hz(m) * 2, n) * 0.3
    t = np.arange(n) / SR
    return lp(x, 5000) * np.exp(-t / 0.07) * 0.3


# --------------------------------------------------------------- mezcla

class Mix:
    def __init__(self, seconds):
        self.n = int(seconds * SR)
        self.buses = {}

    def bus(self, name):
        if name not in self.buses:
            self.buses[name] = np.zeros((2, self.n))
        return self.buses[name]

    def add(self, name, t0, x, pan=0.5, gain=1.0, right=None):
        b = self.bus(name)
        i = int(round(t0 * SR))
        if i >= self.n:
            return
        if right is None:
            l, r = x * (1 - pan) * 2 ** 0.5, x * pan * 2 ** 0.5
        else:
            l, r = x, right
        k = min(len(l), self.n - i)
        b[0, i:i + k] += l[:k] * gain
        b[1, i:i + k] += r[:k] * gain


def comb(x, d, g):
    y = np.copy(x)
    for k in range(d, len(x), d):
        e = min(k + d, len(x))
        y[k:e] += g * y[k - d:e - d]
    return y


def reverb(st, mix=0.18):
    out = np.zeros_like(st)
    for ch in (0, 1):
        x = st[ch]
        acc = np.zeros_like(x)
        for d, g in ((1557, 0.78), (1617, 0.77), (1491, 0.79), (1422, 0.8)):
            acc += comb(x, d + ch * 23, g)
        acc = lp(hp(acc, 250), 6000) / 4
        out[ch] = x + acc * mix
    return out


def delay(st, secs, fb=0.35, mix=0.28, taps=4):
    d = int(secs * SR)
    out = np.copy(st)
    for k in range(1, taps + 1):
        g = mix * fb ** (k - 1)
        src = 0 if k % 2 else 1  # ping-pong
        dst = 1 - src
        out[dst, k * d:] += st[src, :-k * d] * g if k * d < st.shape[1] else 0
    return out


def sidechain(n, beat, depth=0.55, rel=0.11):
    t = (np.arange(n) / SR) % beat
    return 1 - depth * np.exp(-t / rel)


# ------------------------------------------------------------ composicion

def parse_line(bars):
    """Melodia en notacion de semicorcheas: 'A4 . C5 -' = nota, liga, nota,
    silencio. Devuelve [(paso, largo_en_pasos, midi)]."""
    toks = " ".join(bars).split()
    out = []
    cur = None
    for i, tk in enumerate(toks):
        if tk == ".":
            if cur:
                cur[1] += 1
            continue
        if cur:
            out.append(tuple(cur))
            cur = None
        if tk != "-":
            cur = [i, 1, midi(tk)]
    if cur:
        out.append(tuple(cur))
    return out


def chord_tones(root, q):
    third = 3 if q == "m" else 4
    return [root, root + third, root + 7]


def render(song):
    bpm = song["bpm"]
    beat = 60 / bpm
    st16 = beat / 4
    bars = 32
    loop = bars * 4 * beat
    tail = 4.0
    mx = Mix(loop + tail)
    prog = song["prog"]  # 4 acordes (raiz midi, calidad), uno por compas
    sections = ["A", "B", "C", "D"]  # 8 compases cada una

    K, C, HC, HO, CR = kick(song.get("punch", 1.0)), clap(), hat(), hat(True), crash()
    lead_a = parse_line(song["lead_a"])
    lead_b = parse_line(song["lead_b"])

    for bar in range(bars):
        sec = sections[bar // 8]
        t0 = bar * 4 * beat
        root, q = prog[bar % 4]
        tones = chord_tones(root, q)
        last_bar = bar % 8 == 7
        # Bateria: bombo en negras siempre (en C se aligera el clap).
        for b in range(4):
            mx.add("drums", t0 + b * beat, K, 0.5, 1.0)
        for b in (1, 3):
            if sec != "C" or b == 3:
                mx.add("drums", t0 + b * beat, C, 0.52, 0.8)
        for s in range(16):
            ts = t0 + s * st16
            if s % 4 == 2:
                mx.add("drums", ts, HO if sec in "BD" else HC, 0.62, 0.9)
            elif sec in "AD" or s % 2 == 0:
                mx.add("drums", ts, HC, 0.62, 0.55 if s % 2 else 0.4)
            if song.get("ticks") and s % 2 == 1:
                mx.add("drums", ts, tick(), 0.3, 0.8)
        if last_bar and bar != bars - 1:
            for s in (12, 13, 14, 15):  # redoble de clap hacia la seccion
                mx.add("drums", t0 + s * st16, C, 0.5, 0.35 + 0.12 * (s - 12))
        if bar == bars - 1:  # redoble final que vuelve al comienzo
            for s in range(8, 16):
                mx.add("drums", t0 + s * st16, C, 0.5, 0.25 + 0.06 * (s - 8))
            mx.add("fx", t0 + 2 * beat, riser(2, bpm), 0.5, 1.0)
        if bar % 8 == 0:
            mx.add("fx", t0, CR, 0.55, 1.0 if bar else 0.7)
        if bar % 8 == 6 and sec in "BC":
            mx.add("fx", t0, riser(8, bpm), 0.5, 1.0)

        # Bajo: corcheas a contratiempo con salto de octava (o rodando).
        broot = root - 24 if root - 24 >= 28 else root - 12
        for s in range(0, 16, 2):
            if song.get("bass") == "roll":
                m = broot + (12 if s % 4 == 2 else 0)
                mx.add("bass", t0 + s * st16, bass_note(m, st16 * 2 * 0.95), 0.5, 1.0)
            else:
                if s % 4 == 2:
                    mx.add("bass", t0 + s * st16, bass_note(broot + 12 * (s % 8 == 6), st16 * 2 * 0.9), 0.5, 1.0)
                elif s == 0:
                    mx.add("bass", t0, bass_note(broot, st16 * 1.6), 0.5, 0.8)

        # Arpegio en semicorcheas (todas las secciones menos el comienzo de D).
        pat = song.get("arp", [0, 1, 2, 3, 2, 1, 0, 2])
        up = [tones[0] + 12, tones[1] + 12, tones[2] + 12, tones[0] + 24]
        if sec != "D" or bar % 8 >= 4:
            for s in range(16):
                m = up[pat[s % len(pat)] % 4]
                mx.add("arp", t0 + s * st16, arp_note(m, st16 * 0.9), 0.3 if s % 2 else 0.7, 0.9 if sec == "C" else 0.6)

        # Acordes: stabs en A y C, colchon en B y D.
        cm = [m + 12 for m in tones] + [tones[0] + 24]
        if sec in "AC":
            for s in song.get("stabs", (0, 3, 6, 10, 12)):
                l, r = supersaw(cm, st16 * 1.5, cutoff=3800, rel=0.05)
                mx.add("chords", t0 + s * st16, l, right=r, gain=0.9)
        else:
            l, r = supersaw(cm, 4 * beat, cutoff=5200, att=0.01, rel=0.2)
            mx.add("chords", t0, l, right=r, gain=1.0)

        # Melodia: A en la seccion A y C (una octava abajo), B en B y D.
        line = lead_a if sec in "AC" else lead_b
        bar_in = bar % 8
        prev = None
        for (s, ln, m) in line:
            if s // 16 != bar_in:
                prev = m
                continue
            ts = t0 + (s % 16) * st16
            mm = m - 12 if sec == "C" else m
            note = lead_note(mm, ln * st16 * 0.95, song.get("duty", 0.25),
                             glide_from=(prev - 12 if sec == "C" else prev) if prev and abs(prev - m) <= 2 and song.get("glide") else None)
            mx.add("lead", ts, note, 0.5, 0.9 if sec == "C" else 1.0)
            if sec == "D":  # doblada una octava arriba en el climax
                mx.add("lead", ts, lead_note(mm + 12, ln * st16 * 0.95, 0.5, vib=False), 0.5, 0.35)
            prev = m

    n = mx.n
    sc = sidechain(n, beat, 0.6, beat * 0.28)
    out = np.zeros((2, n))
    # Balance base (medido: bombo y bajo al frente, melodia clara, arpegio
    # de fondo); cada pieza lo ajusta con vol.
    base = {"drums": 0.7, "bass": 2.2, "lead": 2.0, "arp": 2.4, "chords": 1.15, "fx": 1.6}
    vol = song.get("vol", {})
    for name, b in mx.buses.items():
        g = base.get(name, 1.0) * vol.get(name, 1.0)
        if name in ("chords", "bass", "arp"):
            b = b * sc
        if name == "lead":
            b = delay(b, st16 * 3, 0.35, 0.3)
        if name in ("chords", "lead", "arp"):
            b = reverb(b, 0.22)
        out += b * g
    out = hp(out, 28)
    # Bucle exacto: la cola se suma al comienzo.
    L = int(round(loop * SR))
    body = out[:, :L].copy()
    rest = out[:, L:]
    body[:, :rest.shape[1]] += rest
    peak = np.max(np.abs(body))
    body = np.tanh(1.3 * body / peak) / np.tanh(1.3) * 0.9
    return body


def write_wav(path, st):
    x = np.clip(st.T, -1, 1)
    data = (x * 32767).astype("<i2").tobytes()
    with wave.open(path, "wb") as w:
        w.setnchannels(2)
        w.setsampwidth(2)
        w.setframerate(SR)
        w.writeframes(data)


# ------------------------------------------------------------------ piezas

SONGS = {
    # Mesa 1: "Salto neon" - La menor, 145 bpm.
    "mesa_h": dict(
        bpm=145, prog=[(midi("A3"), "m"), (midi("F3"), ""), (midi("C3"), ""), (midi("G3"), "")],
        glide=True,
        lead_a=[
            "A4 . C5 . E5 . A5 . G5 . E5 . C5 . D5 .",
            "E5 . . . C5 . A4 . - - C5 . F5 . E5 .",
            "E5 . G5 . C6 . . . B5 . G5 . E5 . D5 .",
            "D5 . . . B4 . G4 . A4 . B4 . D5 . . .",
            "A5 . . . G5 . E5 . A5 . . . G5 . E5 .",
            "F5 . E5 . C5 . A4 . C5 . . . F5 . . .",
            "G5 . E5 . C5 . E5 . G5 . C6 . . . . .",
            "B5 . . . A5 . G5 . D5 . . . - - - -",
        ],
        lead_b=[
            "E5 . E5 . A5 . E5 . C6 . B5 . A5 . E5 .",
            "F5 . A5 . C6 . A5 . F5 . . . E5 . F5 .",
            "G5 . . . E5 . G5 . C6 . . . D6 . E6 .",
            "D6 . . . B5 . . . G5 . A5 . B5 . . .",
            "C6 . B5 . A5 . E5 . A5 . B5 . C6 . E6 .",
            "D6 . C6 . A5 . F5 . A5 . C6 . F6 . . .",
            "E6 . D6 . C6 . G5 . E5 . G5 . C6 . D6 .",
            "B5 . . . . . G5 . A5 . . . . . . .",
        ],
        vol={"lead": 0.9, "arp": 0.8},
    ),
    # Mesa 2: "Turbo cubo" - Mi menor, 152 bpm, bajo rodante y pulso fino.
    "mesa_i": dict(
        bpm=152, prog=[(midi("E3"), "m"), (midi("C3"), ""), (midi("G3"), ""), (midi("D3"), "")],
        bass="roll", duty=0.125, arp=[0, 2, 1, 3, 0, 2, 3, 1], stabs=(0, 2, 6, 8, 11, 14),
        lead_a=[
            "E5 . B4 . E5 . G5 . F#5 . E5 . B4 . . .",
            "C5 . E5 . G5 . E5 . C6 . . . B5 . G5 .",
            "D5 . G5 . B5 . G5 . D6 . . . B5 . A5 .",
            "A5 . . . F#5 . D5 . F#5 . A5 . D6 . . .",
            "E6 . . . B5 . G5 . E5 . G5 . B5 . E6 .",
            "C6 . . . G5 . E5 . C5 . E5 . G5 . C6 .",
            "B5 . A5 . G5 . D5 . G5 . A5 . B5 . D6 .",
            "F#5 . . . . . A5 . D5 . . . - - - -",
        ],
        lead_b=[
            "G5 . G5 . F#5 . E5 . B5 . . . A5 . G5 .",
            "E5 . . . G5 . C6 . B5 . A5 . G5 . E5 .",
            "D5 . G5 . A5 . B5 . D6 . B5 . A5 . G5 .",
            "F#5 . . . A5 . . . D6 . C6 . A5 . F#5 .",
            "G5 . B5 . E6 . B5 . G5 . B5 . E6 . G6 .",
            "E6 . . . C6 . G5 . E6 . . . G6 . . .",
            "D6 . B5 . G5 . B5 . D6 . G6 . F#6 . D6 .",
            "E6 . . . . . . . - - B5 . D6 . E6 .",
        ],
        vol={"lead": 1.0, "arp": 0.9, "bass": 0.9},
    ),
    # Cuenta atras: "Ultimo salto" - Re menor, 172 bpm, con tic-tac.
    "urgente_c": dict(
        bpm=172, punch=1.15, ticks=True, prog=[(midi("D3"), "m"), (midi("Bb2"), ""), (midi("C3"), ""), (midi("A2"), "")],
        bass="roll", arp=[0, 1, 2, 3, 0, 1, 2, 3], stabs=(0, 3, 6, 8, 11, 14),
        lead_a=[
            "D5 . F5 . A5 . D6 . A5 . F5 . D5 . A4 .",
            "Bb4 . D5 . F5 . Bb5 . F5 . D5 . Bb4 . D5 .",
            "C5 . E5 . G5 . C6 . G5 . E5 . C5 . E5 .",
            "A4 . C#5 . E5 . A5 . . . G5 . F5 . E5 .",
            "D6 . . . A5 . . . F5 . A5 . D6 . F6 .",
            "D6 . . . Bb5 . . . F5 . Bb5 . D6 . F6 .",
            "E6 . . . C6 . . . G5 . C6 . E6 . G6 .",
            "E6 . C#6 . A5 . E5 . C#5 . E5 . A5 . C#6 .",
        ],
        lead_b=[
            "A5 . A5 . D6 . A5 . F6 . E6 . D6 . A5 .",
            "Bb5 . D6 . F6 . D6 . Bb5 . A5 . G5 . F5 .",
            "G5 . C6 . E6 . G6 . E6 . C6 . G5 . E5 .",
            "A5 . . . C#6 . . . E6 . . . A6 . . .",
            "F6 . E6 . D6 . A5 . D6 . E6 . F6 . A6 .",
            "F6 . E6 . D6 . Bb5 . D6 . E6 . F6 . Bb6 .",
            "G6 . F6 . E6 . C6 . E6 . F6 . G6 . C6 .",
            "A6 . . . E6 . . . C#6 . . . A5 . . .",
        ],
        vol={"lead": 0.85, "drums": 1.05},
    ),
    # Portada: "Cubo feliz" - Do mayor, 132 bpm, mas abierta y alegre.
    "portada_c": dict(
        bpm=132, prog=[(midi("C3"), ""), (midi("G3"), ""), (midi("A3"), "m"), (midi("F3"), "")],
        glide=True, duty=0.5, stabs=(0, 3, 6, 8, 12),
        lead_a=[
            "E5 . G5 . C6 . . . B5 . G5 . E5 . G5 .",
            "D5 . . . G5 . B5 . D6 . . . B5 . G5 .",
            "A5 . . . E5 . A5 . C6 . B5 . A5 . E5 .",
            "F5 . . . A5 . C6 . A5 . . . G5 . F5 .",
            "E5 . G5 . C6 . E6 . D6 . C6 . G5 . E5 .",
            "D5 . G5 . B5 . D6 . C6 . B5 . G5 . . .",
            "A5 . C6 . E6 . . . D6 . C6 . A5 . . .",
            "F5 . A5 . C6 . F6 . E6 . . . - - - -",
        ],
        lead_b=[
            "G5 . . . C6 . . . E6 . D6 . C6 . G5 .",
            "B5 . . . D6 . . . G6 . F6 . D6 . B5 .",
            "C6 . . . E6 . . . A6 . G6 . E6 . C6 .",
            "A5 . C6 . F6 . . . E6 . D6 . C6 . A5 .",
            "G5 . C6 . E6 . G6 . E6 . C6 . E6 . G6 .",
            "G6 . F6 . D6 . B5 . D6 . F6 . G6 . . .",
            "A6 . G6 . E6 . C6 . E6 . G6 . A6 . . .",
            "F6 . . . E6 . D6 . C6 . . . . . . .",
        ],
        vol={"lead": 0.9, "arp": 0.9},
    ),
}


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else "out_arcade"
    only = sys.argv[2:] or list(SONGS)
    os.makedirs(out, exist_ok=True)
    for name in only:
        st = render(SONGS[name])
        write_wav(os.path.join(out, name + ".wav"), st)
        print(name, f"{st.shape[1] / SR:.1f}s")


if __name__ == "__main__":
    main()
