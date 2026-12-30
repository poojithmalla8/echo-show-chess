# Echo Show Chess Alarm Clock

A chess alarm clock that only turns off once you solve a chess puzzle, built as an **add-on application** for an Echo Show 5 running TECHO5.

**Project page:** https://poojithmalla8.github.io/echo-show-chess/
**Release:** https://github.com/poojithmalla8/echo-show-chess/releases/tag/v0.1.0

> Status: add-on `chess-alarm` v0.1.0 is built, tested against the TECHO5 fake add-on daemon, and published as a release. It has **not** been installed on the Echo Show yet.

## What it does

- **Clock screen** with the time, date, the next alarm, and a chess-themed background that replays games from a Chess.com account (or three famous games when no username is set). Buttons: *Play puzzles*, *View alarms*, *Set alarm*.
- **Alarms** set on the screen: hour and minute, Every day / Weekdays / Weekends, on/off. Saved on the device.
- **Puzzle alarm:** when an alarm rings, a chess puzzle is shown. Tap a piece, then where it goes. A wrong move counts as a miss and the alarm keeps going. The opponent's reply is played automatically. The alarm stops only when the puzzle is solved, then shows "Good morning!".
- **Puzzles:** the first alarm of the day uses the Chess.com daily puzzle. Later alarms use puzzles from the Lichess open puzzle database (600 puzzles rated 700–1700 are bundled, so the alarm works offline).
- **Two ways to open it:** an app tile in the **Add-ons** drawer, and a clock style, **Chess Alarm (Add-on)**.
- **Home Assistant commands:** `ring` starts the alarm and opens the puzzle page; `show` opens the chess alarm page. A command sent from Home Assistant counts as a person asking, so the page can be brought up. This is how the Home Assistant alarm now opens the chess alarm (see below).

## Preview

Screenshots from the TECHO5 fake add-on daemon (not from the physical Echo Show).

| Clock | Set alarm | Alarm ringing |
|---|---|---|
| ![Clock](docs/screenshots/05-clock-with-alarm.png) | ![Set alarm](docs/screenshots/02-set-alarm.png) | ![Alarm ringing](docs/screenshots/06-alarm-ringing.png) |

| After the first move | Solved | Alarms |
|---|---|---|
| ![After first move](docs/screenshots/08-alarm-after-first-move.png) | ![Solved](docs/screenshots/09-solved.png) | ![Alarms](docs/screenshots/04-alarms.png) |

## Known limitation: the board

The puzzle board is drawn as **dark circles with letter pieces** (uppercase = White, lowercase = Black), not as a classic green-and-cream board with piece pictures. TECHO5 only lets tappable squares be buttons, and it draws buttons as opaque pills; squares also have to be at least 60 px so taps do not overlap. The device font does not draw chess symbols, so pieces are shown as letters. The clock background uses real piece pictures.

## Install on the Echo Show

1. Open the Echo Show's TECHO5 setup page and go to **System → Add-ons**.
2. Choose **Install your own add-on** and enter this address:
   ```
   https://github.com/poojithmalla8/echo-show-chess/releases/download/v0.1.0/chess-alarm-entry.json
   ```
3. Press **Look at it**, check the details (no ports, not root, 48 MB memory), tick the box and press **Install**.
4. Open **Chess Alarm** from the **Add-ons** tab of the drawer (swipe in from the right edge), or pick **Chess Alarm (Add-on)** as the clock style.
5. Optional: in the add-on's settings, set the Chess.com username, puzzle difficulty and alarm sound.

### Settings

| Setting | Type | Default | Meaning |
|---|---|---|---|
| `chesscom_username` | text (max 64) | empty | Chess.com account whose recent games are replayed in the background. Empty: famous games (Immortal Game, Evergreen Game, Opera Game). |
| `puzzle_level` | easy / medium / hard / any | medium | Difficulty of the Lichess puzzles. |
| `alarm_sound` | on/off | on | Keep playing the alarm sound until the puzzle is solved. |

### Commands

| Command | What it does |
|---|---|
| `ring` | Starts the chess alarm with a puzzle and opens the puzzle page. |
| `show` | Opens the chess alarm page. |

From Home Assistant:

```yaml
action: esphome.jarvis_addon_command
data:
  addon: chess-alarm
  command: ring
  args: ""
```

Each command also gets a Home Assistant button, for example `button.jarvis_addon_chess-alarm_ring`.

## Home Assistant: replacing the math puzzle alarm

The Home Assistant math puzzle alarm in [`poojithmalla8/jarvis-local-voice-assistant`](https://github.com/poojithmalla8/jarvis-local-voice-assistant) has been replaced by the chess alarm:

- The math alarm helpers, its schedule and repeating announcement, its trigger and dismiss scripts, and the "the answer is …" dismissal are removed. Saying "the answer is …" now replies that the math alarm was replaced by the chess alarm.
- New scripts `script.jarvis_chess_alarm_ring` and `script.jarvis_chess_alarm_show` call the chess alarm's `ring` and `show` commands.
- The alarm button on the Jarvis dashboard now opens the chess alarm page.

The chess alarm's own alarms are set on the chess alarm screen.

## The original project

The idea comes from an Instagram reel by [kit (@kitscreates)](https://www.instagram.com/reel/Dhb88IWtVRO/), posted December 27, 2026: a chess alarm clock on an ESP32 with a built-in touch display and speaker, Chess.com styling, background replays of a Chess.com account's games, and an alarm that stops only when a puzzle is solved. The first alarm of the day uses the Chess.com daily puzzle; later ones use the Lichess puzzle library. The creator's code is only shared by DM, so this is an independent recreation.

## Build

```sh
cd chess-alarm
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags='-s -w' -o dist/chess-alarm-arm .
```

`go.mod` points the TECHO5 add-on API at a local checkout (`replace github.com/HuskerMinion/techo5 => /workspace/techo5-src`).

## Repository layout

```
chess-alarm/            add-on source, addon.json, bundled puzzles and piece images
chess-alarm/dist/       ARM binary and entry JSON for the release
docs/index.html         GitHub Pages project page
docs/screenshots/       preview screenshots from the fake add-on daemon
README.md               this file
```

## Credits

- Original chess alarm clock: [kit (@kitscreates) on Instagram](https://www.instagram.com/reel/Dhb88IWtVRO/). Design inspired by Chess.com.
- Puzzle and game data: [Chess.com Published-Data API](https://www.chess.com/news/view/published-data-api), [Lichess open database](https://database.lichess.org/#puzzles) (CC0).
- Chess rules: [github.com/notnil/chess](https://github.com/notnil/chess).
- Add-on platform: [TECHO5](https://github.com/HuskerMinion/techo5).

Independent recreation, not affiliated with Chess.com, Lichess or the reel's creator.
