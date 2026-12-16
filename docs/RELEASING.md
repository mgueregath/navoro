# Releasing

Pushing a tag matching `vX.Y.Z` triggers [`.github/workflows/release.yml`](../.github/workflows/release.yml),
which builds the desktop app for macOS, Windows and Linux and publishes a GitHub Release with all artifacts
attached.

```bash
git tag v1.2.0
git push origin v1.2.0
```

This produces:

**Fresh-install artifacts** (what a user downloads from the Releases page the first time):
- `Navoro-mac.dmg` — universal (arm64 + amd64) build; signed and notarized once the macOS secrets below are
  set, ad-hoc-signed otherwise
- `Navoro-windows-x64.exe` — NSIS installer (unsigned until SignPath is approved, see below)
- `Navoro-linux-x64.AppImage`, `Navoro-linux-x64.deb`, `Navoro-linux-x64.rpm`

**In-app updater artifacts** (what an already-installed navoro downloads via the "Acerca de" modal → Buscar
actualizaciones; see [Updating](#updating) below):
- `Navoro-darwin-arm64-amd64.app.zip` — the same `.app` bundle, zipped
- `Navoro-windows-amd64-update.exe` — the bare `.exe` (no installer wrapper)
- `Navoro-linux-x64.AppImage` — reused as-is; it's already a swappable single-file binary
- `SHA256SUMS` — digests the updater verifies downloads against

## Updating

navoro embeds [Wails v3's built-in updater](https://v3.wails.io/tutorials/04-self-update-a-wails-app/)
(`github.com/wailsapp/wails/v3/pkg/updater`, already vendored at the pinned `go.mod` version — no extra
dependency). `main.go` wires it to the `mgueregath/navoro` GitHub Releases API (the `updateRepo` const) with
the release's `SHA256SUMS` as the integrity check (`github.Config.ChecksumAsset`). The version compared
against `tag_name` is baked in at build time via `-ldflags -X main.currentVersion=...` (see the `VERSION` var
in each `build/{darwin,windows,linux}/Taskfile.yml`, sourced from `git describe --tags`) — dev builds
(`go build .`, no ldflags) always report `"dev"`, which the provider treats as out-of-date so the update flow
is exercisable locally too.

Users trigger a check from the "Acerca de" modal ("Buscar actualizaciones" — `backend/app_update.go`,
`CheckForUpdates`), which opens the framework's built-in update window: it shows the release notes, downloads
and verifies the matching asset, and swaps it in on **Restart & Apply**.

Why the updater needs its own assets instead of reusing the DMG/installer:
- The updater only knows how to unpack `.zip`/`.tar.gz` (or take a bare file) before swapping — it can't
  mount a `.dmg` or invoke an NSIS installer. Hence the separate zipped `.app` and bare `.exe`.
- The default asset matcher picks a release asset by `GOOS`/`GOARCH` substring in the filename (`darwin`,
  `windows`, `linux`, `amd64`, `arm64` — with `x64`/`x86_64`/`aarch64` aliases). The macOS zip is named with
  **both** arch tokens since it's a universal binary that needs to match either host arch.
- The AppImage needs no separate asset: it's already a bare, swappable single-file binary, and its existing
  name (`Navoro-linux-x64.AppImage`) already contains matcher-recognized tokens (`linux`, `x64` as an
  `amd64` alias).
- `.deb`/`.rpm` have no auto-update path here — package-manager artifacts aren't something this updater (or
  any equivalent without a hosted APT/YUM repo) can swap in place. Users on those tracks reinstall the new
  `.deb`/`.rpm` manually.

## Required secrets (macOS signing & notarization) — optional

Without these, the macOS job still builds and publishes a `.dmg`/`.zip`, just ad-hoc-signed instead of signed
with a Developer ID + notarized. That's enough to run locally, but Gatekeeper will show an "unidentified
developer" warning on a machine that isn't yours (right-click → Open works around it once).

To remove that warning, set these under **Settings → Secrets and variables → Actions** on the `navoro` repo:

| Secret | Value |
| --- | --- |
| `MACOS_CERTIFICATE_P12` | `base64 -i DeveloperIDApplication.p12 \| pbcopy` output of your exported Developer ID Application certificate |
| `MACOS_CERTIFICATE_PASSWORD` | Password used when exporting the `.p12` |
| `MACOS_KEYCHAIN_PASSWORD` | Any password — only used to protect the throwaway CI keychain for the run |
| `MACOS_SIGN_IDENTITY` | Exact identity string, e.g. `Developer ID Application: Mirko Gueregat (TEAMID)` |
| `APPLE_ID` | Apple ID used for notarization |
| `APPLE_TEAM_ID` | Apple Developer Team ID |
| `APPLE_APP_SPECIFIC_PASSWORD` | App-specific password (generate at appleid.apple.com) for `notarytool` |

How to get each value, in order:

1. **Apple Developer Program membership** (paid, $99/year) — required for a Developer ID Application
   certificate. If you already have one for condui, the same account/certificate works here too.
2. **Export the certificate**: Xcode → Settings → Accounts → your team → Manage Certificates, or
   `security find-identity -v -p codesigning` to list what's already in your local keychain. Export the
   "Developer ID Application: ..." certificate from Keychain Access as a `.p12` (right-click → Export),
   setting a password when prompted — that password is `MACOS_CERTIFICATE_PASSWORD`.
3. **`MACOS_SIGN_IDENTITY`** is the exact string shown by `security find-identity -v -p codesigning`, e.g.
   `Developer ID Application: Mirko Gueregat (7579K86Z4V)` — the parenthesized part is your `APPLE_TEAM_ID`.
4. **`APPLE_APP_SPECIFIC_PASSWORD`**: sign in at https://appleid.apple.com → Sign-In and Security →
   App-Specific Passwords → generate one (label it e.g. "navoro CI notarization").
5. Set the seven secrets — either by hand in the GitHub UI, or with `scripts/setup-github-secrets.sh` (see
   below) once you have the `.p12` path and the values above ready.

Once all seven are set, the next tagged release automatically codesigns with hardened runtime + your
entitlements (`scripts/entitlements.plist`), notarizes both the `.app` and the `.dmg` with `notarytool`, and
staples the ticket — no workflow changes needed.

## Windows: applying for free code signing (SignPath Foundation)

The Windows installer currently ships **unsigned**. [SignPath Foundation](https://signpath.org) signs
open-source projects for free (no personal ID needed — they verify the binary was built from the public
`navoro` repo instead). Steps to enable it:

1. Apply at https://signpath.org/apply. Requirements: public repo, an existing automated build (this
   workflow now qualifies), and an actual release history — so it's worth doing an initial unsigned release
   first.
2. Once approved, in the SignPath dashboard:
   - Add **GitHub.com** as a Trusted Build System and link it to the `mgueregath/navoro` repo/workflow.
   - Create a **Project** (e.g. `navoro`) and an **Artifact Configuration** describing the `.exe` to sign.
   - Create two **Signing Policies**: `test-signing` (any branch, for validation) and `release-signing`
     (restricted to tag pushes / protected refs, used for real releases).
3. Add these repo secrets:
   - `SIGNPATH_API_TOKEN`
   - `SIGNPATH_ORGANIZATION_ID`
   - `SIGNPATH_PROJECT_SLUG`
   - `SIGNPATH_SIGNING_POLICY_SLUG`
4. That's it — `.github/workflows/release.yml` already has the signing steps in the `build-windows` job,
   gated on `secrets.SIGNPATH_API_TOKEN != ''`. As soon as the secrets exist, the next tagged release
   automatically submits `Navoro-windows-x64.exe` to SignPath, waits for the signed artifact, and ships that
   instead of the unsigned one. No workflow changes needed.

## Notes

- To test the pipeline without cutting a real release, push a tag to a fork or a throwaway `vX.Y.Z-rc1` tag
  on a branch you don't mind deleting afterward — there's no manual `workflow_dispatch` trigger by design,
  only tag pushes.
- The dev/prod data split (`app.go`'s `dataDirName`) means a `go run .` session never touches the
  vault/connections a packaged install already has on disk — safe to run both side by side while testing a
  release build.
