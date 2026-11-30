# crannog's default image: Debian with Claude Code, Codex, OpenCode and Pi.
# Each agent has its own block below and can be removed on its own.
FROM debian:trixie-slim

# --- Base --------------------------------------------------------------------
# openssh-server serves the SSH causeway: crannog runs sshd -i per
# connection through container exec, no SSH service runs.
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates curl git sudo zsh procps iproute2 netcat-openbsd \
      xz-utils unzip less bubblewrap ripgrep fd-find openssh-server \
 && rm -rf /var/lib/apt/lists/* \
 && ln -s /usr/bin/fdfind /usr/local/bin/fd

# C.UTF-8 ships with libc: Powerlevel10k and lsd need a UTF-8 locale.
ENV LANG=C.UTF-8

# --- Tools -------------------------------------------------------------------
# For agents: jq, make, a C toolchain (cgo, go test -race), shellcheck,
# python3 for scripts. For people in a session: fzf, zoxide, lsd, bat, htop
# and zsh plugins, see zshrc.
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      jq make gcc libc6-dev file tree patch shellcheck python3 \
      fzf zoxide lsd bat htop \
      zsh-autosuggestions zsh-syntax-highlighting \
 && rm -rf /var/lib/apt/lists/* \
 && ln -s /usr/bin/batcat /usr/local/bin/bat

# The agent user. The crannog is the security boundary, so the agent may use
# sudo, e.g. to install packages.
RUN useradd -m -s /bin/zsh -u 1000 agent \
 && echo 'agent ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/agent \
 && chmod 0440 /etc/sudoers.d/agent

# sudo resets the environment. Keep the proxy variables, otherwise commands
# run with sudo (e.g. apt-get) bypass the proxy and cannot reach anything.
RUN echo 'Defaults env_keep += "HTTP_PROXY HTTPS_PROXY NO_PROXY http_proxy https_proxy no_proxy"' \
      > /etc/sudoers.d/proxy \
 && chmod 0440 /etc/sudoers.d/proxy

# Node.js (needed by Pi, useful for most projects). Debian's is too old.
RUN set -eu; \
    base=https://nodejs.org/dist/latest-v24.x; \
    file="$(curl -fsSL "$base/SHASUMS256.txt" | awk '/linux-arm64\.tar\.xz$/ {print $2}')"; \
    curl -fsSL "$base/$file" -o /tmp/node.tar.xz; \
    curl -fsSL "$base/SHASUMS256.txt" | grep " $file\$" | sed "s| $file\$| /tmp/node.tar.xz|" | sha256sum -c -; \
    tar -xJf /tmp/node.tar.xz -C /usr/local --strip-components=1 \
      --exclude CHANGELOG.md --exclude README.md --exclude LICENSE; \
    rm /tmp/node.tar.xz

# --- Go ----------------------------------------------------------------------
# Pinned: go.mod's go line must not be newer, GOTOOLCHAIN=local in config.yml
# (the proxy does not allow toolchain downloads). The checksum comes from
# go.dev's download list.
ARG GO_VERSION=1.27.4
RUN set -eu; \
    file="go${GO_VERSION}.linux-$(dpkg --print-architecture).tar.gz"; \
    sum="$(curl -fsSL 'https://go.dev/dl/?mode=json&include=all' \
      | jq -r --arg f "$file" '.[].files[] | select(.filename == $f) | .sha256')"; \
    [ -n "$sum" ]; \
    curl -fsSL "https://dl.google.com/go/$file" -o /tmp/go.tar.gz; \
    echo "$sum  /tmp/go.tar.gz" | sha256sum -c -; \
    tar -xzf /tmp/go.tar.gz -C /usr/local; \
    rm /tmp/go.tar.gz
ENV PATH="/usr/local/go/bin:/home/agent/go/bin:${PATH}"

# gopls, built with the Go above, with throwaway caches.
ARG GOPLS_VERSION=0.24.0
RUN GOTOOLCHAIN=local GOBIN=/usr/local/bin \
    GOMODCACHE=/tmp/go-mod GOCACHE=/tmp/go-build \
    go install "golang.org/x/tools/gopls@v${GOPLS_VERSION}" \
 && rm -rf /tmp/go-mod /tmp/go-build

# golangci-lint from its release, as its docs recommend (go install is
# unsupported). The checksum is the release's, for linux-arm64 like Node.js.
ARG GOLANGCI_LINT_VERSION=2.15.0
ARG GOLANGCI_LINT_SHA256=b4d8f17068b35ee6060cc2f69a16fb48740d706fbba81661c318649c114a6998
RUN set -eu; \
    name="golangci-lint-${GOLANGCI_LINT_VERSION}-linux-arm64"; \
    curl -fsSL "https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}/$name.tar.gz" \
      -o /tmp/golangci-lint.tar.gz; \
    echo "${GOLANGCI_LINT_SHA256}  /tmp/golangci-lint.tar.gz" | sha256sum -c -; \
    tar -xzf /tmp/golangci-lint.tar.gz -C /usr/local/bin --strip-components=1 \
      "$name/golangci-lint"; \
    rm /tmp/golangci-lint.tar.gz

# --- Neovim ------------------------------------------------------------------
# Not in Debian trixie. From its release; the checksum is the one GitHub
# shows for the asset. Plugin managers cannot reach GitHub from the crannog.
ARG NVIM_VERSION=0.12.6
ARG NVIM_SHA256=8f1f64a0bdb97247034038c3823c6cbad5bdf9ecd5751b85494b71c3ee04c815
RUN set -eu; \
    curl -fsSL "https://github.com/neovim/neovim/releases/download/v${NVIM_VERSION}/nvim-linux-arm64.tar.gz" \
      -o /tmp/nvim.tar.gz; \
    echo "${NVIM_SHA256}  /tmp/nvim.tar.gz" | sha256sum -c -; \
    tar -xzf /tmp/nvim.tar.gz -C /usr/local --strip-components=1; \
    rm /tmp/nvim.tar.gz
ENV EDITOR=nvim VISUAL=nvim

# --- Shell -------------------------------------------------------------------
# Powerlevel10k and fzf-tab are not in Debian: tags, checked against their
# commits. gitstatusd, which Powerlevel10k would download from GitHub on the
# first prompt, is fetched now; its installer verifies the checksum.
RUN set -eu; \
    dir=/usr/local/share/zsh/plugins; \
    clone() { \
      git -c advice.detachedHead=false clone -q --depth 1 --branch "$2" \
        "https://github.com/$1.git" "$dir/${1#*/}"; \
      [ "$(git -C "$dir/${1#*/}" rev-parse HEAD)" = "$3" ]; \
      rm -rf "$dir/${1#*/}/.git"; \
    }; \
    clone romkatv/powerlevel10k v1.21.0 50a35cc8d9f1488d18fb8aea6cddcfc31189cc9f; \
    clone Aloxaf/fzf-tab v1.3.0 d7e0234614dbe5369fdd760907d12c0e05a4dccc; \
    GITSTATUS_CACHE_DIR="$dir/powerlevel10k/gitstatus/usrbin" \
      "$dir/powerlevel10k/gitstatus/install" -f
COPY --chown=agent:agent zshrc /home/agent/.zshrc
COPY --chown=agent:agent p10k.zsh /home/agent/.p10k.zsh

COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 0755 /usr/local/bin/entrypoint.sh

USER agent
WORKDIR /home/agent
# Agents install into the agent user's home so they can update themselves.
ENV PATH="/home/agent/.local/bin:${PATH}"
RUN npm config set prefix /home/agent/.local

# --- Claude Code -------------------------------------------------------------
RUN curl -fsSL https://claude.ai/install.sh | bash

# --- Codex -------------------------------------------------------------------
RUN curl -fsSL https://chatgpt.com/codex/install.sh | CODEX_NON_INTERACTIVE=1 sh

# --- OpenCode ----------------------------------------------------------------
# The installer puts the binary in ~/.opencode/bin, which a login shell does
# not have in PATH.
RUN curl -fsSL https://opencode.ai/v2/install | bash \
 && ln -s /home/agent/.opencode/bin/opencode /home/agent/.local/bin/opencode

# --- Pi ----------------------------------------------------------------------
RUN npm install -g --ignore-scripts @earendil-works/pi-coding-agent \
 && npm cache clean --force

CMD ["/usr/local/bin/entrypoint.sh"]
