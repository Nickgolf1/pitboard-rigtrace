import time
import numpy as np, soundfile as sf, torch
from scipy.signal import resample_poly
from kokoro_onnx import Kokoro
from chatterbox.tts import ChatterboxTTS
from faster_whisper import WhisperModel

LINES = ["Radio check. All good here, you beautiful bastard. Let's get stuck in.",
         "One thirty two point four. That's your best. Fucking mega.",
         "Car ahead, one point four. You're quicker by two tenths a lap. Go and mug the fucker.",
         "Box, box. Box this lap. We're running on fucking fumes.",
         "Corner four is costing you three tenths. Brake ten metres later.",
         "Three wide, you're middle. Hold your fucking line."]
REF = "Alright mate, listen up. That was a cracking stint, really good pace, and the tyres are holding on nicely. Keep your head down, hit your marks, and we will have this one."
k = Kokoro('kokoro.onnx', 'voices.bin')
VOICES = {'Mack': {'bm_george': .45, 'bm_fable': .3, 'am_michael': .25}, 'Jess': {'bf_emma': .65, 'af_heart': .35}}
ear = WhisperModel('base.en', device='cpu', compute_type='int8')
cb = ChatterboxTTS.from_pretrained(device='cpu')
log = open('lab/notes.txt', 'w')
for name, blend in VOICES.items():
    st = sum(k.get_voice_style(v) * w for v, w in blend.items())
    a, sr = k.create(REF, voice=st, speed=1.0, lang='en-gb')
    sf.write('ref.wav', a, sr)
    sets = {'current': lambda t: k.create(t, voice=st, speed=1.12, lang='en-gb')[0],
            'expressive': lambda t: resample_poly(cb.generate(t, audio_prompt_path='ref.wav', exaggeration=.65, cfg_weight=.4).squeeze(0).numpy(), 24000, cb.sr),
            'fired-up': lambda t: resample_poly(cb.generate(t, audio_prompt_path='ref.wav', exaggeration=.95, cfg_weight=.3).squeeze(0).numpy(), 24000, cb.sr)}
    for kind, f in sets.items():
        parts = []
        for t in LINES:
            torch.manual_seed(7); s = time.time(); x = np.asarray(f(t), dtype=np.float32)
            took = time.time() - s
            x = x / max(1e-6, np.sqrt(np.mean(x[np.abs(x) > .02] ** 2))) * .13
            h = ' '.join(g.text for g in ear.transcribe(resample_poly(x, 2, 3), language='en')[0])
            print(f'{name} {kind} {len(x)/24000:.1f}s took {took:.0f}s | {t} | {h.strip()}', file=log, flush=True)
            parts += [np.tanh(x), np.zeros(14000, np.float32)]
        sf.write(f'lab/{name}-{kind}.wav', np.concatenate(parts), 24000, subtype='PCM_16')
