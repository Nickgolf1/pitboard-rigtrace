package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

// Everything the spotter and engineer can say is in this file. The voices are recorded from it,
// one clip per piece between the bars, so a line can only use fixed words and the values below.

// frag is one piece of a sentence: what the strip shows, and the recorded clips that say it.
type frag struct {
	Text  string
	Say   []string
	Value bool
}

type line struct{ clean, rude []string }

var ones = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
var tens = strings.Fields("- - twenty thirty forty fifty sixty seventy eighty ninety")

func words(n int) string {
	switch {
	case n < 0:
		return "minus " + words(-n)
	case n < 20:
		return ones[n]
	case n < 100:
		if n%10 == 0 {
			return tens[n/10]
		}
		return tens[n/10] + " " + ones[n%10]
	case n%100 == 0:
		return ones[n/100] + " hundred"
	}
	return ones[n/100] + " hundred and " + words(n%100)
}
func clampI(n, a, b int) int { return max(a, min(b, n)) }

// ---- values ----

func one(text, say string) frag { return frag{text, []string{say + "."}, true} }
func counted(n, lo, hi int, name string) frag {
	n = clampI(n, lo, hi)
	s := name
	if n != 1 {
		s += "s"
	}
	return one(fmt.Sprintf("%d %s", n, s), words(n)+" "+s)
}
func fPos(n int) frag    { n = clampI(n, 1, 60); return one(fmt.Sprintf("P%d", n), "P "+words(n)) }
func fLaps(n int) frag   { return counted(n, 1, 99, "lap") }
func fLitres(n int) frag { return counted(n, 1, 120, "litre") }
func fSecs(n int) frag   { return counted(n, 1, 120, "second") }
func fMins(n int) frag   { return counted(n, 1, 120, "minute") }
func fMetres(n int) frag { return counted((n+2)/5*5, 5, 60, "metre") }
func fNum(n int) frag    { n = clampI(n, 0, 60); return one(fmt.Sprint(n), words(n)) }
func fPct(n int) frag {
	n = clampI(n, 0, 100)
	return one(fmt.Sprintf("%d percent", n), words(n)+" percent")
}
func fDeg(n int) frag {
	n = clampI(n, -10, 130)
	return one(fmt.Sprintf("%d degrees", n), words(n)+" degrees")
}
func fKph(n int) frag { n = clampI(n, 1, 50); return one(fmt.Sprintf("%d kph", n), words(n)+" K") }
func fCorner(n int) frag {
	n = clampI(n, 1, 30)
	return one(fmt.Sprintf("corner %d", n), "corner "+words(n))
}
func fWheel(i int) frag {
	n := []string{"front left", "front right", "rear left", "rear right"}[clampI(i, 0, 3)]
	return one(n, n)
}

// fGap says a gap the way a pit wall does: tenths under a second, then one decimal, then whole seconds.
func fGap(t float64) frag {
	n := int(math.Round(math.Abs(t) * 10))
	switch {
	case n == 0:
		return one("nothing", "nothing in it")
	case n == 1:
		return one("a tenth", "a tenth")
	case n < 10:
		return one(ones[n]+" tenths", ones[n]+" tenths")
	case n < 200:
		return one(fmt.Sprintf("%d.%d", n/10, n%10), words(n/10)+" point "+ones[n%10])
	}
	return fSecs(int(math.Round(math.Abs(t))))
}

// fLap is two clips, "one thirty two" and "point four", so every lap time fits in a small file.
func fLap(t float64) frag {
	n := int(math.Round(t * 10))
	n = clampI(n, 200, 5999)
	m, s, d := n/600, n/10%60, n%10
	return frag{fmt.Sprintf("%d:%02d.%d", m, s, d), []string{minSec(m, s), "point " + ones[d] + "."}, true}
}
func minSec(m, s int) string {
	if m == 0 {
		return words(s)
	}
	switch {
	case s == 0:
		return ones[m] + " minute dead"
	case s < 10:
		return ones[m] + " oh " + ones[s]
	}
	return ones[m] + " " + words(s)
}

