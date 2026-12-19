"""Compara combinaciones de ACE-Step con la misma pieza y semilla.

    uv run python prueba_modelos.py <dit> <lm> <etiqueta>
    dit: acestep-v15-xl-turbo | acestep-v15-xl-sft
    lm:  acestep-5Hz-lm-1.7B | acestep-5Hz-lm-4B

Imprime el tiempo y el pico de VRAM (torch) de cada fase. Un proceso por
combinacion: si una no entra en la GPU, falla sola y libera la memoria."""
import os, sys, time
import torch
from acestep.handler import AceStepHandler
from acestep.llm_inference import LLMHandler
from acestep.inference import GenerationParams, GenerationConfig, generate_music

DIT, LM, TAG = sys.argv[1], sys.argv[2], sys.argv[3]
ROOT = os.path.expanduser("~/tts/ace-step")
OUT = "/mnt/fast/intercambio/avalancha/out_prueba"
CAPTION = ("relentless high energy drum and bass for a competitive party card game, punchy jump up breakbeats, "
           "wobbly growling bass, cheeky brass hits, catchy synth riff, evolving arrangement with fresh variations, "
           "builds and drops, drum fills and switch ups every few bars, maximum intensity, no quiet intro, 175 bpm, instrumental")
SFT = "sft" in DIT

def gb(x):
    return f"{x / 2**30:.1f}GB"

t0 = time.time()
dit = AceStepHandler()
msg, ok = dit.initialize_service(project_root=ROOT, config_path=DIT, device="cuda", offload_to_cpu=True,
                                 offload_dit_to_cpu=True, quantization="int8_weight_only")
print("DIT", ok, str(msg)[:200], flush=True)
assert ok
llm = LLMHandler()
msg, ok = llm.initialize(checkpoint_dir=os.path.join(ROOT, "checkpoints"), lm_model_path=LM, backend="pt",
                         device="cuda", offload_to_cpu=True)
print("LM", ok, str(msg)[:200], flush=True)
assert ok
print(f"MODELOS_OK {time.time() - t0:.0f}s vram {gb(torch.cuda.max_memory_allocated())}", flush=True)
torch.cuda.reset_peak_memory_stats()
t = time.time()
kw = dict(inference_steps=50, guidance_scale=7.0) if SFT else {}
params = GenerationParams(caption=CAPTION, lyrics="[Instrumental]", instrumental=True, duration=140, seed=6060, **kw)
config = GenerationConfig(batch_size=1, audio_format="wav", use_random_seed=False, seeds=[6060])
r = generate_music(dit, llm, params, config, save_dir=os.path.join(OUT, TAG))
pico = gb(torch.cuda.max_memory_allocated())
if r.success:
    for a in r.audios:
        print(f"PIEZA {TAG} {a['path']} en {time.time() - t:.0f}s pico {pico}", flush=True)
else:
    print(f"ERROR_PIEZA {TAG} {r.error} pico {pico}", flush=True)
