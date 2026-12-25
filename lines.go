package main

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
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
	End   bool // last piece of its line, so the next one starts a new sentence
}

// line is one thing worth saying, in several ways. heat is how much of a moment it is, from 0 (routine)
// to 1 (you've just won): it decides whether swearing would sound natural.
type line struct {
	heat        float64
	clean, rude []string
}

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

func one(text, say string) frag { return frag{text, []string{say + "."}, true, false} }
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

// fFar is how far away something is, in steps of 50.
func fFar(n int) frag {
	n = clampI((n+25)/50*50, 100, 600)
	return one(fmt.Sprintf("%d metres", n), words(n)+" metres")
}

// fSave is a small amount to save each lap, rounded up.
func fSave(x float64, energy bool) frag {
	n := clampI(int(math.Ceil(x*10-0.001)), 1, 30)
	unit := "litres"
	if energy {
		unit = "percent"
	}
	say := "point " + ones[n%10]
	if n >= 10 {
		say = ones[n/10] + " " + say
	}
	return one(fmt.Sprintf("%d.%d %s", n/10, n%10, unit), say+" "+unit)
}
func fNum(n int) frag { n = clampI(n, 0, 60); return one(fmt.Sprint(n), words(n)) }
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
	return frag{fmt.Sprintf("%d:%02d.%d", m, s, d), []string{minSec(m, s), "point " + ones[d] + "."}, true, false}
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
	for i := 100; i <= 600; i += 50 {
		add(fFar(i))
	}
	for i := 1; i <= 30; i++ {
		add(fSave(float64(i)/10, false))
		add(fSave(float64(i)/10, true))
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
	"hello":      {0.3, []string{"Radio check.|Loud and clear this end. Let's go to work.", "Radio check.|Got you loud and clear. Have a good one.", "Right then.|Radio's good, car's good. Over to you.", "Okay, radio check.|All good here. Whenever you're ready.", "Hello mate, radio check.|Hear you fine. Let's have a good one."}, []string{"Radio check.|Loud and clear. Let's go and ruin some people's fucking day."}},
	"green":      {0.6, []string{"Green green green!", "Lights out! Go go go!", "Go go go! Green, green!", "Green green green!|Eyes up, pick your gaps!"}, []string{"Green green green!|Go on, fucking send it!", "Lights out! Go go go!|Elbows out, no fucking mercy!"}},
	"red":        {0.4, []string{"Red flag, red flag. Back off, slow down.", "Red flag. Red flag. Ease off, bring it round slowly."}, []string{"Red flag, red flag. Back off.|Some dickhead's binned it."}},
	"fcy":        {0.4, []string{"Full course yellow. Hold position, no overtaking.", "Full course yellow, full course yellow. Slow down and hold station."}, []string{"Full course yellow. Hold position, no overtaking.|Someone's made a right fucking mess of it."}},
	"fcyend":     {0.6, []string{"Green green green! Go go go!", "We're back to green! Go go go!"}, []string{"Green green green!|Wake up, let's fucking go!"}},
	"yellow":     {0.3, []string{"Yellow flag. Watch for trouble.", "Yellow, yellow. Something's happened up ahead.", "Yellow flag, yellow flag. Eyes up."}, []string{"Yellow flag.|Some idiot's in the shit up ahead."}},
	"yellowend":  {0.1, []string{"Yellow's clear. Back to it.", "Track's clear. Push on.", "Yellow's gone. Off you go."}, []string{"Yellow's clear.|Crack the fuck on."}},
	"yellow1":    {0.3, []string{"Yellow in sector one. Be ready.", "Yellow flag, sector one."}, []string{}},
	"yellow2":    {0.3, []string{"Yellow in sector two. Be ready.", "Yellow flag, sector two."}, []string{}},
	"yellow3":    {0.3, []string{"Yellow in sector three. Be ready.", "Yellow flag, sector three."}, []string{}},
	"stopped":    {0.4, []string{"Stopped car ahead,|{0}", "Car stopped,|{0}"}, []string{}},
	"slowfar":    {0.4, []string{"Slow car ahead,|{0}", "Car in trouble,|{0}"}, []string{}},
	"pileup":     {0.6, []string{"Accident ahead,|{0}", "Cars stopped ahead,|{0}"}, []string{}},
	"slower":     {0.1, []string{"Slower class ahead,|{0}|Pick your moment.", "Traffic ahead,|{0}|Be patient, get the exit."}, []string{}},
	"slowern":    {0.1, []string{"Slower traffic ahead, a group of them. Pick them off one at a time.", "Group of slower cars coming up. Plan it early."}, []string{}},
	"backmarker": {0.1, []string{"Backmarker ahead,|{0}", "Lapping this one next,|{0}|He should let you by."}, []string{}},
	"outtraffic": {0.3, []string{"Traffic behind as you join. Hold your line and let them go.", "Cars coming as you join. Hold your line, tyres are cold."}, []string{}},
	"outclear":   {0.1, []string{"Clear behind as you join. Cold tyres, build into it.", "Nobody behind you. Take a couple of corners to get the tyres in."}, []string{}},
	"save":       {0.3, []string{"Save|{0}|a lap and we make the finish.", "We're a touch short. Lift and coast, save|{0}|a lap."}, []string{}},
	"saved":      {0.3, []string{"That's enough fuel saved. You can push again.", "Good saving. We make the finish from here."}, []string{}},
	"window":     {0.2, []string{"Pit window's open. One stop gets us home from here.", "We're in the window. We can box any time now."}, []string{}},
	"undercut":   {0.4, []string{"You're stuck behind him. Box this lap for the undercut, it's clear when you come out.", "Let's try the undercut. Box this lap, clear track on the way out."}, []string{}},
	"cover":      {0.4, []string{"Car behind has boxed. Pit next lap to cover him.", "He's trying the undercut on us. Box next lap to cover it."}, []string{}},
	"inclear":    {0.1, []string{"That's clear track.", "You'd have clean air."}, []string{}},
	"intraffic":  {0.1, []string{"But you'd be in traffic.", "That puts you in traffic."}, []string{}},
	"tyreson":    {0.2, []string{"Tyres are up to temperature. Push now.", "Tyres are in. Off you go."}, []string{}},
	"hotfront":   {0.3, []string{"Front tyres are overheating. Ease the entry, less steering.", "Fronts are too hot. Be gentle on the way in."}, []string{}},
	"hotrear":    {0.3, []string{"Rear tyres are overheating. Easy on the throttle.", "Rears are too hot. Smooth on the power."}, []string{}},
	"hotbrakes":  {0.4, []string{"Brakes are getting too hot. Lift earlier for a few corners.", "Brake temps are high. Back off a touch and let them cool."}, []string{}},
	"wets":       {0.4, []string{"It's wet enough for wets. Think about boxing.", "Track's properly wet now. We should be on wet tyres."}, []string{}},
	"slicks":     {0.3, []string{"Track's drying out. Slicks are nearly there.", "It's coming to slicks. Tell me when you want to box."}, []string{}},
	"qwait":      {0.1, []string{"Car ahead,|{0}|Drop back and make a gap.", "You're|{0}|off the car ahead. Give yourself some room."}, []string{}},
	"qgo":        {0.3, []string{"Clear track ahead. This is your lap.", "Good gap in front. Go for it."}, []string{}},
	"qbehind":    {0.1, []string{"Car behind on a quick lap,|{0}|Let him through."}, []string{}},
	"blue":       {0.3, []string{"Blue flag. Let him go, don't lose time.", "Blue flag. Quicker car behind, make it easy.", "Blues. Let him by on the straight."}, []string{"Blue flag.|Let the impatient prick through, don't lose time."}},
	"black":      {0.8, []string{"Black flag. We've got a penalty to serve."}, []string{"Black flag. Penalty to serve.|Yeah, I know. It's bollocks."}},
	"repair":     {0.7, []string{"Meatball flag. We have to box for repairs."}, []string{"Meatball flag. We have to box for repairs.|Car's fucked, bring it in."}},
	"pen":        {0.8, []string{"We've got a penalty. Head down, we'll serve it and go again.", "Penalty for us. Don't let it get to you, plenty we can still do.", "They've given us a penalty. Serve it clean and we move on."}, []string{"We've got a penalty.|Absolute bollocks, that. Head down, we go again.", "Penalty.|What a load of shit. Channel it."}},
	"lastlap":    {0.8, []string{"Last lap. Bring it home.", "This is the last lap. Clean and tidy.", "Final lap. No mistakes now.", "Last lap. Hit your marks, bring it home."}, []string{"Last lap.|Bring it home, and don't do anything fucking stupid."}},
	"win":        {1, []string{"Chequered flag.|You've won it! Brilliant drive! Absolutely brilliant!", "Chequered flag!|That's the win! Get in there! Superb, just superb!"}, []string{"Chequered flag!|Winner! Fucking winner! That was unbelievable, mate!"}},
	"podium":     {0.9, []string{"Chequered flag.|{0}|That's a podium. Superb job.", "Chequered flag.|{0}|On the podium! You earned every bit of that."}, []string{"Chequered flag.|{0}|That's a fucking podium! Superb, mate."}},
	"finish":     {0.4, []string{"Chequered flag.|{0}|Good job. Bring it back.", "Chequered flag.|{0}|Solid drive, plenty to build on.", "Chequered flag.|{0}|Okay, that's us. Well driven."}, []string{"Chequered flag.|{0}|Not our day. Fuck it, we go again."}},
	"inc":        {0.2, []string{"Incident points.|That's|{0}|total.", "Bit untidy there.|Incidents, we're on|{0}"}, []string{"Incident points.|That's|{0}|total.|Pack that shit in."}},
	"inclimit":   {0.7, []string{"Incident points.|That's|{0}|and the limit is|{1}|Careful now."}, []string{"Incident points.|That's|{0}|and the limit is|{1}|One more fuck up and we're parked."}},
	"invalid":    {0.45, []string{"Track limits. That one won't count.", "Lap's deleted. Use it to cool the tyres.", "They've taken that lap away. Reset, go again.", "Lost that one to track limits."}, []string{"Track limits.|Lap's in the bin. Bollocks.", "Lap's deleted.|Shit happens, go again."}},
	"puncture":   {1, []string{"Puncture.|{0}|Bring it in slowly.", "You've got a puncture.|{0}|Nurse it back, box this lap."}, []string{"Puncture.|{0}|Oh, for fuck's sake. Bring it in slowly.", "Shit, puncture.|{0}|Nurse it back, box this lap."}},
	"heat":       {0.4, []string{"Engine's running hot. Lift early and find some clean air.", "Temps are climbing. Get out of his slipstream for a bit."}, []string{}},
	"damage":     {0.7, []string{"We've got some damage. Tell me how it feels.", "Took a knock there. Check the balance in the next corner.", "That was contact. Have a feel of it, see if it's straight.", "Bit of damage showing. Keep going, we'll watch it."}, []string{"We've got some damage.|That's going to be a pain in the arse. See how it feels.", "Took a knock there.|Clumsy fucker. Check the balance in the next corner.", "Fuck's sake.|Bit of damage showing. Keep going, we'll watch it."}},
	"damagesecs": {0.7, []string{"We've got damage.|Repairs are about|{0}"}, []string{"We've got damage. Shit.|Repairs are about|{0}"}},
	"wear":       {0.2, []string{"Tyres are at|{0}|Worst is the|{1}", "Tyre check.|{0}|Weakest one's the|{1}"}, []string{}},
	"wearlow":    {0.6, []string{"Tyres are nearly done.|{0}|Worst is the|{1}|Look after it.", "These tyres are on their last legs.|{0}|Easy on the|{1}"}, []string{"Tyres are fucked.|{0}|Worst is the|{1}|Look after it."}},
	"rain":       {0.6, []string{"Rain's starting. Easy on the brakes.", "Spots of rain. Feel for the grip, don't trust it.", "We've got rain. Off the kerbs, nice and smooth."}, []string{"Rain's starting. Easy on the brakes.|It's about to get fucking slippery."}},
	"dry":        {0.1, []string{"Rain's stopped. Look for the dry line.", "That's the rain gone. Grip'll come back to you."}, []string{}},
	"warmer":     {0.1, []string{"Track's warming up.|{0}|now. Mind the tyres."}, []string{}},
	"cooler":     {0.1, []string{"Track's cooling down.|{0}|now. Bit more grip coming."}, []string{}},
	"slow":       {0.6, []string{"Slow car ahead!", "Slow car ahead! Careful!", "Car slow, right ahead!"}, []string{"Slow car ahead!|Mind the muppet."}},
	"fast":       {0.3, []string{"Faster class behind.|{0}|Hold your line.", "Quicker car coming.|{0}|Stay predictable.", "Faster car on you soon.|{0}|Let him find his own way."}, []string{"Faster class behind.|{0}|Hold your line. Let him do the fucking work."}},
	"fastn":      {0.3, []string{"Faster traffic behind, a group of them. Hold your line.", "There's a train of quicker cars coming. Nice and predictable."}, []string{"Faster traffic behind, a group of them.|Hold your line, fuck 'em."}},
	"up":         {0.1, []string{"{0}", "That's|{0}", "Up to|{0}", "Okay,|{0}|now."}, []string{}},
	"upstart":    {0.7, []string{"Great start!|{0}|Settle in now.", "Lovely getaway.|{0}|Find your rhythm.", "Good start, that's|{0}"}, []string{"Great fucking start!|{0}|Settle in now."}},
	"upbattle":   {0.95, []string{"{0}|Great move! Really well judged.", "Yes! That's how you do it!|{0}", "Got him!|{0}|Lovely, patient stuff.", "That was superb.|{0}|Now pull away from him.", "{0}|What a scrap! Well done, now go and get the next one.", "Mega move.|{0}|Head down, break the tow."}, []string{"He's still wondering where the fuck you came from!|{0}"}},
	"upgift":     {0.4, []string{"{0}|He's gone off. We'll take it.", "Car ahead's had a moment.|{0}", "{0}|He's made a mistake there. Thank you very much.", "He's dropped it.|{0}|Keep it on the island yourself.", "Free one.|{0}|Tidy laps now."}, []string{"{0}|He's fucked it up all by himself. We'll take that.", "He's binned it, the daft sod.|{0}"}},
	"uppit":      {0.1, []string{"{0}|Car ahead's in the pits.", "He's boxed.|{0}|for now.", "{0}|That's him stopping, clear road for you."}, []string{}},
	"down":       {0.2, []string{"{0}|now.", "That's|{0}|Stay with it.", "We're|{0}|Keep your head."}, []string{}},
	"downbattle": {0.75, []string{"He's got you.|{0}|Stay right with him, you'll get a run.", "Good fight. He's through.|{0}|Tuck in, use the tow.", "Lost that one.|{0}|He'll make a mistake, be there for it.", "{0}|Don't let him go. You're quick enough.", "Okay, he's by.|{0}|Regroup, get the exit right."}, []string{"{0}|Fuck it. Tuck in, we'll have that back.", "Shit. He's through.|{0}|Go and ruin his day."}},
	"downpit":    {0.1, []string{"You're out in|{0}", "{0}|after the stop. Now chase them down."}, []string{}},
	"downoff":    {0.7, []string{"{0}|It's okay, it happens. Reset, get the tyres clean.", "Shake it off.|{0}|Plenty of race left.", "{0}|Forget it. Next corner, that's all that matters."}, []string{"{0}|Well, that was shit. Shake it off, go again.", "Bollocks.|{0}|Never mind. Reset, go again."}},
	"pressure":   {0.4, []string{"Car behind,|{0}|Defend if you need to.", "Car behind is close.|{0}|Good exits, that's all you need.", "He's looking for a way by.|{0}|Be smart.", "Company behind.|{0}|Don't leave the door open.", "Mirrors.|{0}|Nice wide car."}, []string{}},
	"pitA":       {0.2, []string{"Car ahead is boxing. Clear track, push now.", "He's pitting, car ahead. This is your chance, big laps now.", "Car ahead's in. Free air, make it count."}, []string{"Car ahead is boxing.|Clear track. Fucking push."}},
	"pitB":       {0.1, []string{"Car behind has boxed.", "That's the car behind into the pits."}, []string{}},
	"fuelshort":  {0.4, []string{"Fuel. We're short by|{0}|Stop within|{1}", "Fuel update. We won't make it, short by|{0}|Stop within|{1}"}, []string{"Fuel. We're short by|{0}|Pain in the arse. Stop within|{1}"}},
	"fuelok":     {0.1, []string{"Fuel's good to the end. Push as you like.", "Fuel's fine, we're good to the flag."}, []string{"Fuel's good to the end.|So no fucking excuses."}},
	"boxnow":     {0.8, []string{"Box, box. Box this lap. We're out of fuel.", "Box this lap, box this lap. Fuel's done."}, []string{"Box, box. Box this lap.|We're running on fucking fumes."}},
	"fuellow":    {0.4, []string{"Fuel's getting low. About|{0}|left.", "Keep an eye on fuel. About|{0}|left."}, []string{"Fuel's getting low. About|{0}|left.|Don't leave us stranded, for fuck's sake."}},
	"limiter":    {0.1, []string{"Pit limiter, pit limiter!", "Limiter! Limiter!"}, []string{}},
	"pitin":      {0.1, []string{"Okay, in the lane. Watch your speed.", "Good entry. Nice and calm, hit your box."}, []string{}},
	"need":       {0.1, []string{"We need at least|{0}", "Put in at least|{0}"}, []string{}},
	"limoff":     {0.1, []string{"Limiter off. Go go go!"}, []string{}},
	"out":        {0.2, []string{"You're out. Cold tyres, build into it.", "Good stop. Careful, tyres are cold.", "Okay, you're back out. Give it a couple of corners."}, []string{}},
	"mins":       {0.1, []string{"{0}|to go.", "{0}|left on the clock."}, []string{}},
	"togo":       {0.3, []string{"{0}|to go. Keep it tidy.", "{0}|to go.", "{0}|left. You're doing fine."}, []string{"{0}|to go.|Don't get fucking silly now."}},
	"best":       {0.35, []string{"{0}|That's your best.", "{0}|Personal best. More of that.", "{0}|Bit better again. Good.", "{0}|Quickest yet."}, []string{}},
	"bestbig":    {0.8, []string{"{0}|Wow, where did that come from? Great lap!", "{0}|That's a big step. Really, really good.", "{0}|Massive improvement! Whatever you did, do it again."}, []string{"{0}|Holy shit! Where the fuck did that come from?", "{0}|That is absolutely fucking rapid."}},
	"lap":        {0.1, []string{"{0}"}, []string{}},
	"goodlap":    {0.2, []string{"{0}|Good lap. That's the pace.", "{0}|Good rhythm, keep it there.", "{0}|Right on it. Nice and consistent.", "{0}|That's what we need."}, []string{"{0}|Good shit. Keep it there."}},
	"offlap":     {0.2, []string{"{0}|Off your best by|{1}", "{0}|You've got|{1}|more in you.", "{0}|That's|{1}|down on your best."}, []string{"{0}|Off your best by|{1}|Bit shit, that. Go again."}},
	"notclean":   {0.2, []string{"{0}|but it won't count.", "{0}|shame, that one's been deleted."}, []string{}},
	"gapA":       {0.1, []string{"Car ahead,|{0}", "Gap ahead,|{0}", "{0}|to the car ahead."}, []string{}},
	"gapAup":     {0.45, []string{"Car ahead,|{0}|You're catching him,|{1}|a lap.", "Gap ahead,|{0}|You're quicker by|{1}|a lap. Keep digging.", "{0}|to the car ahead.|Taking|{1}|a lap out of him."}, []string{}},
	"gapAcatch":  {0.45, []string{"Car ahead,|{0}|You'll have him in about|{1}"}, []string{}},
	"gapAdown":   {0.3, []string{"Car ahead,|{0}|He's pulling away,|{1}|a lap.", "Gap ahead,|{0}|He's got|{1}|a lap on us. Find some time."}, []string{}},
	"gapB":       {0.1, []string{"Car behind,|{0}", "Gap behind,|{0}", "{0}|to the car behind."}, []string{}},
	"gapBup":     {0.45, []string{"Car behind,|{0}|He's closing,|{1}|a lap.", "Gap behind,|{0}|He's taking|{1}|a lap out of you. Respond."}, []string{"Car behind,|{0}|He's closing,|{1}|a lap. Don't let the bastard settle."}},
	"gapBdown":   {0.3, []string{"Car behind,|{0}|You're dropping him. Good.", "Gap behind,|{0}|You've broken him, keep going."}, []string{"Car behind,|{0}|You're dropping him. He's fucked."}},
	"early":      {0.2, []string{"{0}|is costing you|{1}|Brake|{2}|later.", "{0}|is costing you|{1}|You can go|{2}|deeper on the brakes."}, []string{}},
	"late":       {0.2, []string{"{0}|is costing you|{1}|You're braking too deep and killing the exit. Slow in, fast out.", "{0}|is costing you|{1}|Back the entry off a touch, get the car turned."}, []string{}},
	"slowmid":    {0.2, []string{"{0}|is costing you|{1}|You can carry|{2}|more through the middle."}, []string{}},
	"power":      {0.2, []string{"{0}|is costing you|{1}|Get on the power|{2}|sooner."}, []string{"{0}|is costing you|{1}|Get on the fucking power|{2}|sooner."}},
	"spread":     {0.1, []string{"{0}|is costing you|{1}|Nothing big, just tidy it up."}, []string{}},
	"copy":       {0.2, []string{"Loud and clear.", "Yep, hear you fine."}, []string{"Loud and fucking clear."}},
	"quiet":      {0.4, []string{"Understood. Leaving you to it.", "Okay. You've got this."}, []string{"Fine. I'll shut the fuck up."}},
	"talk":       {0.1, []string{"Copy. I'll keep you posted."}, []string{}},
	"nodata":     {0.2, []string{"I've got nothing from the car yet."}, []string{"I've got fuck all from the car yet."}},
	"nothing":    {0.1, []string{"Nothing to repeat."}, []string{}},
	"nodamage":   {0.1, []string{"Car looks fine from here.", "No damage that I can see."}, []string{}},
	"yesdamage":  {0.4, []string{"There's some damage on the car."}, []string{"She's a bit fucked, but she'll run."}},
	"nogap":      {0.2, []string{"No gap for you there. Clear air.", "Nobody near you that way."}, []string{"There's fuck all there. Clear air."}},
	"fuel":       {0.1, []string{"{0}|in the tank.|That's about|{1}"}, []string{}},
	"energy":     {0.1, []string{"Energy for about|{0}"}, []string{}},
	"fuelonly":   {0.1, []string{"{0}|in the tank.|Give me a full lap and I'll have your usage."}, []string{}},
	"short":      {0.3, []string{"We're short by|{0}"}, []string{"We're short by|{0}|Which is a bit shit."}},
	"enough":     {0.1, []string{"You're good to the end.", "That gets us home."}, []string{}},
	"nostop":     {0.1, []string{"No need to stop for fuel."}, []string{}},
	"stop":       {0.1, []string{"Stop within|{0}|and put in|{1}"}, []string{}},
	"stay":       {0.1, []string{"You can stay out for|{0}|on this fuel."}, []string{}},
	"rejoin":     {0.1, []string{"Box now and I'd have you out around|{0}"}, []string{}},
	"needlap":    {0.1, []string{"I need a clean lap from you before I can compare."}, []string{}},
	"wasbest":    {0.2, []string{"That was your best lap. Do it again."}, []string{"That was your best fucking lap. Do it again."}},
	"even":       {0.1, []string{"Nothing stands out. That was close to your best everywhere."}, []string{}},
	"pos":        {0.1, []string{"You're|{0}"}, []string{}},
	"posclass":   {0.1, []string{"You're|{0}|in class,|{1}|overall."}, []string{}},
	"nopos":      {0.1, []string{"No position for you yet."}, []string{}},
	"yourbest":   {0.1, []string{"Your best is|{0}"}, []string{}},
	"ideal":      {0.3, []string{"Your best corners together make|{0}"}, []string{"Your best corners together make|{0}|So stop fucking about."}},
	"lastwas":    {0.1, []string{"Last lap,|{0}"}, []string{}},
	"notime":     {0.1, []string{"No lap time yet."}, []string{}},
	"tyres":      {0.1, []string{"Fronts are at|{0}|Rears at|{1}", "Tyre temps. Fronts,|{0}|Rears,|{1}"}, []string{}},
	"tyreleft":   {0.1, []string{"Worst one has|{0}|left."}, []string{}},
	"left":       {0.1, []string{"{0}|left."}, []string{}},
	"nolimit":    {0.1, []string{"No limit on this session."}, []string{}},
	"weather":    {0.1, []string{"Track's at|{0}|Air's|{1}"}, []string{}},
	"raining":    {0.3, []string{"And it's raining."}, []string{"And it's pissing down."}},
	"what":       {0.2, []string{"Say again?", "Didn't catch that. Say again?"}, []string{"You what? Say again."}},
	"test":       {1, []string{"This is your engineer. You're P four. Car ahead, one point four."}, []string{"This is your engineer. You're P four. Car ahead, one point four.|Go and get the bastard."}},
}

