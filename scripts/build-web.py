#!/usr/bin/env python3
"""Compile Cloudy's original MyGo UI for the browser with LAN audio support."""
import gzip
import stat
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

app = Path(__file__).resolve().parents[1]
native = app / "native"
web = app / "web"
go = os.environ.get("GO", "go")
env = dict(os.environ, GOOS="js", GOARCH="wasm", CGO_ENABLED="0")

def run(*args):
    return subprocess.check_output(args, cwd=native, env=env, text=True).strip()

# go list -m can omit Dir until the pinned dependency has been fetched.
run(go, "mod", "download")
framework = Path(run(go, "list", "-m", "-f", "{{.Dir}}", "github.com/egoist/mygo"))
web.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory() as staging:
    # Go forbids overlays in the module cache. Use a private copy of the
    # pinned module so builds never write to the cache or the checkout.
    folder = Path(staging)
    fork = folder / "mygo"
    shutil.copytree(framework, fork)
    for entry in sorted((native / "patches").glob("*.patch")):
        target = fork / entry.read_text().splitlines()[1].split()[1]
        target.parent.chmod(target.parent.stat().st_mode | stat.S_IWUSR)
        target.chmod(target.stat().st_mode | stat.S_IWUSR)
        subprocess.run(["patch", "-s", str(target), str(entry)], check=True)
    # A relative module replacement and -trimpath keep machine-specific
    # paths out of the executable. Independently built packages can be compared.
    source = folder / "source"
    shutil.copytree(native, source)
    subprocess.run([go, "mod", "edit", "-replace", "github.com/egoist/mygo=../mygo"],
                   cwd=source, env=env, check=True)
    subprocess.run([go, "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=",
                    "-o", str(web / "cloudy.wasm"), "."], cwd=source, env=env, check=True)
goroot = Path(run(go, "env", "GOROOT"))
shutil.copyfile(goroot / "lib/wasm/wasm_exec.js", web / "wasm_exec.js")
shutil.copyfile(goroot / "LICENSE", web / "vendor/LICENSE-go.txt")
shutil.copyfile(framework / "LICENSE", web / "vendor/LICENSE.mygo")

# Compress on the build machine. A NAS can serve the program directly from
# its executable without allocating a second copy or running a compressor.
with (web / "cloudy.wasm").open("rb") as raw, (web / "cloudy.wasm.gz").open("wb") as out:
    with gzip.GzipFile(filename="", mode="wb", fileobj=out, mtime=0, compresslevel=6) as gz:
        shutil.copyfileobj(raw, gz)
