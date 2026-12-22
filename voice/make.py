"""Records one share of a voice: python make.py script.json NAME out/ PART PARTS

Every voice starts as a blend of Kokoro voices (Apache-2.0). Mack and Jess are then performed by
Chatterbox (MIT) speaking in that blended voice: steady for normal calls, fired up for the big moments.
Each performance is checked with speech recognition. If the words or numbers don't come out right
after three tries, the plain Kokoro reading is used, so a wrong number never gets in."""
import difflib, json, re, sys, time, zlib
import numpy as np
from scipy.signal import resample_poly, butter, sosfilt
from kokoro_onnx import Kokoro
from faster_whisper import WhisperModel

T0 = time.time()
script, name, out, part, parts = *sys.argv[1:4], int(sys.argv[4]), int(sys.argv[5])
r = next(x for x in json.load(open(script)) if x['name'] == name)
r['clips'] = r['clips'][part::parts]
RATE = 16000
k = Kokoro('kokoro.onnx', 'voices.bin')
style = sum(k.get_voice_style(v) * w for v, w in r['blend'].items())
ear = WhisperModel('ear', device='cpu', compute_type='int8')
hp = butter(4, 70, 'hp', fs=RATE, output='sos')

UNITS = {w: i for i, w in enumerate('zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen'.split())}
TENS = {w: 10 * i for i, w in enumerate('- - twenty thirty forty fifty sixty seventy eighty ninety'.split()) if w != '-'}


def digits(t):
    """Every number in a phrase as one string of digits, however it is written."""
    t = t.lower().replace('%', ' percent').replace('°', ' degrees').replace(',', ' ')
    # "two tenths" gets written as 2.10ths, 2/10, 2 tensor...
    t = re.sub(r'(\d)\s*[./]?\s*(?:10ths?|/10|10s\b|tenths?|tense?|tensor|tents)', r'\1 ', t)
    t = re.sub(r'\b(?:10ths?|tenths?)\b', ' ', t)
    o, toks, i = '', re.findall(r'\d+|[a-z]+', t), 0
    while i < len(toks):
        w = toks[i]
        nxt = toks[i + 1] if i + 1 < len(toks) else ''
        if w.isdigit():
            o += w
        elif w in TENS:
            v = TENS[w]
            if nxt in UNITS and 0 < UNITS[nxt] < 10:
                v += UNITS[nxt]
                i += 1
            o += str(v)
        elif w in UNITS:
            if nxt == 'hundred':
                v, i = UNITS[w] * 100, i + 1
                if i + 1 < len(toks) and toks[i + 1] == 'and':
                    i += 1
                n = toks[i + 1] if i + 1 < len(toks) else ''
                if n in TENS:
                    v, i = v + TENS[n], i + 1
                    n = toks[i + 1] if i + 1 < len(toks) else ''
                if n in UNITS and UNITS[n]:
                    v, i = v + UNITS[n], i + 1
                o += str(v)
            else:
                o += str(UNITS[w])
        elif w in ('oh', 'o') and (nxt in UNITS or nxt.isdigit()):
            o += '0'
        i += 1
    return o


def letters(t):
    t = re.sub(r'\d+', ' ', t.lower())
    t = re.sub(r'\b(%s|hundred|point|oh|and|tenths?)\b' % '|'.join([*UNITS, *TENS]), ' ', t)
    return re.sub('[^a-z]', '', t)


def score(want, got):
    if digits(want) != digits(got):
        return 0
    a, b = letters(want), letters(got)
    if len(a) < 4:
        return 1
    return difflib.SequenceMatcher(None, a, b).ratio()


def heard(a):
    s, _ = ear.transcribe(np.pad(a, 4800), language='en', beam_size=1, condition_on_previous_text=False, temperature=0,
                          initial_prompt='Race radio. P5. Gap 1.4. Three tenths. Fucking hell. Box, box. Bastard. Bollocks.')
    return ' '.join(x.text for x in s).strip()


