# Demo recording

`demo.tape` is a [VHS](https://github.com/charmbracelet/vhs) script that
records the real `morarix up` → test → `morarix down` flow against the
`go-postgres` reference example — no scripted/fake terminal output, every
command in the recording actually runs.

## Recording it

```
go install github.com/charmbracelet/vhs@latest   # if not already installed
go build -o morarix ./cmd/morarix                 # from the morarix repo root
export PATH="$PWD:$PATH"                          # so `morarix` resolves in the recording

# from the parent directory containing both `morarix` and `morarix-examples`
# checked out as siblings:
vhs morarix/demo/demo.tape
```

This produces `demo.gif`. Requires a running Docker daemon.

## Once you have `demo.gif`

Drop it in this directory and reference it from the top of the main
`README.md`, e.g.:

```markdown
![morarix demo](demo/demo.gif)
```

If the recording came out slower than you'd like (Postgres health-check
time varies a lot by Docker host — see the note in `demo.tape`), speed the
GIF up in post rather than re-recording on a faster host every time, e.g.:

```
gifsicle -O3 --colors 256 demo.gif -o demo.gif
```
