# AGENTS.md

## Code map

- `main.go` starts `internal/app`. The UI is MyGo, an immediate-mode GPU framework: every frame is built again from the app's state.
- `internal/netease`: the NetEase Cloud Music API (eapi encryption, login, playlists, song URLs, cloud drive). Pure Go but for `auth.go` (the keyring) and `eapi.go` (the device ID).
- `internal/lyrics`: parsing LRC and word-by-word lyrics, merging translations. `internal/local`: reading audio files' tags. `internal/download`: downloading a song with its tags, cover and lyrics.
- `internal/player`: playback, the queue, streaming and the cache, fades, loudness, the system's media controls.
- `internal/speech`: podcast captions, through sherpa-onnx loaded with purego. The C structs in `sherpa.go` mirror sherpa-onnx's layout: keep fields even when they look unused.
- `internal/app`: everything else, in one package around the `app` struct (`app.go`). Files are named for what they do; `ui_*.go` build views:
  - Pages: `ui_pages.go` routes; `ui_discovery.go`, `ui_daily.go`, `ui_style_daily.go`, `ui_playlist.go`, `ui_album.go`, `ui_artist.go`, `ui_user.go`, `ui_mine.go`, `ui_search.go`, `ui_podcast.go`, `ui_radio.go`, `ui_recent.go`, `ui_cloud.go`, `ui_downloads.go`.
  - Player: `ui_player.go` (the bar), `ui_nowplaying.go` and `ui_stage*.go` (Now Playing and its lyric styles), `fullscreen.go`, `ui_float.go` (desktop lyrics and the mini window).
  - Downloads: `downloads.go`, `downloads_more.go`. Cloud uploads: `cloud_upload.go`. Both queues are a `jobQueue` (`jobqueue.go`: one job at a time, failures kept to retry, saved across launches), shown by one window, `ui_job_queue.go`.
  - Settings: `settings.go` (the stored choices) and `ui_settings.go`; `session.go` and `history.go` keep the queue and what was played. Write such files with `writeFileAtomic`.
  - Windows integration: `tray.go`, `thumbbar.go`, `taskbar_progress.go`, `keys.go` and `ui_shortcuts.go` (global shortcuts), `menu.go`, `updates.go` and `ui_update.go`.
  - Account: `login.go`, `ui_account.go` (`signedIn` resets what is personal; `accountGen` drops replies meant for the account before).
  - macOS only, kept from the original project: `ui_notch.go`, `notch_*.go`.

### Threads

The app's state is read and changed on the main thread only, so it has no locks. Work that blocks (the network, the disk) runs in a goroutine and hands its result back with `a.post(func() { ... })`, which runs on the main thread and redraws. Bump a generation counter (`accountGen`, `jobQueue.gen`, ...) when starting work that a later action can make stale, and drop the result if it changed.

### The framework

MyGo is our fork, github.com/nya-owo/mygo, pinned by the `replace` in `go.mod`; the Windows taskbar thumbnail, tray, Windows 10 frame and update mirrors live there. Upstream egoist/mygo has moved far ahead: take single fixes from it by cherry-pick, don't merge it.

## How changes land

Decided 2026-11-28: issue → a small branch → a pull request → CI → the check its level asks for → merge. A pull request is the habit, not enforced: GitHub only refuses a force push to main and its deletion. The thanks wall's supporters, a release's version commit, and small changes to docs or the README go straight to main, as does anything the owner says to push. Code goes through a pull request.

- **One change, one branch, one pull request**, off `fork/main` in a worktree of its own. Unrelated work is another pull request. A big feature lands in steps that each work, not as one commit of ninety files. Name the issue (`Fixes #93`), so that merging closes it.
- What is to be done lives in GitHub issues, labeled (`bug`, `enhancement`), not in local notes. Security problems and anything about the owner's account stay out of them.
- A pull request says what changed, its level, and how it was checked. Review the diff yourself before asking for anyone's eyes, and fix what you find.
- A change to the framework is pushed to its own branch of nya-owo/mygo and pinned in `go.mod` first: CI builds with neither `go.work` nor local paths.
- **Who checks it** goes by its level. In doubt, or when it fits two, take the higher:

  | Level | What | Before it merges |
  |---|---|---|
  | A | Logic, crashes, data, tests, CI, docs: what a test or the code itself proves | CI passes; a test reproduces the bug, where one can |
  | B | Ordinary interface that follows `docs/ui.md` | A, and pictures of before and after (both themes, and over Now Playing or with glass off where it shows there), from the isolated profile of `cloudy-dev`; the owner looks at the pictures |
  | C | Motion, glass and liquid, sound, new features, a new look, anything that acts on the account or deletes | B, and a test build that the owner tries. Several C changes go in one test build |

