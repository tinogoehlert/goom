# GOOM

A Doom engine written in Go.

![GOOM](/misc/goom.png?raw=true "GOOM")

GOOM is a classic software renderer and a playsim modelled on the original
game. It plays the IWADs and maps of Doom and Doom II directly; no GL nodes
or other preprocessed data are needed. SDL2 is used only to show the frame
buffer, read input and play audio.

## Running

Put an IWAD (`DOOM1.WAD`, `DOOM.WAD` or `DOOM2.WAD`) into the `data` folder
and run:

```bash
make run                     # or: make run ARGS="-warp E1M3 -skill 4"
```

Useful flags:

| Flag | Meaning |
| --- | --- |
| `-iwad path` | IWAD to load (default: first of DOOM2/DOOM/DOOM1 in `data/` or `.`) |
| `-file a.wad,b.wad` | additional PWADs |
| `-warp E1M3` / `-warp MAP07` | start a map directly |
| `-skill 1..5` | skill level (default 3) |
| `-scale n` | render resolution 200·n lines, 320·n wide at 4:3 (default 3) |
| `-window n` | window size multiplier |
| `-fullscreen` | start fullscreen (Alt+Enter toggles) |
| `-aspect 16:10` | window aspect ratio; fullscreen and resized windows follow the screen (4:3 up to 21:9, wider shows more to the sides) |
| `-nomonsters`, `-fast`, `-respawn` | the usual gameplay switches |
| `-nosound`, `-nomusic` | disable audio |
| `-run` | always run, hold Shift to walk (or set `always_run` in the settings) |
| `-soundfont path` | SoundFont (.sf2/.sf3/.dls) for MIDI music |

## Controls

| Key | Action |
| --- | --- |
| W/S or ↑/↓ | move |
| A/D or `,`/`.` | strafe |
| ←/→, mouse | turn (Alt + arrows strafes) |
| Ctrl, left mouse | fire |
| Space, E, right mouse | use |
| 1–7, mouse wheel | weapons |
| Tab | automap (`+`/`-` zoom, `F` follow) |
| Esc | menu |
| F1 | help |
| F2 / F3 | save / load game |
| F6 / F9 | quicksave / quickload |
| F11 | gamma correction |
| F12 | screenshot |
| Pause | pause |

Gamepads (Xbox, PlayStation, Switch and anything SDL knows): left stick moves,
right stick turns, RT fires, A/X use, LB/RB and the d-pad switch weapons,
Back opens the automap and Start the menu. In menus the d-pad navigates,
A confirms and B goes back.

Settings (volume, mouse, messages, fullscreen, gamma, `always_run`) are kept in
`goom/settings.json` in the user config folder (`~/Library/Application Support`
on macOS, `~/.config` on Linux). Save games are stored per IWAD in `goom/saves`.

The classic cheat codes (`iddqd`, `idkfa`, `idclip`, `idclev`, `iddt`, …) work.

## PWADs and SIGIL

PWADs are loaded with `-file`. Their `UMAPINFO` (map names, order, music,
sky, intermission pictures, story texts, episode menu entries, par times) and
the thing values and par times of `DEHACKED` are used; other DeHackEd sections
are reported and skipped. Texture lists of several PWADs are merged.

John Romero's SIGIL and SIGIL II add episodes 5 and 6 to DOOM.WAD (1.9 or
Ultimate):

```bash
./goom -iwad data/doom.wad -file SIGIL_V1_23.wad,SIGIL_II_V1_0.WAD
```

`SIGIL_COMPAT_V1_23.wad` replaces episode 3 instead.
`GOOM_TEST_SIGIL=<folder with the three WADs> make test` checks the map order.

## Multiplayer (LAN)

Up to four players, cooperative or deathmatch. The host decides the WADs,
the map and all settings; clients that miss a WAD get it from the host
(checked by SHA-1 and cached in the user cache folder, e.g.
`~/Library/Caches/goom/wads`).

```sh
# host: waits for 2 more players, press Enter to start early
./goom -host -players 3 -warp E1M1 -skill 4

# deathmatch (-altdeath: items respawn, weapons are taken)
./goom -host -players 2 -deathmatch

# clients
./goom -join 192.168.1.20 -name Tino
```

