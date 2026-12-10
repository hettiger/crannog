# Give the agent images and files from the Mac

- **Actor:** User
- **Features:** [paste](../features/paste.md)

## Goal

While an agent works in a crannog, the user shows it what is on their
Mac: a screenshot of a bug, an image from the browser, a design file, a
folder of examples. The agent reads them like any file in the crannog.

## Scenario

1. The user copies a screenshot, or files and folders in the Finder.
2. The user runs `crannog paste` in the repository.
3. The user pastes the paths now on the clipboard into the agent's
   session with Cmd+V; the agent attaches images and reads the files.

## Acceptance criteria

- Works with every agent that takes file paths, without changes to the
  agent.
- Only what the user pastes reaches the crannog, only when the user runs
  `crannog paste`; nothing in the crannog can read the Mac's clipboard.
- Host code never writes into a directory the crannog can write to.
