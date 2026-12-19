"""Sintetiza los efectos de sonido de Avalancha (WAV mono 44.1 kHz).

Uso: python tools/sonidos/sintetizar.py <carpeta_salida>
Requiere numpy y scipy. Todo es sintesis por codigo (sin modelos ni
muestras de terceros): reproducible y sin licencias que cuidar. Luego
codificar a MP3 con tools/sonidos/codificar.sh.
"""
import os
import sys
import wave

import numpy as np
from scipy.signal import butter, lfilter

SR = 44100
RNG = np.random.default_rng(7)


def t_of(dur):
    return np.arange(int(SR * dur)) / SR


def env(n, a=0.005, d=0.1, s=0.0, r=0.05, sus=0.0):
    """ADSR en muestras: ataque a, caida d hasta s, sostenido sus, relajo r (s)."""
    parts = [
        np.linspace(0, 1, max(1, int(SR * a)), endpoint=False),
        np.linspace(1, s, max(1, int(SR * d)), endpoint=False),
        np.full(int(SR * sus), s),
        np.linspace(s, 0, max(1, int(SR * r))),
    ]
    e = np.concatenate(parts)
    out = np.zeros(n)
    m = min(n, len(e))
    out[:m] = e[:m]
    return out


def expdecay(n, tau):
    return np.exp(-np.arange(n) / (SR * tau))


def tone(freq, dur, kind="sine", tau=None, a=0.004, harm=None):
    """Tono con frecuencia fija o glissando (freq = (f0, f1))."""
    t = t_of(dur)
    if isinstance(freq, tuple):
        f = np.geomspace(freq[0], freq[1], len(t))
    else:
        f = np.full(len(t), float(freq))
    ph = 2 * np.pi * np.cumsum(f) / SR
    if kind == "sine":
        x = np.sin(ph)
    elif kind == "tri":
        x = 2 / np.pi * np.arcsin(np.sin(ph))
    elif kind == "square":
        x = np.tanh(3 * np.sin(ph)) * 0.6
    if harm:
        for k, g in harm:
            x = x + g * np.sin(k * ph)
    e = expdecay(len(t), tau) if tau else np.ones(len(t))
    att = np.minimum(1, np.arange(len(t)) / max(1, SR * a))
    return x * e * att


def bell(freq, dur, tau=0.35, ratio=3.5, index=1.6):
    """Campana FM suave."""
    t = t_of(dur)
    mod = index * expdecay(len(t), tau * 0.6) * np.sin(2 * np.pi * freq * ratio * t)
    x = np.sin(2 * np.pi * freq * t + mod)
    att = np.minimum(1, np.arange(len(t)) / (SR * 0.002))
    return x * expdecay(len(t), tau) * att


def noise(dur):
    return RNG.uniform(-1, 1, int(SR * dur))


def band(x, lo, hi, order=2):
    b, a = butter(order, [lo / (SR / 2), hi / (SR / 2)], btype="band")
    return lfilter(b, a, x)


def lowp(x, fc, order=2):
    b, a = butter(order, fc / (SR / 2), btype="low")
    return lfilter(b, a, x)


def sweep_band(x, f0, f1, q=1.5, steps=24):
    """Ruido filtrado por una banda que se desplaza de f0 a f1."""
    out = np.zeros_like(x)
    edges = np.linspace(0, len(x), steps + 1).astype(int)
    fs = np.geomspace(f0, f1, steps)
    for i in range(steps):
        lo, hi = fs[i] / q, min(fs[i] * q, SR / 2 - 100)
        seg = band(x, lo, hi)[edges[i]:edges[i + 1]]
        out[edges[i]:edges[i + 1]] = seg
    return out


def at(total, *parts):
    """Mezcla partes (segundo_inicio, senal) en un buffer de total s."""
    out = np.zeros(int(SR * total))
    for start, x in parts:
        i = int(SR * start)
        m = min(len(x), len(out) - i)
        out[i:i + m] += x[:m]
    return out


def fade_out(x, ms=12):
    n = int(SR * ms / 1000)
    x = x.copy()
    x[-n:] *= np.linspace(1, 0, n)
    return x