The lobby and the WAD transfer use TCP, the game itself UDP, both on port
5029 (`-port`). Only the players' inputs travel over the network: every
peer runs the same deterministic simulation in lockstep, and a checksum
every second reports desyncs. Saving, loading and cheats are disabled in
net games, and the menu does not pause.

## k8s_doom

In the spirit of psDooM: every pod of a Kubernetes cluster becomes a
monster. New pods teleport in, pods that go away teleport out, and killing
a monster can delete its pod. Aim at a monster to see its `namespace/pod`.

```sh
./goom -kube default          # all namespaces but kube-*, only logs kills
./goom -kube k8s_doom.yaml    # your own config
```

The configuration is YAML; [internal/ext/kube/default.yaml](internal/ext/kube/default.yaml)
documents every field and holds the defaults. A file only needs what it
changes, e.g.:

```yaml
context: kind-dev
namespaces: [shop]
action: delete        # default is log: nothing is deleted
monsters:             # first match wins
  - match: {workload: "postgres*"}
    monster: baron
  - match: {status: CrashLoopBackOff}
    monster: lostsoul
  - match: {min_memory: 512Mi}
    monster: demon
  - monster: imp
```

Rules match on namespace, workload (the Deployment, StatefulSet, DaemonSet,
Job or CronJob name), owner kind, pod name, labels, phase, container status,
CPU and memory requests, restarts and age. A live monster only changes
when its pod fits another rule for 10 s, so short states do not swap it. The default rules pick the monster
by state and size: crash looping pods are lost souls, pods pending for
more than 45 s spectres (a fresh pod gets its final monster at once), StatefulSets barons or hell knights, DaemonSets chaingunners and
everything else goes from zombieman to baron by its requests. Monsters
the IWAD lacks become the strongest one it has below them.

goom talks to the cluster through `kubectl`, so every kubeconfig and auth
method kubectl supports works. By default the map's own monsters are
removed (`replace_map_monsters`). Monsters that kill each other delete pods
too. k8s_doom is single player only for now.

## Status

Working: rendering on the vanilla BSP with frame interpolation, all monsters and weapons, doors, lifts,
crushers, stairs, switches, teleporters, lights, animated textures, status bar,
HUD messages, automap, menu, intermission, episode endings, sound effects with
stereo panning, MUS music (converted to MIDI), save games and gamepads.

Not implemented yet: demos and the screen melt.

## Building

GOOM needs Go 1.23 or newer and SDL2 with SDL2_mixer.

- macOS: `brew install sdl2 sdl2_mixer pkg-config`
- Debian/Ubuntu: `apt install libsdl2-dev libsdl2-mixer-dev pkg-config`
- Arch: `pacman -S sdl2 sdl2_mixer`

Music is played by SDL_mixer through FluidSynth, which needs a General MIDI
bank. On macOS the system bank (`gs_instruments.dls`) is used; FluidSynth
prints a harmless "Not a SoundFont file" before it loads it. On Linux install
a sound font (e.g. `fluid-soundfont-gm`) or pass `-soundfont`.

```bash
make        # vet, test and build
make test   # tests; the WAD based tests are skipped without data/DOOM1.WAD
```

On macOS a plain `go build` prints `ld: warning: ignoring duplicate libraries:
'-lSDL2', '-lSDL2main'`. It is harmless (two go-sdl2 packages both link SDL2);
the Makefile passes a linker flag that silences it.

## Layout

| Package | Content |
| --- | --- |
| `internal/wad` | WAD archive reader |
| `internal/fixed` | 16.16 fixed point math and binary angles |
| `internal/gfx` | palettes, colormaps, patches, textures, flats, sprites |
| `internal/game` | level data and the playsim (35 Hz) |
| `internal/render` | software renderer |
| `internal/music` | MUS to MIDI conversion |
| `internal/mapinfo` | UMAPINFO parser |
| `internal/ext/kube` | k8s_doom: pods become monsters |
| `internal/netgame` | LAN multiplayer: lobby, WAD transfer, lockstep over UDP |
| `internal/platform` | SDL2 window, input and audio |
| `internal/doom` | front end: game loop, menu, status bar, automap, intermission |

## DOOM1.WAD

This project includes a copy of the [shareware version of DOOM](https://doomwiki.org/wiki/DOOM1.WAD) licensed under the [Original DOOM1 Shareware License](data/DOOM1.LICENSE),
in `data/`.
