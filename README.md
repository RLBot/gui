# RLBotGUI

The official GUI for [RLBot](https://rlbot.org) v5. The RLBot GUI features:

- Easy match launching: drag-&-drop bots and human onto teams and press start.
- All match settings and mutators configurable with presets of official Rocket League game modes.
- Automatic download of verified bots from https://github.com/RLBot/botpack.
- Loadout editor to easily design your bot's loadout.
- A state-setting sandbox where you can drag-&-drop cars on the field, replay scenarios, run commands, and toggle rendering.

To use the RLBot GUI as a player or bot developer, please download the installer at https://rlbot.org/.

## Development

The RLBot GUI is built with:

* [Go](https://golang.org)
* [Wails](https://wails.io/) v3
* [Svelte](https://svelte.dev)

This project is built using a [justfile](https://github.com/casey/just). Run `just build` to build, `just dev` to run in dev mode,
`just lint` to lint and `just format` to format. Remember to
[install dependencies](#Installing-build-dependencies) first.

### Update item data

Use BakkesMod to update the item list:

1. Install and run BakkesMod.
2. Start Rocket League.
3. Press `F6` to open the BakkesMod console.
4. Enter `dumpitems`.
5. Copy the generated `items.csv` from the Rocket League `Win64` directory to
   `frontend/src/assets/items.csv`.
6. Convert the file to UTF-8:

```bash
uv run scripts/reencode_items_csv.py
```

The script converts the Windows-1252 file to UTF-8 in place.

### Installing build dependencies

1. Install Go 1.26 or later.
2. Install the Wails CLI version that matches `go.mod`:
   `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0`.
3. Install the platform build dependencies:
   * Ubuntu (Linux): `libgtk-3-dev`, `libwebkit2gtk-4.1-dev`, and `liblzma-dev`.
   * Windows (MSYS2): `mingw-w64-x86_64-xz` (or `mingw-w64-ucrt-x86_64-xz` for UCRT64).
4. Install [Node.js](https://nodejs.org/en) and [pnpm](https://pnpm.io/installation).
5. Run `pnpm --dir frontend install`.

On Linux, `just dev` and `just build linux` select GTK 3.
Use `go test -tags gtk3 ./...` to run the Go tests with the same toolkit.

### Linux runtime dependencies

* liblzma5 (usually installed already)
* Either [zenity, matedialog or qarma](https://github.com/ncruces/zenity?tab=readme-ov-file#benefits-of-the-go-package)

### Deployment

1. Create a GitHub release or prerelease. Use any valid Git tag for a commit that contains the [release workflow](.github/workflows/release.yml).
2. Publish the release. Saving a draft or pushing a tag does not start the build.
3. Check **Release binaries** in the **Actions** tab. The release is visible before the binaries are ready.

GitHub Actions runs `just build linux` and `just build windows` in separate Ubuntu 22.04 containers.
It cross-compiles the Windows binary with MinGW-w64.
Both targets use AMD64. The Linux binary must not require glibc symbols newer than `GLIBC_2.34`.

After both builds pass, the workflow attaches `rlbotgui` and `rlbotgui.exe` to the release.
If a job fails, select **Re-run failed jobs** in Actions.
The upload skips identical files and stops if an existing file has different contents.