def note(name):
    names = {"C": -9, "D": -7, "E": -5, "F": -4, "G": -2, "A": 0, "B": 2}
    base, octv = name[:-1], int(name[-1])
    semis = names[base[0]] + (1 if "#" in base else -1 if "b" in base[1:] else 0)
    return 440.0 * 2 ** ((semis + 12 * (octv - 4)) / 12)


# --- Efectos ---------------------------------------------------------------

def s_jugar():
    """Carta sobre la mesa: chasquido de papel corto y grave suave."""
    n = noise(0.12)
    swish = band(n, 1500, 6000) * expdecay(len(n), 0.025)
    thump = tone((180, 110), 0.12, tau=0.03) * 0.6
    return at(0.14, (0, swish * 0.9), (0.004, thump))


def s_robar():
    """Robar: deslizamiento de carta (ruido que baja)."""
    n = noise(0.2)
    x = sweep_band(n, 5000, 1400) * env(len(n), a=0.02, d=0.17, s=0.0, r=0.01)
    return at(0.22, (0, x * 1.3))


def s_turno():
    """Tu turno: campanita de dos notas hacia arriba."""
    return at(0.7, (0, bell(note("E5"), 0.6, tau=0.25) * 0.7), (0.11, bell(note("B5"), 0.6, tau=0.3) * 0.7))


def s_especial():
    """Evento especial entre otros: arpegio corto y claro."""
    parts = [(i * 0.055, tone(note(n), 0.25, "tri", tau=0.08) * 0.55) for i, n in enumerate(["C5", "E5", "G5"])]
    return at(0.4, *parts)


def s_golpe():
    """Algo te afecta (salto, te tiran +N): golpe grave y tono que cae."""
    n = noise(0.3)
    thud = lowp(n, 300) * expdecay(len(n), 0.05) * 2.5
    fall = tone((440, 220), 0.35, "tri", tau=0.15) * 0.5
    return at(0.42, (0, thud), (0.01, fall))


def s_acumulado():
    """Robar el acumulado: glissando largo hacia abajo con cascada de papel."""
    fall = tone((660, 150), 0.6, "tri", tau=0.35) * 0.45
    n = noise(0.6)
    paper = sweep_band(n, 4000, 900) * env(len(n), a=0.05, d=0.5, s=0, r=0.05) * 0.9
    return at(0.65, (0, fall), (0, paper))


def s_ultima():
    """ULTIMA: dos campanadas brillantes."""
    return at(0.55, (0, bell(note("A5"), 0.45, tau=0.18) * 0.6), (0.13, bell(note("A5"), 0.45, tau=0.22) * 0.6))


def s_tic():
    """Ultimos segundos del turno: tic de bloque de madera."""
    x = tone(1600, 0.06, tau=0.012, harm=[(2.7, 0.3)]) + band(noise(0.06), 2000, 5000) * expdecay(int(SR * 0.06), 0.004) * 0.4
    return at(0.07, (0, x * 0.8))


def s_tiempo():
    """Se acabo tu tiempo: dos tonos que bajan."""
    return at(0.6, (0, tone(note("G4"), 0.22, "square", tau=0.12) * 0.35),
              (0.2, tone(note("D4"), 0.35, "square", tau=0.18) * 0.35))


def s_precoz():
    """Castigo por tirar fuera de turno: zumbido corto."""
    t = t_of(0.24)
    x = tone(150, 0.24, "square") * (0.6 + 0.4 * np.sin(2 * np.pi * 30 * t)) * env(len(t), a=0.005, d=0.05, s=0.7, r=0.08, sus=0.1)
    return at(0.26, (0, lowp(x, 1800) * 0.6))


def s_eliminado():
    """Eliminado: arpegio menor descendente."""
    notes = ["A4", "E4", "C4", "A3"]
    parts = [(i * 0.14, tone(note(n), 0.5, "tri", tau=0.25) * 0.5) for i, n in enumerate(notes)]
    return at(1.0, *parts)


def s_victoria():
    """Ganaste: fanfarria corta en mayor."""
    notes = ["C5", "E5", "G5", "C6"]
    parts = [(i * 0.11, at(0.9, (0, bell(note(n), 0.9, tau=0.35) * 0.45), (0, tone(note(n), 0.5, "tri", tau=0.2) * 0.2)))
             for i, n in enumerate(notes)]
    chord = sum(tone(note(n), 0.9, "tri", tau=0.45) * 0.18 for n in ["C5", "E5", "G5"])
    parts.append((0.48, chord))
    return at(1.45, *parts)


