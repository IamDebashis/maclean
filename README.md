# Maclean

Maclean shows which files and folders use the space on your Mac, and lets you delete them one by one or many at once.
It is a single Go binary with a React frontend embedded in it.

## Use

You need Go 1.27, Node 24 and macOS 15 or later.

```sh
make build
./bin/maclean              # Opens the browser, where you pick a folder.
./bin/maclean ~/Downloads  # Scans a folder right away.
```

Flags: `-port 8080` listens on a fixed port, `-no-open` does not open the browser.

- **This folder** lists the folder you are in. Click a folder to go into it.
- **All files inside** lists every file at any depth, largest first.
- Tick items to select them, also across folders. Shift-click selects a range.
- Deleting asks for confirmation, and moves items to the Trash unless you choose to delete permanently.
  The Trash keeps using the space until you empty it.

macOS hides some folders from apps.
To include them, give your terminal Full Disk Access in System Settings > Privacy & Security.

## How sizes are measured

- Sizes are the space allocated on disk, so they can differ from the length of a file.
- A file with several hard links is counted once.
- Symlinks and other volumes are not followed.
- Copies made by APFS share their space until they change, but each one is counted in full.
  Deleting one can free less than shown.

## Safety

- The server only listens on 127.0.0.1, and each launch requires a new secret token, so websites and other users cannot call it.
- Only items inside the scanned folder can be deleted.
- System folders, your home folder, its standard folders such as Documents and Library, and your keychains cannot be deleted.
  The rules are in `internal/remove/guard.go`.

## Develop

```sh
make dev   # Go API and Vite with hot reload.
make test
make lint
```

| Path | Content |
| --- | --- |
| `main.go` | Flags, startup and shutdown |
| `internal/scan` | Measures a folder tree |
| `internal/remove` | Deletes items and guards protected paths |
| `internal/server` | HTTP API |
| `web` | React frontend, and the Go package that embeds it |
| `web/src/components/ui` | shadcn/ui components, added with `npx shadcn@latest add <name>` in `web` |