- **B and C are iterated on before the owner sees them** (decided 2026-12-03). Code that compiles and passes its tests isn't done. Before the pictures or the test build, run the change yourself, find what's wrong, fix it and look again, until you can't find anything more. The owner's look is the last check, not the one that finds the problems.
  - Run it: start the isolated profile of `cloudy-dev` from your worktree (`app_session` start, `profile: isolated`: muted, hidden, signed out). Read the layout with `ui_inspect`, drive it with `ui_input` (click, hover, drag, scroll, type, in the order a person would) and look with `ui_capture`. Record motion and look at it frame by frame.
  - Look for faults against what was asked, `docs/ui.md` and "Settings rows": both themes, over Now Playing (`onDark`), glass off, motion off / lite / full; a small, large and zoomed window; an empty list, long text, loading, an error, a slow network; opening, closing, switching back and forth, clicking twice, interrupting halfway; next to and under neighbouring controls, menus and dialogs.
  - Fix, rebuild and look at the same scene again. Never hand over something you know is wrong, or haven't seen on screen yourself.
  - In the pull request, say what the isolated profile can't show (the real account, sound, several monitors, touch, other GPUs) for the owner to try, and under how it was checked, what you looked at, how many rounds it took and what each fixed, with the final pictures.
  - This doesn't replace the owner's yes: B still waits for the pictures to be seen, C for the test build to be tried.

- A may be merged without asking once CI passes: watch the run, then `gh pr merge <number> --squash`. GitHub doesn't hold the merge back, so `--auto` would merge at once. B and C wait for the owner's yes. Releases, replies to people and changes to the repository's settings always do.
- Merge with a squash, so that a change reverts as one commit. Pull requests of others keep their commits and authorship.
- Others' pull requests: let CI run (a first-time contributor's waits for approval) and leave a review on GitHub before merging. Never merge one whose CI hasn't run.
- Commits are by `nya-owo <351638786+nya-owo@users.noreply.github.com>`, never a real address.
- Between releases, a preview (`preview.yml`, by hand when the owner says so; it no longer goes out by itself each night) gives what main holds to the listeners who chose 预览版, so that the owner isn't the only one who tries it. Its notes leave out the supporters added to the thanks wall (`scripts/preview-notes.sh` skips them, and they alone make no preview): don't put them in by hand either. What acts on the account, deletes, or touches the updates is still tried by the owner before it merges.
- Release what has been in previews for three to five days (RELEASING.md, "The two channels"). Only a crash, lost data or a broken update goes out at once.

## The interface

Read `docs/ui.md` before changing how anything looks or moves: colors, panes and glass, corners, type, controls and motion, each marked as a rule (decided or tested) or as practice. In short:

- Build from the helpers (`a.pal` / `paneInk`, `a.pane` / `a.dialogPane`, `iconButton`, `pillButton`, `primaryButton`, `segmentedControl`, `menuAction`, `a.say`) and the motion tokens (`motionHover`, `motionPress`, `motionPane`, `growOpen`, ...), not from raw colors, sizes or durations. A new look for something that has one needs the owner's yes.
- Corners 8/14/20/26 (`TestCornersKeepToFour`); hovers take `motionHover` (`TestHoversTakeTheSet`).
- Honor motion off / lite / full. Panes grow out of what opened them (`growFrom`, `pressedFrom`) and go back into it; content fades in over its skeleton (`loadedIn`); no page Exit.
- Check it on screen in both themes, over Now Playing (`onDark`) and with glass off. "卡顿" means it trembles, jumps or pauses, not dropped frames: record motion and look frame by frame.

## Settings rows

The settings follow one design (decided 2026-11-28, revised the same day; mockup "Cloudy 设置页重设计方案"). Keep new settings to it rather than adding another look:

- **A row is its name and one control**, 48 px high (`plainRow`). Nothing grey under the name and nothing under the cards: what a setting does is its `desc`, shown as the pointer rests on the name and while searching. Only a caution (`warn`) shows under it. How things stand ("已用 76 MB", "已加入", how long 定时关闭 has left) is the row's value, at its end (`stateRow`). There is no group footnote and no line under a page's title: what a group would have said goes in its rows' `desc`. No ⓘ: a `tip` joins the name's tooltip.
- **Four controls, no other kind on a row:**
  - a switch, `k.toggle`;
  - a segmented control, `k.pick` (by index): for two or three choices of four characters at most with no membership tag, as 滚动 / 透视 or 隐藏到托盘 / 退出; `k.pickTips` when each choice needs a line of explaining, said as the pointer rests on it (稳定版 / 预览版); `k.pickIcons` for icons named by labels, as 外观's sun, moon and screen;
  - a value and its ⌄, no capsule round it, for the rest: `k.choose` (a choice), `k.menu` (a value with actions, as a folder's path with 在资源管理器中打开 / 更改位置…). A select outside the kit in a row uses `a.valueSelect`, never the capsule `paneSelect`. Its ⌄ points up where the list opens upward (`selectOpensUp`);
  - an action, its words with no capsule: `k.button` in the accent; `danger` greys it, red under the pointer; one that takes something away for good is `k.confirm`, which asks again. Adding to a list is a row of its own, `k.addRow` (+ and words in the accent).
- A second control means a sub-row (`k.sub`), shown when it applies: 音效 is a switch, its 调节… a sub-row under it.
- Sliders (`settingSlider`) and the swatches of 主题色 stay: they are values that a menu can't hold. 主题色 is one row: our colours, then the desktop's, the cover's and the wheel (`accentSwatch`), the one chosen ringed.
- A group has two rows or more: a lone row joins the group next to it.
- Paths are a `k.menu` value of their last two names (`shortPath`); the whole path is in the row's tooltip.
- Exceptions are the rich cards (`k.block`: account, about, support, feedback, backdrop and glass previews), which have their own layout.
- Corners are 8, 14, 20 or 26 (`TestCornersKeepToFour`).

## AI control and the cloudy-dev MCP

Cloudy can be operated by Claude Code and Codex through the `cloudy-dev` MCP server: `internal/app/automation.go` (requests, app commands, state), `automation_actions.go` (the commands offered) and `automation_server.go` (the socket `%TEMP%\cloudy-automation.sock`, isolated profiles), the framework's `Window.Automate` / `AutomationCapture`, and the server itself in `mcp/` (its own Go module). AI control has no setting: it is always on, as the owner asked. Don't add one.

**Keep the MCP in step with the app, which mostly takes nothing.** `ui_inspect`, `ui_input` and `ui_capture` reach every page, button and dialog by its label, so most changes need no MCP work at all. Only:

- A command for what the interface does poorly or not at all (playback while the window is hidden, say): handle it in `automationAction` and list it in `automationActions` (`automation_actions.go`) with what it takes and what it does outside the window (sound, windows on the desktop, recording, the account). What it takes beyond the existing fields comes in `args`. A new page goes in `automationPages`, state worth reading back in `automationState`. The server learns commands and pages from hello: no server change, no rebuild. `TestAutomationActionsListed` keeps the list and the switch together.
- Extend `mcp/verify-live.mjs` for a new command, page, window or dialog, and run it (it uses an isolated, signed-out Cloudy).
- Bump `automationProtocol` on both sides only for a change an older server or app would misread: a field renamed, removed or changing meaning. Adding never bumps it.
- Change `mcp/` only for the server's own tools and behaviour; then `node mcp/install.mjs` builds, installs and runs verify-live in one go. When the work moves to another worktree, point `-root` and `-gowork` of the registrations (Claude Code's user scope, `~/.codex/config.toml`) at it.

## Tests

Only write a test for behaviour that can actually break. If the code under test could change without the test noticing, or the test would fail on a harmless rewording, don't write it.

**Write tests for:**

- What input does: clicks, keys, drags, gestures and scrolling, and the state or effect they lead to (seeking when the progress bar is let go, Space after opening Now Playing, back and forward, flinging the cover, liking a song, leaving a radio).
- Logic that doesn't need a view: parsing lyrics, formatting times and counts, the player's queue, seeking, fading and cache, decoding streams and images.
- A regression you just fixed. Say in the test's comment what went wrong.
- Frame budgets, in `perf_test.go`, so idle views don't start asking for frames they don't need.

**Don't write tests that:**

- Check that a list of labels shows on screen. That repeats the view code and breaks whenever the wording changes.
- Check default settings or the order of rows in a form.
- Test MyGo itself, for example that `AnimateTo` or a spring moves from 0 to 1.
- Depend on the wall clock. `ui.NewTester` starts its clock at the current time, so anything with a phase taken from the clock passes or fails depending on when the test runs. Also, `FramePending` ignores frames waiting on `After` or `Painter.After`.

**How:**

- Build views with `ui.NewTester` and set up the app with `newTestApp` (in `internal/app/helpers_test.go`). Find elements by their accessibility label, then `Click`, `RightClick`, `Press`/`Move`/`Release` or `Key`, and check the app's state afterwards.
- Swap out the network and the clipboard through package variables such as `likeSong` and `copyText`, and restore the real one with `defer`.
- Live tests that call NetEase skip unless `LIVE` is set.
- Look at visuals instead of asserting on them. The `NM_FRAMES` tests save PNGs into that directory and skip when it isn't set. Check pixels only for coverage, such as whether a layer still covers the window.
- Start each test with a one-sentence comment saying the behaviour it checks, in the style of the code.
- Before committing, run `go vet ./internal/...` and the tests of what changed (`go test ./internal/app -run '...'`), and a new UI test with `-count=5`. The pull request runs them all. `go run ./scripts/testshard` runs all of internal/app here, in eight processes at once. Fix or delete a flaky test; don't retry it.
