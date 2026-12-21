#!/usr/bin/env python3
"""Build the two NAS Release archives and a local App Store submission."""
import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "dist"
STORE = ROOT / "store/apps/cloudy"
SOURCE_DIRS = ("native", "internal", "scripts", "web", "store", "patches", "licenses", "vendor")
SOURCE_NAMES = {"go.mod", "go.sum", "README.md", "LICENSE", "NOTICE", "UPSTREAM.md", "Makefile", ".gitignore"}


def source_files():
    for f in sorted(ROOT.iterdir()):
        if f.is_file() and (f.suffix == ".go" or f.name in SOURCE_NAMES or f.name.startswith(("LICENSE", "NOTICE"))):
            yield f
    for name in SOURCE_DIRS:
        folder = ROOT / name
        for f in sorted(folder.rglob("*")):
            if f.is_symlink() or not f.is_file():
                continue
            if any(x in (".git", "node_modules", "__pycache__", "dist", ".DS_Store") for x in f.parts):
                continue
            if (f.suffix in (".pyc", ".wasm") or f.name == "cloudy.wasm.gz") or f == STORE / "manifest.json":
                continue
            yield f


def pack(path, pairs):
    # Stable headers keep the hashes unchanged when a checkout moves or the
    # build is repeated. Relay requires USTAR, with only plain file members.
    with path.open("wb") as raw, gzip.GzipFile(fileobj=raw, mode="wb", filename="", mtime=0, compresslevel=3) as data:
        with tarfile.open(fileobj=data, mode="w", format=tarfile.USTAR_FORMAT) as archive:
            for name, source, mode in pairs:
                entry = tarfile.TarInfo(name)
                entry.size = source.stat().st_size
                entry.mode = mode
                with source.open("rb") as stream:
                    archive.addfile(entry, stream)


def write_manifest(release, strategies):
    manifest = {
        "schemaVersion": 1, "id": "cloudy", "name": "Cloudy 云音乐",
        "summary": "在浏览器中使用 Cloudy，登录网易云音乐，播放歌曲并下载到 NAS 机械硬盘。",
        "shortDesc": "在 NAS 上播放、收藏和下载云音乐。", "icon": "music",
        "category": "media", "categoryLabel": "影音", "preferredStorage": "hdd",
        "defaultDataSubdir": "Cloudy", "supportedArch": ["arm64", "x64"],
        "screenshots": [{"title":"推荐与榜单","src":"screenshots/01-home.png"},
                        {"title":"播放与歌词","src":"screenshots/02-player.png"}],
        "firstUseHint": "用网易云音乐扫码后，手机和电脑共用这台 NAS 的账号。在 Cloudy 设置里可调整机械硬盘上的下载文件夹。",
        "defaultVersion": release, "versions": [{"version": release, "strategies": strategies}],
        "storage": {"homeDir": "home", "defaultWorkspace": "workspace", "allowCustomNasMount": True,
                    "permissionsNote": "网易云会话保存在应用私有目录，音乐文件保存在授权的 NAS 数据目录。"},
        "runtime": {"adapter": "process", "wrapper": "generic-process", "bindHost": "127.0.0.1", "defaultPort": 3146,
                    "argsTemplate": ["--host", "{{BIND_HOST}}", "--port", "{{PORT}}", "--mount", "{{MOUNT_PATH}}",
                                     "--home", "{{HOME_DIR}}", "--workspace", "{{WORKSPACE_DIR}}"],
                    "readiness": {"type": "http", "path": "{{MOUNT_PATH}}/health", "expectedStatuses": [200], "timeoutMs": 15000}},
        "routing": {"defaultSlug": "cloudy", "authMode": "relay-gateway-session", "stripPrefix": False, "websocketPaths": []}
    }
    (STORE / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", default="0.1.3")
    parser.add_argument("--repository", default="JiyeHoo/nas-cloudy")
    parser.add_argument("--source-only", action="store_true")
    args = parser.parse_args()
    if not re.fullmatch(r"\d+\.\d+\.\d+(?:-[a-z0-9.-]+)?", args.version):
        parser.error("invalid semantic version")
    if not re.fullmatch(r"[a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+", args.repository):
        parser.error("expected GitHub owner/repository")
    DIST.mkdir(exist_ok=True)
    source = DIST / "source.tar.gz"
    pack(source, ((str(p.relative_to(ROOT)), p, 0o755 if os.access(p, os.X_OK) else 0o644) for p in source_files()))
    print(source, flush=True)
    if args.source_only:
        return
    go = os.environ.get("GO") or shutil.which("go")
    if not go:
        parser.error("go not found; add the Go SDK to PATH or set GO")
    if not (ROOT/"web/cloudy.wasm.gz").is_file():
        parser.error("build the Cloudy browser runtime before packaging (see README)")
    strategies = []
    hashes = []
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "nas-cloudy"
        for goarch, storearch in (("arm64", "arm64"), ("amd64", "x64")):
            environment = {**os.environ, "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": goarch}
            subprocess.run([go,"build","-trimpath","-buildvcs=false","-ldflags=-s -w -buildid=","-o",str(binary),"."],
                           cwd=ROOT, env=environment, check=True)
            name = f"nas-cloudy-linux-{goarch}-v{args.version}.tar.gz"
            output = DIST / name
            pack(output, [("nas-cloudy",binary,0o755), ("source.tar.gz",source,0o644)])
            with output.open("rb") as stream:
                digest = hashlib.sha256()
                for chunk in iter(lambda: stream.read(1 << 20), b""):
                    digest.update(chunk)
                sha = digest.hexdigest()
            print(sha, name, flush=True)
            hashes.append(f"{sha}  {name}")
            strategies.append({"type": "single-binary", "platform":["linux"], "arch":[storearch], "format":"tar.gz",
                               "binary":"nas-cloudy", "sha256":sha,
                               "url": f"https://github.com/{args.repository}/releases/download/v{args.version}/{name}"})
    (DIST/"SHA256SUMS").write_text("\n".join(hashes)+"\n")
    write_manifest(args.version, strategies)


if __name__ == "__main__":
    main()
