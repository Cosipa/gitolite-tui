# gitolite-tui

Browse, search, and manage Gitolite repositories from your terminal. Built with
Go and [Bubble Tea](https://github.com/charmbracelet/bubbletea), with both an
interactive TUI and script-friendly commands.

Based on [gucheen/gitolite-tui](https://github.com/gucheen/gitolite-tui), with
substantial changes to the interface and the implementation.

![](https://private-user-images.githubusercontent.com/219423800/735457743-7aeddb2c-ef10-4fad-ae93-9a4f5eae36eb.png?jwt=eyJ0eXAiOiJKV1QiLCJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJnaXRodWIuY29tIiwiYXVkIjoicmF3LmdpdGh1YnVzZXJjb250ZW50LmNvbSIsImtleSI6ImtleTUiLCJleHAiOjE3OTY4MjAxNjgsIm5iZiI6MTc5NjgxOTg2OCwicGF0aCI6Ii8yMTk0MjM4MDAvNzM1NDU3NzQzLTdhZWRkYjJjLWVmMTAtNGZhZC1hZTkzLTlhNGY1ZWFlMzZlYi5wbmc_WC1BbXotQWxnb3JpdGhtPUFXUzQtSE1BQy1TSEEyNTYmWC1BbXotQ3JlZGVudGlhbD1BS0lBVkNPRFlMU0E1M1BRSzRaQSUyRjIwMjYxMjA5JTJGdXMtZWFzdC0xJTJGczMlMkZhd3M0X3JlcXVlc3QmWC1BbXotRGF0ZT0yMDI2MTIwOVQxMjM3NDhaJlgtQW16LUV4cGlyZXM9MzAwJlgtQW16LVNpZ25hdHVyZT05NTg5OWQ5MTkwNjJmZmFhOWQzN2M5MDUyYzA1MTg3N2VmYzZjZGVlM2U0MzZjNzhhZTc1OTQyOTZmOWU5MmI3JlgtQW16LVNpZ25lZEhlYWRlcnM9aG9zdCZyZXNwb25zZS1jb250ZW50LXR5cGU9aW1hZ2UlMkZwbmcifQ.kBJQhYxKiaTodWoUG10go4Y3VzJ11mNYV0SLxq5HFME)

## Why this fork?

This fork focuses on repository organization, explicit control over previews,
and a reworked TUI implementation:

- **Folder-first browsing:** navigate slash-delimited repository names as a
  tree.
- **Reworked interaction:** revised search, keyboard navigation, scrolling,
  help, and commit previews.
- **Restructured internals:** split the TUI into focused components and expand
  regression tests for navigation, rendering, and descriptions.
- **Improved UI look:** this is subjective of course, screenshot above.
- **Packaging and tools:** Nix flake packaging and `serie` history browsing,
  alongside `tig`.

## Features

- Browse accessible repositories in a searchable folder tree.
- Preview recent commits and show or edit repository descriptions on demand.
- Copy SSH clone URLs or clone repositories into your working directory.
- Open cached repositories in `tig` or `serie`.
- Create repositories allowed by Gitolite wildcard rules, move repositories to
  trash, and restore them.
- Use the same repository operations from the command line.

The layout adapts to your terminal: wide terminals show a side-by-side commit
preview; narrow terminals show it below the list.

## Requirements

- `git` and `ssh` on your `PATH`.
- SSH access to a Gitolite server. For example, this should list your
  repositories:

  ```sh
  ssh git@git.example.com info
  ```

Optional tools:

- [`tig`](https://github.com/jonas/tig) or
  [`serie`](https://github.com/lusingander/serie) for external history browsing.
- A clipboard helper for copying clone URLs: `wl-copy`, `xclip`, or `xsel` on
  Linux; `pbcopy` on macOS; PowerShell on Windows.

## Installation

### Go

With Go 1.24 or newer, install from GitHub:

```sh
go install github.com/Cosipa/gitolite-tui@latest
```

Or install from a local checkout:

```sh
go install .
```

Make sure your Go binary directory (`$(go env GOPATH)/bin` by default) is on
`PATH`.

### Nix

The flake supports x86-64 and AArch64 Linux and bundles `git`, `ssh`, `tig`, and
`serie`. Add it to your existing flake's inputs:

```nix
inputs.gitolite-tui = {
  url = "github:Cosipa/gitolite-tui";
  inputs.nixpkgs.follows = "nixpkgs";
};
```

If you pass your flake inputs then you can use its package output in your NixOS
configuration, if you use home manager it works similarly:

```nix
environment.systemPackages = with pkgs; [
  inputs.gitolite-tui.packages.${pkgs.stdenv.hostPlatform.system}.gitolite-tui
];

home.packages = with pkgs; [
  inputs.gitolite-tui.packages.${pkgs.stdenv.hostPlatform.system}.gitolite-tui
];
```

Or run without installing to try it out:

```sh
nix run github:Cosipa/gitolite-tui -- --host git.example.com
```

From a local checkout, use `nix run . -- --host git.example.com` to run. To
build only, use `nix build .`; the executable will be available at
`result/bin/gitolite-tui`. These commands require flakes to be enabled.

## Quick start

Configure your host and open the TUI:

```sh
gitolite-tui --host git.example.com
```

The SSH user defaults to `git`. Use `--user USER` if your server uses another
account. Host and user flags must appear before the command.

Settings supplied with `--host` or `--user` are saved in
`~/.config/gitolite-tui/config.json`, so subsequent launches only need:

```sh
gitolite-tui
```

If you want to override the saved settings without saving them, you may set
`GITOLITE_HOST` and `GITOLITE_USER`.

Press `?` for shortcuts.

Use `gitolite-tui --help` for usage or `gitolite-tui --version` for the version.

## Gitolite server setup

Browsing requires the standard `info` command and repository read access.
Creation, descriptions, and trash management additionally require the
corresponding `create`, `desc`, and `D` commands to be enabled in the server's
`.gitolite.rc`, along with the relevant repository permissions. Creating a
repository requires a matching wildcard rule that allows you to create it.

Deletion uses recoverable `D trash` only; the application never runs permanent
`D rm` deletion.

The description editor accepts Unicode, but stock Gitolite rejects non-ASCII
characters in SSH commands, including descriptions. Use ASCII descriptions
unless your server has been configured to accept otherwise.

## Configuration and cache

On Linux, settings and cached repositories are stored at:

| Data                | Location                             |
| ------------------- | ------------------------------------ |
| Settings            | `~/.config/gitolite-tui/config.json` |
| Cached repositories | `~/.cache/gitolite-tui/repos`        |

Configuration precedence is command-line flags > environment variables.

> Use `GITOLITE_HOST` and `GITOLITE_USER` to override saved settings without
> changing them; supplying `--host` or `--user` saves the effective
> configuration.

Repository caches are shallow bare clones with a depth of 100 commits, separate
from repositories cloned into your working directory. The default log preview
limit is 30 commits; set `log_limit` in `config.json` to change it.

## Development

```sh
go test ./...
go vet ./...
go build ./...
```

## License

[MIT](LICENSE). Original project by Cheng Gu; upstream copyright and license
notices are preserved.