def finish(a, sr):
    a = np.asarray(a, dtype=np.float64)
    a = sosfilt(hp, resample_poly(a, RATE, sr))
    e = np.convolve(np.abs(a), np.ones(160) / 160, 'same')
    on = np.where(e > max(0.004, e.max() * 0.03))[0]
    if len(on):
        a = a[max(0, on[0] - 160):on[-1] + 640]
    m = np.abs(a) > 0.02
    loud = np.sqrt(np.mean(np.square(a[m]))) if m.any() else 0.1
    a = np.tanh(a * 0.17 / loud * 1.15)          # same loudness everywhere, peaks rounded off
    f = min(160, len(a) // 4)
    a[:f] *= np.linspace(0, 1, f)
    a[-f:] *= np.linspace(1, 0, f)
    return a.astype(np.float32)


def pee(t):
    return re.sub(r' K\.$', ' kay.', re.sub(r'^P (?=[a-z])', 'Pee ', t))


def plain(c):
    speed = r['speed'] * (1.05 if '!' in c else 1.0) * (0.97 + 0.06 * (zlib.crc32(c.encode()) % 100) / 100)
    return finish(*k.create(pee(c), voice=style, speed=speed, lang=r['lang']))


FIRED = re.compile(r"!|fuck|shit|bastard|bollocks|prick|twat|arse|dickhead|muppet|sod\b|brilliant|superb|podium|mega|lovely getaway|great move|got him|really good", re.I)
cb = None
if r['engine'] == 'chatterbox' and r['clips']:
    import soundfile as sf, torch
    from chatterbox.tts import ChatterboxTTS
    cb = ChatterboxTTS.from_local('cb', 'cpu')
    a, sr = k.create("Alright mate, listen up. That was a cracking stint, really good pace, and the tyres are holding on nicely. "
                     "Keep your head down, hit your marks, and we will have this one.", voice=style, speed=1.0, lang=r['lang'])
    sf.write('ref.wav', a, sr)
    cb.prepare_conditionals('ref.wav', exaggeration=0.65)


def perform(c, base):
    """The expressive take, or None if three tries don't say the right thing."""
    hot = bool(FIRED.search(c))
    best = (0, None, '')
    for t in range(3):
        torch.manual_seed(zlib.crc32(c.encode()) % 100000 + t)
        ex, cfg = ((0.95, 0.3), (0.8, 0.35), (0.6, 0.5))[t] if hot else ((0.65, 0.4), (0.55, 0.45), (0.45, 0.5))[t]
        w = cb.generate(pee(c), exaggeration=ex, cfg_weight=cfg).squeeze(0).numpy()
        a = finish(w, cb.sr)
        if not 0.5 < len(a) / len(base) < 2.1 + 6000 / len(base):  # cut short, or rambled on
            continue
        h = heard(a)
        q = score(c, h)
        if q > best[0]:
            best = (q, a, h)
        if q > 0.86:
            break
    return best if best[0] > 0.72 else (0, None, best[2])


data, at, index, stats, bad = [], 0, {}, {'performed': 0, 'plain': 0}, []
for i, c in enumerate(r['clips']):
    a = plain(c)
    if cb and time.time() - T0 < 5 * 3600:
        q, b, h = perform(c, a)
        if b is not None:
            a = b
            stats['performed'] += 1
        else:
            stats['plain'] += 1
            bad.append((c, h))
        if i == 24 and stats['plain'] > 14:
            print(*bad, sep='\n')
            sys.exit('most takes are wrong: something is broken')
    else:
        stats['plain'] += 1
    pcm = (np.clip(a, -1, 1) * 32000).astype('<i2')
    index[c] = [at, len(pcm)]
    data.append(pcm)
    at += len(pcm)
    if i % 20 == 0:
        print(i, len(r['clips']), f'{time.time() - T0:.0f}s', stats, flush=True)
np.concatenate(data).tofile(f'{out}/{name}-{part}.s16')
json.dump({'Rate': RATE, 'Clips': index}, open(f'{out}/{name}-{part}.json', 'w'))
print(f'{name} {part}: {len(index)} clips, {at / RATE / 60:.1f} minutes, {stats}, took {(time.time() - T0) / 60:.0f} min')
for b in bad:
    print('PLAIN', *b, sep=' | ')