func valueClips() []string {
	var o []string
	add := func(f frag) { o = append(o, f.Say...) }
	for i := 0; i <= 130; i++ {
		add(fPos(i))
		add(fLaps(i))
		add(fLitres(i))
		add(fSecs(i))
		add(fMins(i))
		add(fMetres(i))
		add(fNum(i))
		add(fPct(i))
		add(fKph(i))
		add(fCorner(i))
		add(fWheel(i))
	}
	for i := -10; i <= 130; i++ {
		add(fDeg(i))
	}
	for i := 0; i <= 200; i++ {
		add(fGap(float64(i) / 10))
	}
	for i := 200; i <= 5999; i++ {
		add(fLap(float64(i) / 10))
	}
	return o
}

// ---- what gets said ----

var lines = map[string]line{
	"hello": {[]string{"Radio check.|Loud and clear this end. Let's go to work.", "Radio check.|Got you loud and clear. Have a good one."},
		[]string{"Radio check.|Loud and clear. Let's go and fuck some people's day up.", "Radio check.|All good here, you beautiful bastard. Let's get stuck in."}},
	"green":      {[]string{"Green green green!", "Lights out! Go go go!"}, []string{"Green green green!|Go on, fucking send it!", "Lights out! Go go go!|Get your elbows out, no fucking mercy!"}},
	"red":        {[]string{"Red flag, red flag. Back off, slow down."}, []string{"Red flag, red flag. Back off.|Some dickhead's binned it."}},
	"fcy":        {[]string{"Full course yellow. Hold position, no overtaking."}, []string{"Full course yellow. Hold position, no overtaking.|Someone's made a right fucking mess of it."}},
	"fcyend":     {[]string{"Green green green! Go go go!"}, []string{"Green green green!|Wake up, let's fucking go!"}},
	"yellow":     {[]string{"Yellow flag. Watch for trouble."}, []string{"Yellow flag. Watch for trouble.|Some idiot's in the shit up ahead."}},
	"yellowend":  {[]string{"Yellow's clear. Back to it.", "Track's clear. Push on."}, []string{"Yellow's clear.|Crack the fuck on."}},
	"blue":       {[]string{"Blue flag. Let him go, don't lose time.", "Blue flag. Quicker car behind, make it easy."}, []string{"Blue flag.|Let the impatient prick through, don't lose time."}},
	"black":      {[]string{"Black flag. We've got a penalty to serve."}, []string{"Black flag. Penalty to serve.|Yeah, I know. It's bollocks."}},
	"repair":     {[]string{"Meatball flag. We have to box for repairs."}, []string{"Meatball flag. We have to box for repairs.|Car's fucked, bring it in."}},
	"pen":        {[]string{"We've got a penalty. Head down, we'll serve it and go again."}, []string{"We've got a penalty.|Absolute bollocks, that. Head down, we go again."}},
	"lastlap":    {[]string{"Last lap. Bring it home.", "This is the last lap. Clean and tidy."}, []string{"Last lap.|Bring it home, and don't do anything fucking stupid.", "Last lap.|Leave it all out there. Fucking have it."}},
	"win":        {[]string{"Chequered flag.|You've won it! Brilliant drive! Absolutely brilliant!"}, []string{"Chequered flag.|You've fucking won it! Get in! What a drive, you absolute monster!"}},
	"podium":     {[]string{"Chequered flag.|{0}|That's a podium. Superb job."}, []string{"Chequered flag.|{0}|That's a fucking podium! Superb, mate."}},
	"finish":     {[]string{"Chequered flag.|{0}|Good job. Bring it back.", "Chequered flag.|{0}|Solid drive, plenty to build on."}, []string{"Chequered flag.|{0}|Good graft, mate. You drove the balls off it.", "Chequered flag.|{0}|Not our day. Fuck it, we go again."}},
	"inc":        {[]string{"Incident points.|That's|{0}|total."}, []string{"Incident points.|That's|{0}|total.|Pack that shit in."}},
	"inclimit":   {[]string{"Incident points.|That's|{0}|and the limit is|{1}|Careful now."}, []string{"Incident points.|That's|{0}|and the limit is|{1}|One more fuck up and we're parked."}},
	"invalid":    {[]string{"Track limits. That one won't count.", "Lap's deleted. Use it to cool the tyres."}, []string{"Track limits.|Lap's in the bin. Bollocks.", "Lap's deleted.|Shit happens, go again."}},
	"puncture":   {[]string{"Puncture.|{0}|Bring it in slowly."}, []string{"Puncture.|{0}|Oh, for fuck's sake. Bring it in slowly."}},
	"heat":       {[]string{"Engine's running hot. Lift early and find some clean air."}, []string{"Engine's running hot.|She's cooking her tits off. Lift early and find clean air."}},
	"damage":     {[]string{"We've got some damage. Tell me how it feels.", "Took a knock there. Check the balance in the next corner."}, []string{"We've got some damage.|That's going to be a pain in the arse. See how it feels.", "Took a knock there.|What a twat. Check the balance in the next corner."}},
	"damagesecs": {[]string{"We've got damage.|Repairs are about|{0}"}, []string{"We've got damage. Shit.|Repairs are about|{0}"}},
	"wear":       {[]string{"Tyres are at|{0}|Worst is the|{1}"}, []string{"Tyres are at|{0}|Worst is the|{1}"}},
	"wearlow":    {[]string{"Tyres are nearly done.|{0}|Worst is the|{1}|Look after it."}, []string{"Tyres are fucked.|{0}|Worst is the|{1}|Look after it."}},
	"rain":       {[]string{"Rain's starting. Easy on the brakes."}, []string{"Rain's starting. Easy on the brakes.|It's about to get fucking slippery."}},
	"dry":        {[]string{"Rain's stopped. Look for the dry line."}, nil},
	"warmer":     {[]string{"Track's warming up.|{0}|now. Mind the tyres."}, nil},
	"cooler":     {[]string{"Track's cooling down.|{0}|now. Bit more grip coming."}, nil},
	"slow":       {[]string{"Slow car ahead!", "Slow car ahead! Careful!"}, []string{"Slow car ahead!|Mind the muppet."}},
	"fast":       {[]string{"Faster class behind.|{0}|Hold your line.", "Quicker car coming.|{0}|Stay predictable."}, []string{"Faster class behind.|{0}|Hold your line. Let him do the fucking work."}},
	"fastn":      {[]string{"Faster traffic behind, a group of them. Hold your line."}, []string{"Faster traffic behind, a group of them.|Hold your line, fuck 'em."}},
	"up":         {[]string{"{0}|Nice move.", "Good job.|{0}|Next one.", "{0}|Well done, keep going."}, []string{"{0}|Fucking lovely move.", "Get in!|{0}|Who's next?", "{0}|Sent him to the shop, that. Beautiful."}},
	"down":       {[]string{"{0}|Stay with him. It'll come back.", "Lost one.|{0}|Head down, plenty left."}, []string{"{0}|Bastard. Stay with him, we'll have that back.", "Lost one.|{0}|Fuck it. Head down, go and get him."}},
	"pressure":   {[]string{"Car behind,|{0}|Defend if you need to.", "Car behind is close.|{0}|Good exits, that's all you need."}, []string{"Car behind,|{0}|He's right up your arse. Good exits.", "Car behind is close.|{0}|Make that car fucking wide."}},
	"pitA":       {[]string{"Car ahead is boxing. Clear track, push now."}, []string{"Car ahead is boxing.|Clear track. Fucking push."}},
	"pitB":       {[]string{"Car behind has boxed."}, nil},
	"fuelshort":  {[]string{"Fuel. We're short by|{0}|Stop within|{1}"}, []string{"Fuel. We're short by|{0}|Pain in the arse. Stop within|{1}"}},
	"fuelok":     {[]string{"Fuel's good to the end. Push as you like."}, []string{"Fuel's good to the end.|So no fucking excuses."}},
	"boxnow":     {[]string{"Box, box. Box this lap. We're out of fuel."}, []string{"Box, box. Box this lap.|We're running on fucking fumes."}},
	"fuellow":    {[]string{"Fuel's getting low. About|{0}|left."}, []string{"Fuel's getting low. About|{0}|left.|Don't leave us stranded, for fuck's sake."}},
	"limiter":    {[]string{"Pit limiter, pit limiter!"}, nil},
	"pitin":      {[]string{"Okay, in the lane. Watch your speed."}, nil},
	"need":       {[]string{"We need at least|{0}"}, nil},
	"limoff":     {[]string{"Limiter off. Go go go!"}, []string{"Limiter off. Go go go!"}},
	"out":        {[]string{"You're out. Cold tyres, build into it."}, []string{"You're out.|Tyres are cold as fuck, build into it."}},
	"mins":       {[]string{"{0}|to go."}, nil},
	"togo":       {[]string{"{0}|to go. Keep it tidy.", "{0}|to go."}, []string{"{0}|to go.|Don't get fucking silly now."}},
	// lap by lap
	"best":      {[]string{"{0}|That's your best. Great lap.", "{0}|Personal best. More of that."}, []string{"{0}|That's your best. Fucking mega.", "{0}|Personal best. Filthy lap, that."}},
	"lap":       {[]string{"{0}"}, nil},
	"goodlap":   {[]string{"{0}|Good lap. That's the pace.", "{0}|Good rhythm, keep it there."}, []string{"{0}|Good shit. Keep it there."}},
	"offlap":    {[]string{"{0}|Off your best by|{1}"}, []string{"{0}|Off your best by|{1}|Bit shit, that. Go again."}},
	"notclean":  {[]string{"{0}|but it won't count."}, nil},
	"gapA":      {[]string{"Car ahead,|{0}"}, nil},
	"gapAup":    {[]string{"Car ahead,|{0}|You're catching him,|{1}|a lap.", "Car ahead,|{0}|You're quicker by|{1}|a lap. Keep digging."}, []string{"Car ahead,|{0}|You're quicker by|{1}|a lap. Go and mug the fucker."}},
	"gapAcatch": {[]string{"Car ahead,|{0}|You'll have him in about|{1}"}, []string{"Car ahead,|{0}|He's shitting himself. You'll have him in about|{1}"}},
	"gapAdown":  {[]string{"Car ahead,|{0}|He's pulling away,|{1}|a lap."}, []string{"Car ahead,|{0}|He's pulling away,|{1}|a lap. Pull your finger out."}},
	"gapB":      {[]string{"Car behind,|{0}"}, nil},
	"gapBup":    {[]string{"Car behind,|{0}|He's closing,|{1}|a lap."}, []string{"Car behind,|{0}|He's closing,|{1}|a lap. Don't let the bastard settle."}},
	"gapBdown":  {[]string{"Car behind,|{0}|You're dropping him. Good."}, []string{"Car behind,|{0}|You're dropping him. He's fucked."}},
	// coaching: say where, how much, and one thing to do about it
	"early":   {[]string{"{0}|is costing you|{1}|Brake|{2}|later."}, []string{"{0}|is costing you|{1}|Grow a pair and brake|{2}|later."}},
	"late":    {[]string{"{0}|is costing you|{1}|You're braking too deep and killing the exit. Slow in, fast out."}, []string{"{0}|is costing you|{1}|You're sending it in like a lunatic. Slow in, fast out."}},
	"slowmid": {[]string{"{0}|is costing you|{1}|You can carry|{2}|more through the middle."}, []string{"{0}|is costing you|{1}|You can carry|{2}|more through the middle. Trust the fucking thing."}},
	"power":   {[]string{"{0}|is costing you|{1}|Get on the power|{2}|sooner."}, []string{"{0}|is costing you|{1}|Get on the fucking power|{2}|sooner."}},
	"spread":  {[]string{"{0}|is costing you|{1}|Nothing big, just tidy it up."}, nil},
	// answers
	"copy":      {[]string{"Loud and clear."}, []string{"Loud and fucking clear."}},
	"quiet":     {[]string{"Understood. Leaving you to it."}, []string{"Fine. I'll shut the fuck up."}},
	"talk":      {[]string{"Copy. I'll keep you posted."}, nil},
	"nodata":    {[]string{"I've got nothing from the car yet."}, []string{"I've got fuck all from the car yet."}},
	"nothing":   {[]string{"Nothing to repeat."}, nil},
	"nodamage":  {[]string{"Car looks fine from here."}, nil},
	"yesdamage": {[]string{"There's some damage on the car."}, []string{"She's a bit fucked, but she'll run."}},
	"nogap":     {[]string{"No gap for you there. Clear air."}, []string{"There's fuck all there. Clear air."}},
	"fuel":      {[]string{"{0}|in the tank.|That's about|{1}"}, nil},
	"energy":    {[]string{"Energy for about|{0}"}, nil},
	"fuelonly":  {[]string{"{0}|in the tank. Give me a full lap and I'll have your usage."}, nil},
	"short":     {[]string{"We're short by|{0}"}, []string{"We're short by|{0}|Which is a bit shit."}},
	"enough":    {[]string{"You're good to the end."}, nil},
	"nostop":    {[]string{"No need to stop for fuel."}, nil},
	"stop":      {[]string{"Stop within|{0}|and put in|{1}"}, nil},
	"stay":      {[]string{"You can stay out for|{0}|on this fuel."}, nil},
	"rejoin":    {[]string{"Box now and I'd have you out around|{0}"}, nil},
	"needlap":   {[]string{"I need a clean lap from you before I can compare."}, nil},
	"wasbest":   {[]string{"That was your best lap. Do it again."}, []string{"That was your best fucking lap. Do it again."}},
	"even":      {[]string{"Nothing stands out. That was close to your best everywhere."}, nil},
	"pos":       {[]string{"You're|{0}"}, nil},
	"posclass":  {[]string{"You're|{0}|in class,|{1}|overall."}, nil},
	"nopos":     {[]string{"No position for you yet."}, nil},
	"yourbest":  {[]string{"Your best is|{0}"}, nil},
	"ideal":     {[]string{"Your best corners together make|{0}"}, []string{"Your best corners together make|{0}|So stop fucking about."}},
	"lastwas":   {[]string{"Last lap,|{0}"}, nil},
	"notime":    {[]string{"No lap time yet."}, nil},
	"tyres":     {[]string{"Fronts are at|{0}|Rears at|{1}"}, nil},
	"tyreleft":  {[]string{"Worst one has|{0}|left."}, nil},
	"left":      {[]string{"{0}|left."}, nil},
	"nolimit":   {[]string{"No limit on this session."}, nil},
	"weather":   {[]string{"Track's at|{0}|Air's|{1}"}, nil},
	"raining":   {[]string{"And it's raining."}, []string{"And it's pissing down."}},
	"what":      {[]string{"Say again?", "Didn't catch that. Say again?"}, []string{"You what? Say again."}},
	"test":      {[]string{"This is your engineer. You're|P four.|Car ahead,|one point four."}, []string{"This is your engineer. You're|P four.|Car ahead,|one point four.|Go and get the bastard."}},
}

