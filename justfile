# The oldest macOS that Go supports, as in Info.plist. Without it the linker warns about every file of the app.
export CGO_CFLAGS := if os() == "macos" { "-O2 -g -mmacosx-version-min=13.0" } else { "-O2 -g" }
export CGO_LDFLAGS := CGO_CFLAGS

# Builds the page into web/dist, from where Go embeds it.
web:
    cd web && npm install && npm run build

# Installs this checkout: the CLI into ~/.local/bin, where install.sh puts releases, and on a Mac the app into
# ~/Applications. They share the database, so they are installed together, the app first, as its build needs more.
# Restart a running app or `witt serve` to load it.
install: web install-app install-cli

# A copy renamed over the old binary, since overwriting a running one in place can get it killed on macOS.
[private]
install-cli:
    mkdir -p ~/.local/bin
    go build -trimpath -o ~/.local/bin/witt.new ./cmd/witt
    mv -f ~/.local/bin/witt.new ~/.local/bin/witt

[private]
[macos]
install-app:
    rm -rf ~/Applications/.witt.app.new
    mkdir -p ~/Applications/.witt.app.new/Contents/MacOS ~/Applications/.witt.app.new/Contents/Resources
    go build -tags production -trimpath -o ~/Applications/.witt.app.new/Contents/MacOS/witt-desktop ./cmd/witt-desktop
    cp cmd/witt-desktop/Info.plist ~/Applications/.witt.app.new/Contents/
    cp cmd/witt-desktop/icon.icns ~/Applications/.witt.app.new/Contents/Resources/
    codesign --force --sign - ~/Applications/.witt.app.new
    rm -rf ~/Applications/witt.app
    mv ~/Applications/.witt.app.new ~/Applications/witt.app

[private]
[linux]
install-app:

# Runs the server and the page together, at http://localhost and, for anyone on the local network, at this computer's IP.
# The notes are in .dev, not the real ones.
[parallel]
dev: dev-server dev-web

# Restarts on Go and SQL changes.
dev-server:
    WITT_HOME=.dev watchexec -r -e go,sql -- go run ./cmd/witt serve --addr 127.0.0.1:8081

# Serves the page with hot reload, with /api from dev-server.
dev-web:
    cd web && npm install && npm run dev

test:
    go vet ./...
    go test ./...

# Checks the page in Chrome, which must be installed. Apart from `test`, as it is slower.
test-web: web
    cd web && npm test

# A set of agents from ax/agents.ts.
agents := "default"

# To repeat one task: `just ax 5 change-line`, and with other agents: `just agents=compare ax 5 change-line`. The runs are
# kept in ax/results. Apart from `test`, as it uses the person's own limits.
# Gives agents tasks with the CLI on notes that are thrown away, and shows their calls, changes and tokens.
ax runs="1" task="*":
    AX_AGENTS={{quote(agents)}} AX_RUNS={{runs}} node --test ax/{{task}}.test.ts

# Compares the recorded runs between agents and builds of witt.
ax-summary:
    node ax/summary.ts
