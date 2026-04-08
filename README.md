# good-claude-bad-claude

Physically pet or smack your MacBook to interact with [Claude Code](https://docs.anthropic.com/en/docs/claude-code).

Pat the laptop gently three times to encourage Claude. Smack it to interrupt and correct course.

Uses the built-in accelerometer in Apple Silicon MacBooks to detect gestures, then types the corresponding message into your active Claude Code session. A small animated Claude overlay appears on screen to acknowledge each interaction.



https://github.com/user-attachments/assets/0c99a69f-795f-41af-a1f1-f251c7bf27cd



## Compatible hardware

Apple Silicon MacBooks only:

- MacBook Air (M1, M2, M3, M4)
- MacBook Pro (M1, M2, M3, M4, all variants)

Intel MacBooks do not have the required accelerometer.

## Prerequisites

- macOS
- [Go 1.21+](https://go.dev/dl/)
- [Claude Code](https://docs.anthropic.com/en/docs/claude-code)

## Install

```bash
git clone https://github.com/Dimitrije-V/good-claude-bad-claude.git
cd good-claude-bad-claude

# Build both binaries
go build -o pet .
CGO_ENABLED=0 go build -o pet-sensor ./sensor/

# Set up accelerometer access (prompts for admin password)
# and add gesture definitions to ~/.claude/CLAUDE.md
./pet --install
```

## Usage

With Claude Code running in a terminal, start the gesture listener:

```bash
./pet
```

Then:

- **Pat gently 3 times** — sends `*pat pat pat*` to Claude. Claude acknowledges the encouragement and keeps going.
- **Smack hard once** — sends `*SMACK*` to Claude. Claude stops, explains what it was doing, and asks for new direction.

A small animated Claude character appears in the bottom-right corner of your screen to give visual and audio feedback for each gesture.

Press `Ctrl+C` to stop.

## How it works

1. `pet-sensor` reads the Apple Silicon accelerometer via shared memory (requires root, runs as setuid)
2. `pet` reads sensor events, classifies them as taps or smacks based on amplitude thresholds, and manages a transparent WebKit overlay for visual feedback
3. Detected gestures are typed into the active terminal window via macOS Accessibility (System Events)

## Credits
I was inspired by:
https://github.com/taigrr/spank/
https://github.com/GitFrog1111/badclaude

## License

MIT