// The spotter puts the information first, every time, in the same words. Swearing only ever comes after it.
var spotLines = map[string]line{
	"left":      {[]string{"Car left."}, nil},
	"right":     {[]string{"Car right."}, nil},
	"left2":     {[]string{"Two cars left."}, nil},
	"right2":    {[]string{"Two cars right."}, nil},
	"wide":      {[]string{"Three wide, you're middle."}, []string{"Three wide, you're middle.|Hold your fucking line."}},
	"clearL":    {[]string{"Clear left."}, nil},
	"clearR":    {[]string{"Clear right."}, nil},
	"clear":     {[]string{"Clear all round."}, []string{"Clear all round.|Fuck me, that was close."}},
	"clearLR":   {[]string{"Clear left. Still right."}, nil},
	"clearRL":   {[]string{"Clear right. Still left."}, nil},
	"stillL":    {[]string{"Still left.", "Still there."}, []string{"Still left.", "Still there.|Give him room, not the fucking corner."}},
	"stillR":    {[]string{"Still right.", "Still there."}, []string{"Still right.", "Still there.|Give him room, not the fucking corner."}},
	"stillWide": {[]string{"Still three wide."}, nil},
}

// clipsFor lists every clip a voice needs, in a fixed order.
func clipsFor(table map[string]line, values bool) []string {
	set := map[string]bool{}
	for _, l := range table {
		for _, v := range append(append([]string{}, l.clean...), l.rude...) {
			for _, p := range strings.Split(v, "|") {
				if !strings.HasPrefix(p, "{") {
					set[p] = true
				}
			}
		}
	}
	if values {
		for _, c := range valueClips() {
			set[c] = true
		}
	}
	o := make([]string, 0, len(set))
	for c := range set {
		o = append(o, c)
	}
	sort.Strings(o)
	return o
}

