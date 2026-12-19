# Builds the page into web/dist, from where Go embeds it.
web:
    cd web && npm install && npm run build

# Installs this checkout into ~/.local/bin, where install.sh puts releases. Restart a running `witt serve` to load it.
# A copy renamed over the old binary, since overwriting a running one in place can get it killed on macOS.
install: web
    mkdir -p ~/.local/bin
    go build -trimpath -o ~/.local/bin/witt.new ./cmd/witt
    mv -f ~/.local/bin/witt.new ~/.local/bin/witt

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
