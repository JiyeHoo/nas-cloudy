# Releasing

Cloudy is released from `nya-owo/cloudy`, the remote called `fork` in the local clone. `origin` is the original project, egoist/mygo-cloudmusic, which was taken down in November 2026: never push there. Windows is the primary target; macOS and Linux (arm64 and amd64 each, experimental) are built in workflows of their own, so that their failures or runner delays never block Windows releases.

1. Start from the last released main, in a clean worktree, not from an old local branch:

   ```bash
   git fetch fork
   git worktree add -b claude/<work> ../wt-<work> fork/main
   ```

   The release holds what is on main (AGENTS.md, "How changes land"). Its Test run must have passed on the commit released; the suite isn't run again here:

   ```bash
   gh run list --repo nya-owo/cloudy --workflow test.yml --branch main -L1
   ```

2. Bump `version` in `mygo.json`, and add a `## 1.2.7` section at the top of `CHANGELOG.md` saying, in Chinese, what changed for people using the app since the last release (`git log v1.2.6..HEAD`). Commit both in a commit titled just the version, e.g. `1.2.7`. MyGo's updater shows that section in the app's update window, and the release page takes it as its notes; the release fails without one.

3. Push main first, and tag only once that push has gone through. Pushing both at once still pushes the tag when main is rejected, and the tag starts a release build of a commit that isn't on main:

   ```bash
   git push fork HEAD:main
   git tag v1.2.7
   git push fork v1.2.7
   ```

   If main is rejected, someone pushed meanwhile: rebase onto `fork/main`, add what came in to the changelog, amend the version commit, test, and push main again before tagging. If a tag went up on the wrong commit anyway, cancel its run, then delete the tag and the draft it made before tagging again:

   ```bash
   git push fork :refs/tags/v1.2.7
   gh release delete v1.2.7 --repo nya-owo/cloudy --yes
   ```

4. `.github/workflows/release.yml` builds the Windows amd64 and arm64 apps, signs their updates with the `MYGO_UPDATER_PRIVATE_KEY` secret and uploads them to a draft release. Wait for it to pass:

   ```bash
   gh run watch "$(gh run list --repo nya-owo/cloudy --workflow release.yml -L1 --json databaseId -q '.[0].databaseId')" --repo nya-owo/cloudy --exit-status
   ```

   If it fails, don't publish; fix it first. The release should hold the two Windows installers (`Cloudy-<version>-amd64-windows-setup.exe`, `-arm64-windows-setup.exe`; mygo uploads them as `cloudy-setup-*.exe` and the "Name the installers" step renames them, so that GitHub, listing files by name, shows the six installers first) and what installed apps update from (`update-windows-*.json`, the `.tar.gz` archives, and the `-from-<version>.delta` files, about a megabyte each, which the versions they name download instead of the archive; they fall back to it, and the archives of earlier versions must stay for the next deltas). `.github/workflows/release-macos.yml` runs independently on the same `v*` tag (and can be re-run via `workflow_dispatch` with a `tag` input) to upload the experimental macOS disk images (`Cloudy-<version>-arm64-macos.dmg`, `-amd64-macos.dmg`), `.tar.gz` archives, and `update-darwin-*.json` manifests to the same release without blocking Windows. When GitHub has no macOS arm64 runner to give, run `.github/workflows/release-macos-intel.yml` by hand with the tag instead (the same build on an Intel runner; the app then has the plain .icns icon, without Xcode 26). `.github/workflows/release-linux.yml` does the same for Linux: the `.deb` packages (`Cloudy-<version>-amd64-linux.deb`, `-arm64-linux.deb`), the `linux-*.tar.gz` archives, `install.sh` (which installs on Linux and macOS) and `update-linux-*.json`. Check that both ran; a failed one can be run again with its `tag` input after the release is published, since the manifests go up last.

5. Publish the draft and mark it latest. Installed apps update to it from then on:

   ```bash
   gh release edit v1.2.7 --repo nya-owo/cloudy --draft=false --latest
   ```

6. Check the update feed shows the new version:

   ```bash
   curl -sL https://github.com/nya-owo/cloudy/releases/latest/download/update-windows-amd64.json
   curl -sL https://github.com/nya-owo/cloudy/releases/latest/download/update-darwin-arm64.json
   curl -sL https://github.com/nya-owo/cloudy/releases/latest/download/update-darwin-amd64.json
   curl -sL https://github.com/nya-owo/cloudy/releases/latest/download/update-linux-amd64.json
   curl -sL https://github.com/nya-owo/cloudy/releases/latest/download/update-linux-arm64.json
   ```

The `website/` directory is the original project's site and is not deployed.

## The two channels

Listeners choose 稳定版 or 预览版 in 设置 → 关于 → 更新 (Windows; `internal/app/channel.go`). 稳定版 updates to the latest release, 预览版 to the newer of it and the newest preview. Going back to the release is offered only when a listener on a preview chose 稳定版 and asked for a check.

- **Versions**: `NEXT_VERSION` holds the release that previews lead to, such as 1.4.5 after 1.4.2: previews are `1.4.5-preview.N`, N from 1 and one above the last tag of them, and the versions between (1.4.3, 1.4.4) are for fixes, made on a branch off the release's tag with the fix cherry-picked from main, so that previews stay newer than it. The fix must be on main too: previews get it from there. Raise `NEXT_VERSION` in the same commit that bumps `version` to it (1.4.5, then 1.4.10): `preview.yml` refuses one that is not above the release.
- **Release** what has been in previews, unchanged, for three to five days with no report of a crash or lost data, at the owner's yes.

`preview.yml` publishes a preview of the newest commit of main whose tests passed, started by hand when the owner says so: it no longer goes out by itself each night (the owner stopped that at 1.4.5-preview.5). Its notes are the titles of the commits since the last one (supporters on the thanks wall don't count), after what `notes` asks to try; with `replace`, `notes` is the whole of them, in Markdown, for a preview whose notes the owner wants written out; `commit` builds one of main's commits whose tests passed in place of the newest, to leave out what was merged after it:

```bash
gh workflow run preview.yml --repo nya-owo/cloudy -f notes="要大家试什么"
gh workflow run preview.yml --repo nya-owo/cloudy -f replace=true -f notes="$(cat notes.md)"
gh workflow run preview.yml --repo nya-owo/cloudy -f commit=4fea990c   # leave out what came after it on main
```

A preview is the prerelease `preview-1.4.5-preview.N`, its notes the titles of the commits, without those that only add supporters to the thanks wall: they reach listeners with the next change of the app. Installed previews find it by the manifests in the prerelease tagged `preview`: never delete that one, nor the last few previews, which its manifests name and the next deltas are made from. A bad preview is replaced by the next, not withdrawn: revert on main, then start the workflow. Check what it offers:

```bash
curl -sL https://github.com/nya-owo/cloudy/releases/download/preview/update-windows-amd64.json
```

## The speech recognition libraries

Podcast captions run sherpa-onnx, whose libraries the app downloads with the model from the `sherpa-onnx-<version>` release, not from the app's own. They only change with sherpa-onnx's version, in `scripts/sherpa`. Then pack them again, commit the `internal/speech/natives.go` it writes, and upload them as a prerelease, which never becomes the latest that updates look for:

```bash
go run ./scripts/sherpa
gh release create sherpa-onnx-2.0.1 --repo nya-owo/cloudy --prerelease --latest=false build/sherpa/*
```
