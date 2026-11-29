# VHS with zsh and git, which the recording needs: zhist runs in zsh, and
# names repositories by their origin.
FROM ghcr.io/charmbracelet/vhs:v0.12.1
RUN apt-get update && apt-get install -y --no-install-recommends zsh git && rm -rf /var/lib/apt/lists/*
