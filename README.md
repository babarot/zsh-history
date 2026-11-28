# zsh-history

> [!NOTE]
> zsh-history is being rewritten, and nothing here works yet. The old version, which kept the history in SQLite, is at the tag [`legacy`](https://github.com/babarot/zsh-history/tree/legacy).

`zhist` searches your zsh history in place, on the command line, and narrows it down to the commands you ran in the directory or the git repository you are in. It reads `$HISTFILE` as zsh writes it and keeps only where each command was run beside it.

## Development

The tasks are in `mise.toml`: `mise tasks` lists them, and `mise run test`, `mise run lint` and `mise run vuln` are what CI runs. How the packages depend on each other is in [docs/architecture.md](docs/architecture.md).

## License

[MIT](LICENSE)