def s_fin():
    """La partida termino y no ganaste: dos notas suaves."""
    return at(0.95, (0, bell(note("E5"), 0.6, tau=0.3) * 0.5), (0.22, bell(note("C5"), 0.7, tau=0.35) * 0.5))


# --- Menus: cortos y suaves, para no cansar al repetirse ---------------------


def s_clic():
    """Pulsar un boton: tic seco y agudo, casi inaudible."""
    n = noise(0.03)
    click = band(n, 2500, 7000) * expdecay(len(n), 0.004)
    body = tone(1400, 0.03, tau=0.008) * 0.5
    return at(0.035, (0, click), (0, body))


def s_opcion():
    """Cambiar una opcion: pop redondo que sube."""
    return at(0.09, (0, tone((520, 880), 0.08, tau=0.03, harm=[(2, 0.25)])))


def s_entra():
    """Entra un jugador o un bot: dos notas que suben."""
    return at(0.32, (0, bell(note("G5"), 0.2, tau=0.12)), (0.09, bell(note("D6"), 0.23, tau=0.14)))


def s_sale():
    """Sale un jugador: dos notas que bajan, mas apagadas."""
    a = lowp(bell(note("D5"), 0.2, tau=0.12), 2500)
    b = lowp(bell(note("A4"), 0.24, tau=0.14), 2500)
    return at(0.34, (0, a), (0.1, b))


def s_empieza():
    """Empieza la partida: barrido de cartas y acorde mayor brillante."""
    sw = sweep_band(noise(0.35), 800, 6000) * env(int(0.35 * SR), a=0.05, d=0.3) * 0.5
    chord = sum(bell(note(n), 0.6, tau=0.3) for n in ("C5", "E5", "G5", "C6"))
    return at(0.85, (0, sw), (0.22, chord * 0.5))


# --- Rafaga de cartas: una muestra por carta, el cliente varia el tono -------


def s_carta():
    """Una carta entra en la mano: golpecito grave de papel, muy corto (~35 ms
    de cola) para poder encadenar uno cada ~55 ms sin empastarse."""
    n = noise(0.07)
    thump = lowp(n, 260) * expdecay(len(n), 0.012) * 3.0
    body = tone((150, 95), 0.07, tau=0.014) * 0.7
    paper = band(n, 700, 3200) * expdecay(len(n), 0.006) * 0.35
    return at(0.075, (0, thump), (0, body), (0.001, paper))


def s_ficha():
    """Escalada (medida en un juego de cartas de referencia: ~280 Hz con
    tercer armonico y un brillo metalico ~15.5x que se apaga enseguida, cola
    ~350 ms). El cliente la sube un 3.7 % por carta (2/3 de semitono)."""
    f0 = 280.0
    t = t_of(0.4)
    ph = 2 * np.pi * f0 * t
    body = (np.sin(ph) + 0.5 * np.sin(3 * ph) * expdecay(len(t), 0.07)) * expdecay(len(t), 0.13)
    shine = np.sin(15.5 * ph) * expdecay(len(t), 0.025) * 0.28
    att = np.minimum(1, np.arange(len(t)) / (SR * 0.0015))
    tick = band(noise(0.012), 3000, 9000) * expdecay(int(SR * 0.012), 0.002) * 0.3
    return at(0.4, (0, (body + shine) * att), (0, tick))


def s_roce():
    """La carta sale del mazo: roce agudo de papel (~7 kHz, 40 ms)."""
    n = noise(0.045)
    x = sweep_band(n, 4800, 8500, q=1.4, steps=8)
    e = np.minimum(1, np.arange(len(n)) / (SR * 0.004)) * expdecay(len(n), 0.011)
    return x * e


