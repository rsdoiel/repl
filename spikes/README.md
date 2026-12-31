# Spikes

Throwaway experiments, in their own module so they stay out of `repl`.

## cellbuf

Checks that text drawn into an Ultraviolet cell buffer can be read back for
selection.

```
go test -v ./cellbuf
```

## eventlog

Shows and records what a terminal or touch device sends. Run it once from each
terminal or device, giving each a different label:

```
go run ./eventlog tablet
```

Follow the list on screen, then press q. The events are in `events-tablet.log`.
