# Echo Show Chess Alarm Clock

A chess alarm clock that only turns off once you solve a chess puzzle, planned as an **add-on application** for an Echo Show 5 running TECHO5.

**Project page:** https://poojithmalla8.github.io/echo-show-chess/

> Status: project page and integration plan. The add-on has not been built or installed on the Echo Show yet.

## The original project

The idea comes from an Instagram reel by [kit (@kitscreates)](https://www.instagram.com/reel/Dhb88IWtVRO/), posted December 27, 2026: *"got quite a few requests for a tutorial for the chess alarm clock i made so here it is! design inspired by chess.com"*.

- **Hardware:** an ESP32 with a built-in touch display, plus a speaker.
- **Design:** Chess.com's color palette and a pawn logo based on the Chess.com logo. The background animates replays of real games from a Chess.com account, fetched through the Chess.com public API, starting with the latest game and working backwards.
- **Alarm:** it turns off only when a chess puzzle is solved on the touchscreen. The first alarm of the day uses Chess.com's daily puzzle (`https://api.chess.com/pub/puzzle`). Later alarms use puzzles from the [Lichess open puzzle database](https://database.lichess.org/#puzzles).
- The creator's guide and code are shared by DM when someone comments "CHESS". They are not published publicly, so this project is an independent recreation.

## The Echo Show setup

| Part | What it is |
|---|---|
| Device | Echo Show 5 (2nd gen, 2021), 960×480 touchscreen, MediaTek MT8163, ~1 GB RAM |
| Firmware | TECHO5 on LineageOS, which supports installable **add-ons** |
| Current screen | `Jarvis Dashboard (Add-on)`, the Go add-on `jarvis-ui` in [`poojithmalla8/jarvis-local-voice-assistant`](https://github.com/poojithmalla8/jarvis-local-voice-assistant) under `echo-show/jarvis-ui/` |
| Backend | Home Assistant, voice pipeline and services on a Beelink mini PC |
| Existing alarm | Home Assistant math puzzle alarm (`input_boolean.jarvis_alarm_enabled`, `input_boolean.jarvis_alarm_ringing`, `script.jarvis_dismiss_alarm`), dismissed by saying "the answer is …" |

### How add-ons work on TECHO5

- An add-on is a program with an `addon.json` manifest that declares its API level and capabilities, such as `screen`, `screen.face`, `sound`, `timers`, `settings`, `ha.read` and `ha.call`.
- Add-ons are installed from the device setup page, **System → Add-ons**. A personal add-on is installed with **Install your own add-on**, which takes the URL of an entry JSON (for example on GitHub releases) listing the ARM binary, `addon.json`, and SHA-256 hashes. Personal add-ons never run as root.
- An add-on with the `screen` capability gets a tile under the **Add-ons** tab in the drawer (swipe in from the right edge). `screen.full` draws the page without the name bar. `screen.face` lets an add-on act as a home/clock face, which is how `jarvis-ui` becomes the "Jarvis Dashboard (Add-on)" clock style.
- Several add-ons can run side by side. Each keeps its own scenes and images.

## Integration plan

1. **New add-on `chess-alarm`** in this repository, written in Go against the TECHO5 add-on API (the same approach as `jarvis-ui`). It runs next to `jarvis-ui` without modifying it.
2. **Clock screen:** large time, chess-themed background with animated replays of games from a configured Chess.com username, and *Play puzzles*, *View alarms* and *Set alarm* buttons. Optionally offered as a clock style through `screen.face`.
3. **Alarm:** the add-on schedules its own alarm with the `timers` capability and plays the alarm sound. When it rings, it opens the puzzle board. The alarm stops only when the solution is played by touch.
4. **Puzzles:** the first alarm of the day uses `https://api.chess.com/pub/puzzle`. Later alarms use Lichess puzzles (CC0), cached ahead of time so the alarm works offline. A chess rules engine checks legal moves and the solution.
5. **Release and install:** build the ARM binary, publish a GitHub release with the binary, `addon.json` and an entry JSON with SHA-256 hashes, then install it on the Echo Show through **Install your own add-on**.

### Open questions

- Which Chess.com username should the background replays use?
- Should the chess alarm replace the existing Home Assistant math puzzle alarm, or run alongside it?
- Should the chess clock be a separate app opened from the Add-ons drawer, or also a clock style like the Jarvis dashboard?
- Should the puzzle also be solvable by voice, like the current "the answer is …" alarm?

## Repository layout

```
docs/index.html   GitHub Pages project page
README.md         this file
```

## Credits

- Original chess alarm clock: [kit (@kitscreates) on Instagram](https://www.instagram.com/reel/Dhb88IWtVRO/). Design inspired by Chess.com.
- Puzzle and game data: [Chess.com Published-Data API](https://www.chess.com/news/view/published-data-api), [Lichess open database](https://database.lichess.org/#puzzles) (CC0).
- Add-on platform: [TECHO5](https://github.com/HuskerMinion/techo5).

Independent recreation, not affiliated with Chess.com, Lichess or the reel's creator.
