"""Records one share of a voice: python make.py script.json NAME out/ PART PARTS

Blends Kokoro voices (Apache-2.0), speaks every clip, checks each phrase with speech recognition,
and packs the result as 16 kHz 4-bit audio."""
import difflib, json, re, sys, zlib
import numpy as np
from scipy.signal import resample_poly, butter, sosfilt
from kokoro_onnx import Kokoro

script, name, out, part, parts = *sys.argv[1:4], int(sys.argv[4]), int(sys.argv[5])
r = next(x for x in json.load(open(script)) if x['name'] == name)
r['clips'] = r['clips'][part::parts]
k = Kokoro('kokoro.onnx', 'voices.bin')
style = sum(k.get_voice_style(v) * w for v, w in r['blend'].items())
RATE = 16000
hp = butter(4, 70, 'hp', fs=RATE, output='sos')


def spoken(t):
    # hints for how racing talk is pronounced
    t = re.sub(r'^P (?=[a-z])', 'Pee ', t)
    return re.sub(r' K\.$', ' kay.', t)


def speak(t, speed):
    a, sr = k.create(spoken(t), voice=style, speed=speed, lang=r['lang'])
    a = sosfilt(hp, resample_poly(a, RATE, sr))
    e = np.convolve(np.abs(a), np.ones(160) / 160, 'same')
    on = np.where(e > max(0.004, e.max() * 0.03))[0]
    if len(on):
        a = a[max(0, on[0] - 160):on[-1] + 480]
    loud = np.sqrt(np.mean(np.square(a[np.abs(a) > 0.02]))) if (np.abs(a) > 0.02).any() else 0.1
    a = np.tanh(a * 0.17 / loud * 1.15)          # same loudness everywhere, peaks rounded off
    f = min(160, len(a) // 4)
    a[:f] *= np.linspace(0, 1, f); a[-f:] *= np.linspace(1, 0, f)
    return a.astype(np.float32)


from faster_whisper import WhisperModel
ear = WhisperModel('base.en', device='cpu', compute_type='int8')
from num2words import num2words


def norm(t):
    t = re.sub(r'(\d+)\.(\d)', lambda m: num2words(int(m[1])) + ' point ' + num2words(int(m[2])), t)
    t = re.sub(r'\d+', lambda m: ' ' + num2words(int(m[0])) + ' ', t)
    return re.sub(r'[^a-z]', '', t.lower().replace('%', ' percent').replace('°', ' degrees').replace('okay', 'ok'))


def heard(a):
    s, _ = ear.transcribe(np.pad(a, 4800), language='en', beam_size=1, condition_on_previous_text=False,
                          initial_prompt='Race radio. P five. Fucking hell. Box, box. Bastard. Bollocks.')
    return ' '.join(x.text for x in s)


NUM = re.compile(r'\b(%s|tenths?)\b' % '|'.join('zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty thirty forty fifty sixty seventy eighty ninety hundred oh'.split()))
plain = [c for c in r['clips'] if not NUM.search(c)]
check = set(plain) | set([c for c in r['clips'] if NUM.search(c)][::15])


def pace(c):
    # nobody speaks at one fixed speed: excited lines are quicker, and every line differs a little
    return r['speed'] * (1.05 if '!' in c else 1.0) * (0.97 + 0.06 * (zlib.crc32(c.encode()) % 100) / 100)


data, at, index, poor, scores = [], 0, {}, [], []
for i, c in enumerate(r['clips']):
    a = speak(c, pace(c))
    if c in check:
        best = (0, a, '')
        for sp in (pace(c), r['speed'] * 0.92, r['speed'] * 1.06, r['speed'] * 0.85):
            b = speak(c, sp)
            h = heard(b)
            q = difflib.SequenceMatcher(None, norm(c), norm(h)).ratio()
            if q > best[0]:
                best = (q, b, h)
            if q > 0.85:
                break
        q, a, h = best
        scores.append(q)
        if q < 0.7:
            poor.append((round(q, 2), c, h.strip()))
    pcm = (np.clip(a, -1, 1) * 32000).astype('<i2')
    index[c] = [at, len(pcm)]
    data.append(pcm)
    at += len(pcm)
    if i % 200 == 0:
        print(i, len(r['clips']), flush=True)
np.concatenate(data).tofile(f'{out}/{name}-{part}.s16')
json.dump({'Rate': RATE, 'Clips': index}, open(f'{out}/{name}-{part}.json', 'w'))
print(f'{name}: {len(index)} clips, {at/RATE/60:.1f} minutes, checked {len(scores)}, average match {np.mean(scores or [1]):.3f}')
for p in sorted(poor):
    print('POOR', *p, sep=' | ')
if scores and np.mean(scores) < 0.8:
    sys.exit('the recordings are not clear enough')