// Script picks lines, avoiding the one used last time.
type Script struct {
	last map[string]string
	rnd  *rand.Rand
}

func newScript(seed int64) *Script {
	return &Script{map[string]string{}, rand.New(rand.NewSource(seed))}
}

// swear: 0 off, 1 some, 2 lots.
func (s *Script) pick(table map[string]line, id string, swear int, args ...frag) []frag {
	l, ok := table[id]
	if !ok {
		panic("no line called " + id)
	}
	from := l.clean
	if len(l.rude) > 0 && s.rnd.Float64() < []float64{0, 0.35, 0.85}[clampI(swear, 0, 2)] {
		from = l.rude
	}
	v := from[s.rnd.Intn(len(from))]
	for i := 0; i < 4 && len(from) > 1 && v == s.last[id]; i++ {
		v = from[s.rnd.Intn(len(from))]
	}
	s.last[id] = v
	var o []frag
	for _, p := range strings.Split(v, "|") {
		if p[0] == '{' {
			o = append(o, args[p[1]-'0'])
		} else {
			o = append(o, frag{p, []string{p}, false})
		}
	}
	return o
}

// show joins pieces for the strip, tidying capitals and full stops round the values.
func show(fs []frag) string {
	var b strings.Builder
	start := true
	for i, f := range fs {
		t := f.Text
		if t == "" {
			continue
		}
		if start {
			t = strings.ToUpper(t[:1]) + t[1:]
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(t)
		end := t[len(t)-1]
		if start = strings.IndexByte(".!?", end) >= 0; start || end == ',' {
			continue
		}
		last := i == len(fs)-1
		if last || (f.Value && !fs[i+1].Value && fs[i+1].Text[0] >= 'A' && fs[i+1].Text[0] <= 'Z') {
			b.WriteByte('.')
			start = true
		}
	}
	return b.String()
}

// unit is one sentence. Full is the recording to use when there is one: the whole sentence in a single breath.
// Otherwise it is put together from Pieces.
type unit struct {
	Full   string
	Pieces [][]string
}

// units splits a message into sentences.
func units(fs []frag) []unit {
	var o []unit
	var full string
	var ps [][]string
	for i, f := range fs {
		t := strings.Join(f.Say, " ")
		ps = append(ps, f.Say)
		end := i == len(fs)-1
		if f.Value && !end && !fs[i+1].Value && fs[i+1].Text[0] >= 'a' && fs[i+1].Text[0] <= 'z' {
			t = strings.TrimSuffix(t, ".") // the sentence carries on after the number
		} else if strings.IndexByte(".!?", t[len(t)-1]) >= 0 {
			end = true
		}
		if full != "" {
			full += " "
		}
		full += t
		if end {
			o = append(o, unit{full, ps})
			full, ps = "", nil
		}
	}
	return o
}

// resolve picks the smoothest set of recordings a voice has for these sentences. nil if it can't say them.
func resolve(us []unit, has func(string) bool) []string {
	var o []string
	for _, u := range us {
		if has(u.Full) {
			o = append(o, u.Full)
			continue
		}
		for _, p := range u.Pieces {
			if j := strings.Join(p, " "); has(j) {
				o = append(o, j)
				continue
			}
			for _, c := range p {
				if !has(c) {
					return nil
				}
				o = append(o, c)
			}
		}
	}
	return o
}

// slotKinds says what goes in the gaps of each line, so whole sentences can be recorded ahead of time.
var slotKinds = map[string]string{
	"podium": "pos", "finish": "pos", "inc": "num", "inclimit": "num num", "puncture": "wheel", "damagesecs": "secs", "wear": "pct wheel", "wearlow": "pct wheel",
	"warmer": "deg", "cooler": "deg", "fast": "near", "up": "pos", "down": "pos", "pressure": "tenth", "fuelshort": "amount laps", "fuellow": "laps", "need": "amount",
	"mins": "mins", "togo": "laps", "best": "lap", "lap": "lap", "goodlap": "lap", "offlap": "lap near", "notclean": "lap", "gapA": "gap", "gapAup": "gap tenth", "gapAcatch": "gap laps",
	"gapAdown": "gap tenth", "gapB": "gap", "gapBup": "gap tenth", "gapBdown": "gap", "early": "corner tenth metres", "late": "corner tenth", "slowmid": "corner tenth kph",
	"power": "corner tenth metres", "spread": "corner tenth", "fuel": "litres laps", "energy": "laps", "fuelonly": "litres", "short": "amount", "stop": "laps amount", "stay": "laps",
	"rejoin": "pos", "pos": "pos", "posclass": "pos pos", "yourbest": "lap", "ideal": "lap", "lastwas": "lap", "tyres": "deg deg", "tyreleft": "pct", "left": "span", "weather": "deg deg",
}

func domain(k string) (o []frag) {
	n := func(a, b, st int, f func(int) frag) {
		for i := a; i <= b; i += st {
			o = append(o, f(i))
		}
	}
	gap := func(t int) frag { return fGap(float64(t) / 10) }
	switch k {
	case "pos":
		n(1, 40, 1, fPos)
	case "num":
		n(1, 30, 1, fNum)
	case "wheel":
		n(0, 3, 1, fWheel)
	case "secs":
		n(1, 60, 1, fSecs)
	case "mins":
		n(1, 60, 1, fMins)
	case "pct":
		n(1, 100, 1, fPct)
	case "deg":
		n(5, 115, 1, fDeg)
	case "tenth":
		n(1, 12, 1, gap)
	case "near":
		n(1, 40, 1, gap)
	case "gap":
		n(1, 120, 1, gap)
	case "laps":
		n(1, 40, 1, fLaps)
	case "litres":
		n(1, 110, 1, fLitres)
	case "amount":
		n(1, 40, 1, fLitres)
		n(1, 30, 1, fPct)
	case "span":
		n(1, 40, 1, fLaps)
		n(1, 60, 1, fMins)
	case "corner":
		n(1, 22, 1, fCorner)
	case "metres":
		n(5, 60, 5, fMetres)
	case "kph":
		n(1, 30, 1, fKph)
	case "lap": // the ranges GT and prototype laps fall in; anything else is put together from two recordings
		n(760, 1300, 1, func(i int) frag { return fLap(float64(i) / 10) })
		n(2020, 2420, 1, func(i int) frag { return fLap(float64(i) / 10) })
	default:
		panic("no such slot " + k)
	}
	return o
}

// sentences lists every whole sentence worth recording: all fillings of a line, up to 300 a sentence.
func sentences(table map[string]line) []string {
	set := map[string]bool{}
	for id, l := range table {
		kinds := strings.Fields(slotKinds[id])
		for _, v := range append(append([]string{}, l.clean...), l.rude...) {
			var sent []string // pieces of the sentence being built
			flush := func() {
				if len(sent) == 0 {
					return
				}
				all, size, lapOnly := [][]frag{nil}, 1, false
				for _, p := range sent {
					d := []frag{{p, []string{p}, false}}
					if p[0] == '{' {
						d = domain(kinds[p[1]-'0'])
						lapOnly = len(sent) == 1 && kinds[p[1]-'0'] == "lap"
					}
					if size *= len(d); size > 300 && !lapOnly {
						all = nil
						break
					}
					var next [][]frag
					for _, a := range all {
						for _, x := range d {
							next = append(next, append(append([]frag{}, a...), x))
						}
					}
					all = next
				}
				for _, a := range all {
					for _, u := range units(a) {
						set[u.Full] = true
					}
				}
				sent = nil
			}
			ps := strings.Split(v, "|")
			for i, p := range ps {
				sent = append(sent, p)
				if p[0] == '{' {
					if i+1 < len(ps) && ps[i+1][0] >= 'a' && ps[i+1][0] <= 'z' {
						continue
					}
					flush()
				} else if strings.IndexByte(".!?", p[len(p)-1]) >= 0 {
					flush()
				}
			}
			flush()
		}
	}
	o := make([]string, 0, len(set))
	for c := range set {
		o = append(o, c)
	}
	sort.Strings(o)
	return o
}

func allClips(table map[string]line, values bool) []string {
	set := map[string]bool{}
	for _, c := range append(clipsFor(table, values), sentences(table)...) {
		set[c] = true
	}
	o := make([]string, 0, len(set))
	for c := range set {
		o = append(o, c)
	}
	sort.Strings(o)
	return o
}
