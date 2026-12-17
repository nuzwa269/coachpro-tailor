#!/bin/sh
# Builds both Windows programs into dist/ (works on Linux, macOS or Windows with Go 1.27+).
# Icons/version info: go install github.com/tc-hib/go-winres@latest, then this script.
set -e
cd "$(dirname "$0")"
for d in cmd/coachpro cmd/keygen; do (cd "$d" && go-winres make --arch amd64); done
mkdir -p dist
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/CoachproTailor.exe ./cmd/coachpro
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/CoachproKeyMaker.exe ./cmd/keygen
go test ./...
echo "Built dist/CoachproTailor.exe (prepare it with the Key Maker before giving it to shops) and dist/CoachproKeyMaker.exe"
