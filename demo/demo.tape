# Morarix demo recording script — records the exact "why morarix" story:
# a real Postgres dependency provisioned and health-checked, tests run
# against it unmodified, then torn down. Nothing here is scripted output;
# every command is real.
#
# Run with: vhs demo/demo.tape   (https://github.com/charmbracelet/vhs)
#
# Prerequisites:
#   - vhs installed (`go install github.com/charmbracelet/vhs@latest`, or
#     see the VHS README for ttyd/ffmpeg deps)
#   - a running Docker daemon
#   - `morarix` built and on PATH: `go build -o morarix ./cmd/morarix`
#     from the repo root, then add it to PATH for this shell
#   - run from the parent directory containing both `morarix` and
#     `morarix-examples` checked out as siblings (this script assumes
#     `../morarix-examples/go-postgres` is at that relative path)
#
# Postgres health-check time varies a lot by Docker host — typically a few
# seconds on native Linux, up to ~60s on Windows/WSL2 Docker Desktop (see
# CLAUDE.md's note on virtiofs/overlay I/O). The Sleep after `morarix up`
# below is tuned for a fast host; raise it if recording on Windows/WSL2, or
# speed the resulting GIF up in post (e.g. `gifsicle -O3`) rather than
# recording a slow middle section.
#
# Windows note: `Set Shell "bash"` here would resolve to the WSL launcher
# (C:\Windows\System32\bash.exe), not Git Bash — vhs invokes it directly on
# Windows regardless of PATH. If your default WSL distro has no real
# /bin/bash (e.g. Docker Desktop's `docker-desktop` distro), recording dies
# instantly with an execvpe error. `Set Shell "powershell"` sidesteps this
# entirely — every command below (`cd`, `cat` as a PowerShell alias, and
# the two binaries) works identically under it. Switch back to "bash" if
# recording on Linux/macOS.

Output demo.gif

Set Shell "powershell"
Set FontSize 18
Set Width 1200
Set Height 650
Set Theme "Dracula"
Set Padding 20
Set TypingSpeed 60ms

Type "cd morarix-examples/go-postgres"
Enter
Sleep 500ms

Type "cat morarix.graph.json"
Enter
Sleep 2s

Type "morarix up"
Enter
# Provisions Postgres, waits for it to report healthy, writes .env.morarix.
# morarix prints the dependency table immediately, then nothing else until
# healthy — no spinner in between — so this Sleep must cover the *worst
# case* cold start, not the typical one, or the recording freezes on that
# table while later Type commands queue up at a still-busy prompt. Measured
# on Windows/WSL2 Docker Desktop: as low as ~13s warm, 90s+ observed cold.
# 45s is a deliberate margin above the documented ~60s worst case's low end;
# raise further if your recording still ends on the table.
Sleep 45s

Type "go test ./..."
Enter
# Runs main_test.go (data-access layer) and api_test.go (HTTP layer) against
# the real container morarix just provisioned — no mocks, no compose file.
Sleep 3s

Type "morarix down"
Enter
Sleep 2s