def s_mult():
    """Acento cada 5 cartas: tono mas grave y brillante (~237 Hz con parcial
    2.5x), como el aviso de multiplicador; marca los hitos de la rafaga."""
    f0 = 237.0
    t = t_of(0.45)
    ph = 2 * np.pi * f0 * t
    x = (np.sin(ph) + 0.7 * np.sin(2.5 * ph) * expdecay(len(t), 0.09) + 0.25 * np.sin(5 * ph) * expdecay(len(t), 0.04))
    x = x * expdecay(len(t), 0.16) * np.minimum(1, np.arange(len(t)) / (SR * 0.002))
    thump = lowp(noise(0.06), 200) * expdecay(int(SR * 0.06), 0.015) * 2.0
    return at(0.45, (0, x), (0, thump))


def s_fuego():
    """Rafaga larga al rojo: soplido de fuego que sube y estalla (~0.8 s)."""
    n = noise(0.8)
    x = sweep_band(n, 220, 3200, q=1.6, steps=32)
    t = t_of(0.8)
    e = np.minimum(1, t / 0.35) ** 2 * np.exp(-np.maximum(0, t - 0.35) / 0.16)
    crack = band(noise(0.8), 1500, 6000) * (RNG.uniform(0, 1, len(t)) > 0.997) * 4.0
    return lowp(x * e + crack * e, 7000)


def s_estallido():
    """Fuego artificial de victoria: estampido grave y una cola de chispas
    crepitando que se apaga (~1.2 s)."""
    total = 1.2
    t = t_of(total)
    boom = lowp(noise(0.3), 160) * expdecay(int(SR * 0.3), 0.07) * 3.0
    sub = tone((90, 45), 0.35, tau=0.1) * 0.9
    dens = 0.004 * np.exp(-t / 0.35)
    clicks = (RNG.uniform(0, 1, len(t)) < dens).astype(float) * RNG.uniform(0.3, 1, len(t))
    crackle = band(clicks, 1800, 7500) * 3.5 * np.exp(-t / 0.45)
    hiss = band(noise(total), 3000, 9000) * np.exp(-t / 0.25) * 0.12
    return at(total, (0, boom), (0, sub), (0.04, crackle), (0.02, hiss))


def s_sello():
    """Eliminado: golpe de sello pesado (grave que cae, madera y temblor)."""
    total = 0.5
    thud = tone((70, 38), total, tau=0.11) * 1.0
    knock = band(noise(0.08), 250, 1300) * expdecay(int(SR * 0.08), 0.02) * 1.4
    slap = band(noise(0.03), 1500, 5000) * expdecay(int(SR * 0.03), 0.006) * 0.5
    rattle = band(noise(0.25), 120, 500) * expdecay(int(SR * 0.25), 0.06) * 0.5
    return at(total, (0, thud), (0, knock), (0, slap), (0.015, rattle))


# Pico por efecto en dBFS (por defecto -3): los de menu, mas bajos.
PICO = {"clic": -14.0, "opcion": -11.0, "entra": -7.0, "sale": -8.0, "empieza": -4.0, "carta": -7.0, "ficha": -11.0, "roce": -16.0, "mult": -9.0, "fuego": -8.0, "estallido": -6.0, "sello": -4.0}

EFECTOS = {
    "jugar": s_jugar, "robar": s_robar, "turno": s_turno, "especial": s_especial,
    "golpe": s_golpe, "acumulado": s_acumulado, "ultima": s_ultima, "tic": s_tic,
    "tiempo": s_tiempo, "precoz": s_precoz, "eliminado": s_eliminado,
    "victoria": s_victoria, "fin": s_fin,
    "clic": s_clic, "opcion": s_opcion, "entra": s_entra, "sale": s_sale,
    "empieza": s_empieza, "carta": s_carta, "ficha": s_ficha,
    "roce": s_roce, "mult": s_mult, "fuego": s_fuego,
    "estallido": s_estallido, "sello": s_sello,
}


def write(path, x, peak_db=-3.0):
    x = x / max(1e-9, np.max(np.abs(x))) * 10 ** (peak_db / 20)
    x = fade_out(x)
    pcm = (np.clip(x, -1, 1) * 32767).astype("<i2")
    with wave.open(path, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(SR)
        w.writeframes(pcm.tobytes())


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else "."
    os.makedirs(out, exist_ok=True)
    for name, fn in EFECTOS.items():
        x = fn()
        write(os.path.join(out, name + ".wav"), x, PICO.get(name, -3.0))
        print(f"{name}: {len(x) / SR:.2f}s")


if __name__ == "__main__":
    main()
