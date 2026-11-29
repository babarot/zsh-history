# Changelog

## [v0.1.0](https://github.com/babarot/zsh-history/commits/v0.1.0) - 2026-11-29
### New Features
- Hash a command's text the same way in Go and in zsh by @babarot in https://github.com/babarot/zsh-history/pull/11
- Read the commands in $HISTFILE as zsh reads them back by @babarot in https://github.com/babarot/zsh-history/pull/12
- Read the records of where each command was run by @babarot in https://github.com/babarot/zsh-history/pull/13
- List the history narrowed to a directory or a repository by @babarot in https://github.com/babarot/zsh-history/pull/14
- Print the zsh code that passes $HISTFILE and the repository by @babarot in https://github.com/babarot/zsh-history/pull/15
- Record where each command zsh saves was run by @babarot in https://github.com/babarot/zsh-history/pull/16
- Answer the zsh widget's keys with frames for ZLE by @babarot in https://github.com/babarot/zsh-history/pull/17
- Search the history from ^R in place, on the command line by @babarot in https://github.com/babarot/zsh-history/pull/18
- Switch the search between global, dir and repo with Tab by @babarot in https://github.com/babarot/zsh-history/pull/19
- Hide a command from the search with ctrl+d by @babarot in https://github.com/babarot/zsh-history/pull/20
- Drop the records of commands no longer in $HISTFILE with zhist gc by @babarot in https://github.com/babarot/zsh-history/pull/21
- Check that the shell is set up for zhist with zhist doctor by @babarot in https://github.com/babarot/zsh-history/pull/22
- Release with tagpr and GoReleaser, as zhist by @babarot in https://github.com/babarot/zsh-history/pull/23
- Redraw the search after gomi's list, with syntax colors by @babarot in https://github.com/babarot/zsh-history/pull/25
- Read the look of the search from a config file by @babarot in https://github.com/babarot/zsh-history/pull/27
- Take the mouse in the search by @babarot in https://github.com/babarot/zsh-history/pull/28
- Add a vim mode to the search by @babarot in https://github.com/babarot/zsh-history/pull/31
- Set the keys of the search in the config by @babarot in https://github.com/babarot/zsh-history/pull/34
- Rewrite zsh-history as zhist by @babarot in https://github.com/babarot/zsh-history/pull/37
### Bug fixes
- Take ctrl+c as a key while the search is open by @babarot in https://github.com/babarot/zsh-history/pull/33
### Improvements
- Follow the terminal's size and say how many more candidates there are by @babarot in https://github.com/babarot/zsh-history/pull/26
- Draw the day headings in the rule's color by @babarot in https://github.com/babarot/zsh-history/pull/29
- Give each action of the search one key by @babarot in https://github.com/babarot/zsh-history/pull/30
- Show the three scopes for a moment when the scope changes by @babarot in https://github.com/babarot/zsh-history/pull/32
- Let the first ctrl+r show the scopes without changing them by @babarot in https://github.com/babarot/zsh-history/pull/35
### Refactorings
- Replace the old code with the foundation of the rewrite by @babarot in https://github.com/babarot/zsh-history/pull/10
### Others
- Selector UI by @babarot in https://github.com/babarot/zsh-history/pull/1
- misc/migrations.zsh: missing semicolon at the end of insert query by @haya14busa in https://github.com/babarot/zsh-history/pull/2
- close file by @mattn in https://github.com/babarot/zsh-history/pull/3
- Update the release and pull request setup by @babarot in https://github.com/babarot/zsh-history/pull/9
