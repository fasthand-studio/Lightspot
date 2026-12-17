# Contributing

Thanks for helping! Lightspot aims to stay small, dependency-free and fast.

## Setup

```powershell
git clone https://github.com/fasthand-studio/Lightspot.git
cd Lightspot
go vet ./...
go build -ldflags "-H=windowsgui -s -w" -trimpath -o Lightspot.exe .
```

Go 1.23+ on Windows is required.

## Guidelines

- No new dependencies and no cgo.
- Keep memory use low: free buffers when hidden, avoid long-lived caches.
- Prefer data (JSON) to hard-coded names; Lightspot is meant to work for everyone.
- Pass pointers to Windows through `ptr(...)` so they stay valid during the call.
- Run `gofmt` and `go vet` before opening a pull request.

## Pull requests

Describe what changed and why, and say how you tested it. For UI changes, add a screenshot.

## Reporting bugs

Open an issue with your Windows version, what you did, what you expected, and the contents of `%APPDATA%\Lightspot\crash.log` if it exists.
