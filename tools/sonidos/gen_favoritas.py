"""Variaciones de las pistas favoritas (portada_b, urgente_b, sala_b, mesa_d)
con XL sft (50 pasos, CFG) y el planificador LM 1.7B: entra en 12 GB con
int8 y descarga a CPU (pico ~6 GB, ~80 s por pista en una 3080 Ti). Al oido
gano a turbo + 1.7B y a sft + LM 4B (que tambien entra, pico ~8.2 GB).

Pistas mas largas (150 s) y descripciones que piden secciones que cambian,
para recortar bucles de 2 minutos que se repitan menos. Sin "loop" en la
descripcion: invita al modelo a repetir.

    cd <ace-step> && uv run python gen_favoritas.py
"""
import os, time
from acestep.handler import AceStepHandler
from acestep.llm_inference import LLMHandler
from acestep.inference import GenerationParams, GenerationConfig, generate_music

ROOT = os.path.expanduser("~/tts/ace-step")
OUT = "/mnt/fast/intercambio/avalancha/out_fav_b"
os.makedirs(OUT, exist_ok=True)
DUR = 150
VARIA = ("evolving arrangement with fresh variations, new melodic sections, call and response between instruments, "
         "drum fills and switch ups every few bars, no long repetition")

PIEZAS = [
    # Mesa (como mesa_d): drum and bass jump up, intensidad maxima.
    ("mesa_d2", "relentless high energy jump up drum and bass for a competitive party card game, punchy breakbeats, "
     "wobbly growling bass, cheeky brass hits, catchy synth riff, builds and big drops, " + VARIA +
     ", maximum intensity, no quiet intro, 175 bpm, instrumental"),
    ("mesa_d3", "explosive jump up drum and bass, rapid fire breakbeats, bouncing reese and wobble bass, "
     "stabbing horn section, playful lead synth that keeps changing, rising tension and drops, " + VARIA +
     ", adrenaline, maximum intensity from the first second, 176 bpm, instrumental"),
    ("mesa_d4", "frantic party drum and bass for a wild card game battle, heavy punchy drums, growling bass riffs, "
     "big brass stabs and synth hooks trading phrases, key change halfway, " + VARIA +
     ", maximum intensity, no quiet intro, 174 bpm, instrumental"),
    # Sala de espera (como sala_b): funk con slap bass y flauta.
    ("sala_b2", "groovy funky waiting music for a crazy party game, slap bass, clavinet, tight disco drums, "
     "playful flute riffs, upbeat anticipation, " + VARIA + ", 116 bpm, instrumental"),
    ("sala_b3", "playful funk groove for a game lobby, popping slap bass, flute and muted trumpet melodies, "
     "rhodes chords, crisp disco drums with percussion breaks, cheerful anticipation, " + VARIA + ", 114 bpm, instrumental"),
    ("sala_b4", "cheeky seventies funk for a party game waiting room, slap bass, wah clavinet, flute solo moments, "
     "horn riffs, handclaps, tight drums, upbeat and fun, " + VARIA + ", 118 bpm, instrumental"),
    # Urgente (como urgente_b): cuenta atras frenetica con sirenas y cuerdas.
    ("urgente_b2", "hurry up final countdown music for a party game, frantic breakbeat drums, ticking clock percussion, "
     "rising siren synths, staccato strings, urgent and exciting, constantly rising tension, " + VARIA +
     ", maximum intensity from the first second, 172 bpm, instrumental"),
    ("urgente_b3", "last seconds panic for a game show, very fast breakbeats, ticking hi hats, alarm like synths, "
     "racing staccato strings and brass, escalating tension, " + VARIA +
     ", maximum intensity from the first second, 174 bpm, instrumental"),
    ("urgente_b4", "time is running out music for a party card game, pounding fast drums, clock ticks, "
     "spiralling siren leads, aggressive string ostinato, thrilling and urgent, " + VARIA +
     ", maximum intensity from the first second, 170 bpm, instrumental"),
    # Portada (como portada_b): funk y big beat de bienvenida.
    ("portada_b2", "main menu music for a crazy party game, upbeat funk and big beat, punchy drums, cheeky horns, "
     "rubbery bass, catchy whistle-like synth, inviting anticipation, " + VARIA + ", 128 bpm, instrumental"),
    ("portada_b3", "title screen theme for a wild party card game, big beat breakbeats, funky bass, bright horn fanfares, "
     "playful whistle synth melody, scratches, inviting and fun, " + VARIA + ", 126 bpm, instrumental"),
    ("portada_b4", "welcome screen music for a chaotic party game, groovy big beat drums, slap bass, horn section hooks, "
     "bouncy synth lead, cheeky and inviting, " + VARIA + ", 130 bpm, instrumental"),
]

t0 = time.time()
dit = AceStepHandler()
msg, ok = dit.initialize_service(project_root=ROOT, config_path="acestep-v15-xl-sft", device="cuda",
                                 offload_to_cpu=True, offload_dit_to_cpu=True, quantization="int8_weight_only")
print("DIT", ok, str(msg)[:200], flush=True)
assert ok
llm = LLMHandler()
msg, ok = llm.initialize(checkpoint_dir=os.path.join(ROOT, "checkpoints"), lm_model_path="acestep-5Hz-lm-1.7B",
                         backend="pt", device="cuda", offload_to_cpu=True)
print("LM", ok, str(msg)[:200], flush=True)
assert ok
print(f"MODELOS_OK {time.time() - t0:.0f}s", flush=True)

for i, (nombre, caption) in enumerate(PIEZAS):
    t = time.time()
    seed = 7300 + i
    params = GenerationParams(caption=caption, lyrics="[Instrumental]", instrumental=True, duration=DUR, seed=seed,
                              inference_steps=50, guidance_scale=7.0)
    config = GenerationConfig(batch_size=1, audio_format="wav", use_random_seed=False, seeds=[seed])
    r = generate_music(dit, llm, params, config, save_dir=os.path.join(OUT, nombre))
    if r.success:
        for a in r.audios:
            print(f"PIEZA {nombre} {a['path']} en {time.time() - t:.0f}s", flush=True)
    else:
        print(f"ERROR_PIEZA {nombre} {r.error}", flush=True)
print("FIN_MUSICA", flush=True)