// retired lines are never said. List them here when dropping a line, so the recordings don't change and
// nobody has to download 90 MB again. Clear them out the next time new lines are recorded.
var retired = map[string][]string{}

// The spotter puts the information first, every time, in the same words. Swearing only ever comes after it.
var spotLines = map[string]line{
	"hold":      {0, []string{"Hold it, hold it. Cars coming.", "Wait, wait. Traffic coming."}, []string{}},
	"hold1":     {0, []string{"Hold it. One car coming.", "Wait. One car coming."}, []string{}},
	"hold2":     {0, []string{"Hold it. Two cars coming.", "Wait. Two cars coming."}, []string{}},
	"go":        {0, []string{"Clear. Go now.", "All clear, go now."}, []string{}},
	"left":      {0, []string{"Car left."}, []string{}},
	"right":     {0, []string{"Car right."}, []string{}},
	"left2":     {0, []string{"Two cars left."}, []string{}},
	"right2":    {0, []string{"Two cars right."}, []string{}},
	"clearL":    {0, []string{"Clear left."}, []string{}},
	"clearR":    {0, []string{"Clear right."}, []string{}},
	"clearLR":   {0, []string{"Clear left. Still right."}, []string{}},
	"clearRL":   {0, []string{"Clear right. Still left."}, []string{}},
	"stillWide": {0, []string{"Still three wide."}, []string{}},
	"wide":      {0.7, []string{"Three wide, you're middle."}, []string{"Three wide, you're middle.|Hold your fucking line.", "Three wide, you're middle.|Don't you fucking blink."}},
	"clear":     {0.4, []string{"Clear all round.", "All clear."}, []string{"Clear all round.|Fuck me, that was close."}},
	"stillL":    {0.45, []string{"Still left.", "Still there.", "Still there, left side."}, []string{"Still there.|Give him room, not the fucking corner."}},
	"stillR":    {0.45, []string{"Still right.", "Still there.", "Still there, right side."}, []string{"Still there.|Give him room, not the fucking corner."}},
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

// Script picks lines: not one used recently, and swearing when the moment deserves it.
type Script struct {
	recent map[string][]string
	rnd    *rand.Rand
	now    float64
	swore  float64 // when it last swore
}

func newScript(seed int64) *Script {
	return &Script{map[string][]string{}, rand.New(rand.NewSource(seed)), 0, -999}
}

// odds of swearing for a moment of this heat. A swear word lands because it's rare, so routine
// calls stay clean and there's a breather between outbursts, except for the really big ones.
func (s *Script) odds(heat float64, swear int) float64 {
	since := s.now - s.swore
	switch {
	case swear == 1:
		if heat < 0.4 || (since < 75 && heat < 0.9) {
			return 0
		}
		return heat * 0.75
	case swear == 2:
		if since < 15 && heat < 0.7 {
			return 0.1
		}
		return min(0.95, 0.15+heat*0.9)
	}
	return 0
}

func (s *Script) pick(table map[string]line, id string, swear int, args ...frag) []frag {
	l, ok := table[id]
	if !ok {
		panic("no line called " + id)
	}
	from := l.clean
	if len(l.rude) > 0 && s.rnd.Float64() < s.odds(l.heat, swear) {
		from = l.rude
		s.swore = s.now
	}
	var fresh []string
	for _, v := range from {
		if !slices.Contains(s.recent[id], v) {
			fresh = append(fresh, v)
		}
	}
	if len(fresh) == 0 {
		fresh = from
	}
	v := fresh[s.rnd.Intn(len(fresh))]
	keep := append(s.recent[id], v)
	if n := max(1, (len(l.clean)+len(l.rude))/2); len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	s.recent[id] = keep
	return s.fill(v, args...)
}

// fill puts the values into a line.
func (s *Script) fill(v string, args ...frag) []frag {
	var o []frag
	for _, p := range strings.Split(v, "|") {
		if p[0] == '{' {
			o = append(o, args[p[1]-'0'])
		} else {
			o = append(o, frag{p, []string{p}, false, false})
		}
	}
	o[len(o)-1].End = true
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
		last := i == len(fs)-1 || f.End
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
		if f.End {
			end = true
		} else if f.Value && !end && !fs[i+1].Value && fs[i+1].Text[0] >= 'a' && fs[i+1].Text[0] <= 'z' {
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
	"stopped": "far", "slowfar": "far", "pileup": "far", "slower": "near", "backmarker": "near", "save": "save", "qwait": "near", "qbehind": "near",
	"podium": "pos", "finish": "pos", "inc": "num", "inclimit": "num num", "puncture": "wheel", "damagesecs": "secs", "wear": "pct wheel", "wearlow": "pct wheel",
	"warmer": "deg", "cooler": "deg", "fast": "near", "up": "pos", "upstart": "pos", "upbattle": "pos", "upgift": "pos", "uppit": "pos", "down": "pos", "downbattle": "pos", "downoff": "pos", "downpit": "pos", "bestbig": "lap", "pressure": "tenth", "fuelshort": "amount laps", "fuellow": "laps", "need": "amount",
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
	case "far":
		n(100, 600, 50, fFar)
	case "save":
		n(1, 20, 1, func(i int) frag { return fSave(float64(i)/10, false) })
		n(1, 20, 1, func(i int) frag { return fSave(float64(i)/10, true) })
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
					d := []frag{{p, []string{p}, false, false}}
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
	full := map[string]line{}
	for id, l := range table {
		if values { // the engineer's lines
			l.rude = append(append([]string{}, l.rude...), retired[id]...)
		}
		full[id] = l
	}
	table = full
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
