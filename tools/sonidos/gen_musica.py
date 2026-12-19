"""Musica de fondo de Avalancha con ACE-Step 1.5 XL turbo (DiT 4B) y el
planificador LM 1.7B, en una GPU de 12 GB (RTX 3080 Ti): DiT cuantizado a
int8 y descarga a CPU; asi entran ambos (~6 GB) y cada pista tarda ~40 s.

Uso (en la maquina con GPU, dentro de una instalacion de ACE-Step 1.5 con
acestep-v15-xl-turbo descargado: `uv run acestep-download --model
acestep-v15-xl-turbo --skip-main`):
    cd <ace-step> && uv run python gen_musica.py
Cambiar OUT a una carpeta propia. Luego tools/sonidos/codificar.sh."""
import os, time
from acestep.handler import AceStepHandler
from acestep.llm_inference import LLMHandler
from acestep.inference import GenerationParams, GenerationConfig, generate_music

ROOT = os.path.expanduser("~/tts/ace-step")
OUT = "/mnt/fast/intercambio/avalancha/out_xl"
os.makedirs(OUT, exist_ok=True)
DUR = 100

PIEZAS = [  # las elegidas: mesa_6, sala_2 y urgente_1 (semillas 777+5, 777+7, 901)
    ("mesa", "extreme sports drum and bass, fast energetic breakbeats, deep rolling bass, playful bright synth hooks, "
     "adrenaline and fun, constant energy, no quiet intro, loop, 172 bpm, instrumental"),
    ("sala", "groovy funky waiting music for a crazy party game, wah guitar, clavinet, tight disco drums, "
     "cheeky horn riffs, upbeat anticipation, loop, 118 bpm, instrumental"),
    ("urgente", "hurry up final countdown music for a party game, very fast frantic drums, ticking clock percussion, "
     "rising tense synth arpeggios, aggressive brass stabs, urgent and exciting, maximum intensity from the first second, "
     "loop, 170 bpm, instrumental"),
]

t0 = time.time()
dit = AceStepHandler()
msg, ok = dit.initialize_service(project_root=ROOT, config_path="acestep-v15-xl-turbo", device="cuda", offload_to_cpu=True, offload_dit_to_cpu=True, quantization="int8_weight_only")
print("DIT", ok, str(msg)[:300], flush=True)
assert ok
llm = LLMHandler()
msg, ok = llm.initialize(checkpoint_dir=os.path.join(ROOT, "checkpoints"), lm_model_path="acestep-5Hz-lm-1.7B", backend="pt", device="cuda", offload_to_cpu=True)
print("LM", ok, str(msg)[:300], flush=True)
assert ok
print(f"MODELOS_OK {time.time() - t0:.0f}s", flush=True)

for i, (nombre, caption) in enumerate(PIEZAS):
    t = time.time()
    params = GenerationParams(caption=caption, lyrics="[Instrumental]", instrumental=True, duration=DUR, seed=4242 + i)
    config = GenerationConfig(batch_size=1, audio_format="wav", use_random_seed=False, seeds=[4242 + i])
    r = generate_music(dit, llm, params, config, save_dir=os.path.join(OUT, nombre))
    if r.success:
        for a in r.audios:
            print(f"PIEZA {nombre} {a['path']} en {time.time() - t:.0f}s", flush=True)
    else:
        print(f"ERROR_PIEZA {nombre} {r.error}", flush=True)
print("FIN_MUSICA", flush=True)
