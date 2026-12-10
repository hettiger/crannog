# crannog knowledge base

This directory documents what crannog is, the terms we use, the decisions we
made, and the features and use cases it covers.

## Overview

crannog is a Go CLI that lets coding agents work autonomously inside sandboxes.

The name refers to the [crannog](https://en.wikipedia.org/wiki/Crannog), an
artificial island dwelling built in lakes, reachable only via a narrow
causeway. crannog builds such an island for an agent: an isolated place where it
can work safely. The only ways in and out are a few controlled connections
(git, a network proxy, optionally volume mounts), and the human
controls all of them.

Each crannog runs in its own lightweight VM via Apple Containers, so crannog
requires macOS 26 or later on Apple Silicon
([ADR 0008](decisions/0008-apple-containers-runtime.md)). Network access goes
through iron-proxy, which also injects credentials so they never enter the
crannog ([ADR 0009](decisions/0009-iron-proxy-proxy-causeway.md)). Agents keep
their logins in a shared agent home
([ADR 0011](decisions/0011-agent-home.md)), and all crannogs of a
repository share a directory at `/shared`
([ADR 0035](decisions/0035-shared-directory.md)). Code enters and leaves a crannog
through plain git remotes, via a remote helper over `container exec`; crannog
does not touch the user's SSH configuration
([ADR 0015](decisions/0015-git-causeway.md)). Users who want to work in a
crannog with an editor or other SSH-based tools of their Mac include
crannog's SSH config in theirs; SSH then also runs over `container exec`,
without a port ([ADR 0032](decisions/0032-ssh-causeway.md)). On the host, crannog itself
runs in the macOS sandbox and can write files only where it has to
([ADR 0030](decisions/0030-seatbelt.md)), and it runs git, `container`
and `ssh` only through a fixed set of operations
([ADR 0031](decisions/0031-process-starts.md)).

Each repository configures its crannogs in `.crannog/` (image, environment,
mounts, proxy) ([ADR 0023](decisions/0023-repository-configuration.md)),
and crannog only uses a version the user has approved
([ADR 0024](decisions/0024-setup-approval.md)); without one, a preset is
used ([ADR 0026](decisions/0026-presets.md)). Settings of the Mac, such as
the range the crannogs' networks get their subnets from
([ADR 0036](decisions/0036-network-subnets.md)), are in
`~/.crannog/config.yml`. Crannogs keep the
repository on a `/work` volume and agent state on a `/state` volume
([ADR 0018](decisions/0018-volumes-and-repository-path.md)). A repository has
one crannog per start branch
([ADR 0017](decisions/0017-one-crannog-per-start-branch.md)), which runs
only while a session does ([ADR 0019](decisions/0019-sessions-and-auto-stop.md)). The default
image ships Claude Code, Codex, OpenCode and Pi, which share their logins and
settings across crannogs and can call each other
([ADR 0028](decisions/0028-agents-in-the-default-image.md)).

Day to day, `crannog checkout [branch]` opens a session in the crannog of a
branch, building, rebuilding or starting it as needed, and `crannog merge [branch]`
fast-forwards the branch to the agent's work, `crannog push [branch]`
also pushes it. `crannog refresh [branch]` updates a running crannog with
the user's branches and tags ([ADR 0027](decisions/0027-cli-commands.md)).
`crannog paste [branch]` copies the files or the image on the Mac's
clipboard into a running crannog and puts their paths there on the
clipboard, for the agent ([ADR 0037](decisions/0037-paste-causeway.md));
it reads the clipboard through `crannog-macos`, crannog's way into the
frameworks of macOS ([ADR 0038](decisions/0038-crannog-macos.md)).

## Contents

| Path                               | Content                                   |
| ---------------------------------- | ----------------------------------------- |
| [glossary.md](glossary.md)         | Agreed domain terms and their meaning     |
| [decisions/](decisions/README.md)  | Architecture Decision Records (ADRs)      |
| [features/](features/README.md)    | Features, their status and behavior       |
| [use-cases/](use-cases/README.md)  | What users want to achieve with crannog   |
| [spikes/](spikes/README.md)        | Experiments that confirmed ADRs           |
