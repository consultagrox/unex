"""Mas pistas de Avalancha en el mismo estilo que mesa, sala y urgente
(ver gen_musica.py: mismo modelo, misma configuracion de 12 GB). Cada pieza
varia instrumentos y tempo sin salir del genero de su pantalla, para que el
juego rote entre varias.

    cd <ace-step> && uv run python gen_mas_musica.py
"""
import os, time
from acestep.handler import AceStepHandler
from acestep.llm_inference import LLMHandler
from acestep.inference import GenerationParams, GenerationConfig, generate_music

ROOT = os.path.expanduser("~/tts/ace-step")
OUT = "/mnt/fast/intercambio/avalancha/out_mas"
os.makedirs(OUT, exist_ok=True)
DUR = 100

PIEZAS = [
    # Mesa: drum and bass energico, como mesa.mp3.
    ("mesa_b", "extreme sports drum and bass, fast energetic breakbeats, deep reese bass, bouncy chiptune lead melody, "
     "playful and competitive, constant energy, no quiet intro, loop, 174 bpm, instrumental"),
    ("mesa_c", "liquid funk drum and bass, rolling amen breaks, warm sub bass, bright piano stabs and plucky synth hooks, "
     "fun and adrenaline, constant energy, no quiet intro, loop, 172 bpm, instrumental"),
    ("mesa_d", "high energy jump up drum and bass for a party card game, punchy breakbeats, wobbly bass, "
     "cheeky brass hits, catchy synth riff, constant energy, no quiet intro, loop, 175 bpm, instrumental"),
    ("mesa_e", "neurofunk lite drum and bass, crisp fast drums, growling bass, sparkling arpeggios, "
     "playful game show melody, adrenaline and fun, no quiet intro, loop, 170 bpm, instrumental"),
    # Sala de espera: funk/disco jugueton, como sala.mp3.
    ("sala_b", "groovy funky waiting music for a crazy party game, slap bass, clavinet, tight disco drums, "
     "playful flute riffs, upbeat anticipation, loop, 116 bpm, instrumental"),
    ("sala_c", "nu disco lounge for a party game lobby, four on the floor drums, funky rhythm guitar, "
     "rhodes chords, cheeky synth brass, upbeat anticipation, loop, 120 bpm, instrumental"),
    ("sala_d", "funky boogie groove for a game lobby, wah guitar, talkbox style synth lead, handclaps, "
     "warm bass, cheerful and relaxed but excited, loop, 112 bpm, instrumental"),
    # Urgente: cuenta atras frenetica, como urgente.mp3.
    ("urgente_b", "hurry up final countdown music for a party game, frantic breakbeat drums, ticking clock percussion, "
     "rising siren synths, staccato strings, urgent and exciting, maximum intensity from the first second, "
     "loop, 172 bpm, instrumental"),
    ("urgente_c", "last seconds panic music for a game show, very fast drums, ticking hi hats, "
     "climbing brass and synth arpeggios, tense and thrilling, maximum intensity from the first second, "
     "loop, 168 bpm, instrumental"),
    # Portada: bienvenida con la misma energia de fiesta, algo mas abierta.
    ("portada_a", "title screen theme for a wild party card game, funky breakbeat drums, bright brass fanfare hooks, "
     "groovy bass, playful synth melody, inviting and fun, loop, 124 bpm, instrumental"),
    ("portada_b", "main menu music for a crazy party game, upbeat funk and big beat, punchy drums, "
     "cheeky horns, rubbery bass, catchy whistle-like synth, inviting anticipation, loop, 128 bpm, instrumental"),
]

t0 = time.time()
dit = AceStepHandler()
msg, ok = dit.initialize_service(project_root=ROOT, config_path="acestep-v15-xl-turbo", device="cuda",
                                 offload_to_cpu=True, offload_dit_to_cpu=True, quantization="int8_weight_only")
print("DIT", ok, str(msg)[:300], flush=True)
assert ok
llm = LLMHandler()
msg, ok = llm.initialize(checkpoint_dir=os.path.join(ROOT, "checkpoints"), lm_model_path="acestep-5Hz-lm-1.7B",
                         backend="pt", device="cuda", offload_to_cpu=True)
print("LM", ok, str(msg)[:300], flush=True)
assert ok
print(f"MODELOS_OK {time.time() - t0:.0f}s", flush=True)

for i, (nombre, caption) in enumerate(PIEZAS):
    t = time.time()
    seed = 5150 + i
    params = GenerationParams(caption=caption, lyrics="[Instrumental]", instrumental=True, duration=DUR, seed=seed)
    config = GenerationConfig(batch_size=1, audio_format="wav", use_random_seed=False, seeds=[seed])
    r = generate_music(dit, llm, params, config, save_dir=os.path.join(OUT, nombre))
    if r.success:
        for a in r.audios:
            print(f"PIEZA {nombre} {a['path']} en {time.time() - t:.0f}s", flush=True)
    else:
        print(f"ERROR_PIEZA {nombre} {r.error}", flush=True)
print("FIN_MUSICA", flush=True)
