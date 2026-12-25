# Pitboard for Rig Trace

Adds a spotter, race engineer and lap coach to the Rig Trace overlay, for iRacing, Le Mans Ultimate and Assetto Corsa EVO.
Rig Trace itself is not modified.

Put `Pitboard for Rig Trace.exe` in the same folder as `RigTrace-Lite.exe` and run it. It starts Lite, never the full Rig Trace, and attaches a strip to it.
`go run . bundle <pitboard.exe> <rigtrace-lite.exe> <out.exe>` makes a single file that carries Lite inside; updates keep it.
The two act as one app: both overlays show and hide together, and one tray icon covers both, with Lite's own settings in its menu.

Right-click the strip, or its tray icon, for every setting. Settings, best laps and `log.txt` are in `%APPDATA%\Pitboard for Rig Trace`.

Yellow flags are only called, and only colour the strip, when the trouble is in your sector or the next one and still ahead of you. A car stopped in front of you is called with its distance.
The engineer also covers traffic at the pit exit, saving fuel, when to stop, slower cars ahead, tyre and brake heat, and when to change for rain. After a spin the spotter says when it's clear to go.
Help with finding a gap in qualifying is off until you turn it on in the menu. AC EVO doesn't say where the other cars are or what its flags mean yet, so calls that need those stay silent there.

It checks this page for a new version when it starts and updates itself. Turn that off under **Updates** in the menu.

## Build it yourself

Install Go 1.24 or newer, then in this folder:

    go test .
    go build -trimpath -ldflags "-s -w -H windowsgui" -o "Pitboard for Rig Trace.exe" .

## Voices

Mack, Jess, Cole and Kip are blends of [Kokoro](https://huggingface.co/hexgrad/Kokoro-82M) voices (Apache-2.0), not copies of real people. Mack, Jess and Cole are performed with [Chatterbox](https://github.com/resemble-ai/chatterbox) (MIT).
`lines.go` holds everything they can say. Change a line and the release job records it again.

## Where things are

- `main_windows.go`: the strip window, menu and tray icon, and how it follows Rig Trace
- `strip.go`, `dock.go`: what the strip shows and where it sits
- `src_iracing.go`, `src_lmu.go`, `src_evo.go`: read each sim
- `spotter.go`, `engineer.go`, `aware.go`, `coach.go`, `radio.go`: decide what to say
- `plat_windows.go`: shared memory, speech, microphone, wheel buttons
