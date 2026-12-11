"""Prepare school releases from committed source; publish only with --publish."""

import argparse
import datetime
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parent.parent
REPOSITORY = "immaaaaa/mingde-volunteer"
API = "https://api.github.com/repos/" + REPOSITORY
PLATFORMS = (("windows", "amd64"), ("linux", "amd64"), ("linux", "arm64"))


def run(*args, cwd=ROOT, env=None, capture=False):
    command = list(args)
    if os.name == "nt" and command[0] == "pnpm":
        command[0] = shutil.which("pnpm.cmd")
        if command[0] is None:
            raise RuntimeError("pnpm.cmd is required.")
    return subprocess.run(command, cwd=cwd, env=env, check=True, text=True,
                          stdout=subprocess.PIPE if capture else None).stdout


class PublicRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        redirected = super().redirect_request(req, fp, code, msg, headers, newurl)
        if urllib.parse.urlsplit(req.full_url).hostname != urllib.parse.urlsplit(newurl).hostname:
            redirected.remove_header("Authorization")
        return redirected


class GitHub:
    def __init__(self):
        credential = subprocess.run(
            ["git", "credential", "fill"], cwd=ROOT,
            input="protocol=https\nhost=github.com\n\n", text=True,
            capture_output=True, check=True,
        ).stdout
        fields = dict(line.split("=", 1) for line in credential.splitlines() if "=" in line)
        self.token = fields["password"]
        self.opener = urllib.request.build_opener(PublicRedirect())

    def request(self, path, method="GET", data=None, binary=False):
        url = path if path.startswith("https://") else API + path
        headers = {"Authorization": "Bearer " + self.token,
                   "Accept": "application/octet-stream" if binary else "application/vnd.github+json",
                   "User-Agent": "mingde-volunteer-release", "X-GitHub-Api-Version": "2022-11-28"}
        if isinstance(data, dict):
            data = json.dumps(data, ensure_ascii=False).encode()
            headers["Content-Type"] = "application/json"
        elif data is not None:
            headers["Content-Type"] = "application/octet-stream"
        request = urllib.request.Request(url, headers=headers, method=method, data=data)
        with self.opener.open(request, timeout=300) as response:
            result = response.read()
        return result if binary else json.loads(result)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def next_version():
    month = datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=8))).strftime("%y.%m")
    refs = run("git", "ls-remote", "github", "refs/tags/school/" + month + ".*", capture=True)
    numbers = [int(m.group(1)) for m in re.finditer(r"refs/tags/school/" + re.escape(month) + r"\.(\d+)\s*$", refs, re.M)]
    return month + "." + str(max(numbers, default=-1) + 1)


def prepare(version, commit, output):
    if output.exists():
        raise RuntimeError(f"{output} exists; use --publish with its version to publish prepared assets.")
    snapshot = ROOT / "tmp" / ("release-source-" + version + "-" + commit[:8])
    snapshot.mkdir(parents=True)
    archive = snapshot.parent / (snapshot.name + ".tar")
    run("git", "archive", "--format=tar", "--output=" + str(archive), commit)
    with tarfile.open(archive) as source:
        source.extractall(snapshot, filter="data")
    dependencies = ROOT / "web/node_modules"
    if not dependencies.is_dir():
        raise RuntimeError("Install frontend dependencies with pnpm --dir web install --frozen-lockfile first.")
    if os.name == "nt":
        run("cmd", "/c", "mklink", "/J", str(snapshot / "web/node_modules"), str(dependencies))
    else:
        (snapshot / "web/node_modules").symlink_to(dependencies, target_is_directory=True)
    print("Building committed frontend", commit[:9], flush=True)
    # pnpm's recorded workspace path differs in the snapshot; never purge the shared dependencies.
    run("pnpm", "--dir", "web", "release", cwd=snapshot,
        env={**os.environ, "pnpm_config_verify_deps_before_run": "false"})
    output.mkdir(parents=True)
    prefix = "github.com/usememos/memos/internal/version"
    flags = f"-s -w -X {prefix}.Version={version} -X {prefix}.Commit={commit}"
    for system, arch in PLATFORMS:
        name = f"volunteer-{system}-{arch}" + (".exe" if system == "windows" else "")
        print("Building", system, arch, flush=True)
        run("go", "build", "-buildvcs=false", "-trimpath", "-ldflags", flags,
            "-o", str(output / name), "./cmd/memos", cwd=snapshot,
            env={**os.environ, "CGO_ENABLED": "0", "GOOS": system, "GOARCH": arch})
    if os.name == "nt":
        actual = run(str(output / "volunteer-windows-amd64.exe"), "--version", capture=True)
        if version not in actual:
            raise RuntimeError("Built Windows version does not match the release.")
    readme = (snapshot / "release/README.md").read_text(encoding="utf-8")
    readme = readme.replace("26.11.4", version)
    (output / "README.md").write_text(readme, encoding="utf-8")
    for system, arch in PLATFORMS:
        name = f"volunteer-{system}-{arch}" + (".exe" if system == "windows" else "")
        package = f"volunteer-{version}-{system}-{arch}"
        files = {name: (output / name).read_bytes(), "README.md": readme.encode(),
                 "VERSION": f"Version {version}\nCommit {commit}\n".encode(),
                 "LICENSE": (snapshot / "LICENSE").read_bytes(),
                 "FONT-LICENSE.txt": (snapshot / "web/public/fonts/OFL.txt").read_bytes()}
        if system == "windows":
            files["start-volunteer.cmd"] = (snapshot / "release/templates/start-volunteer.cmd").read_bytes()
            with zipfile.ZipFile(output / (package + ".zip"), "w", zipfile.ZIP_DEFLATED) as target:
                for filename, data in files.items():
                    target.writestr(package + "/" + filename, data)
        else:
            install = (snapshot / "release/templates/install.sh").read_text(encoding="utf-8")
            files["install.sh"] = install.replace("@VERSION@", version).replace("@ARCH@", arch).replace(
                "@MACHINE@", "x86_64" if arch == "amd64" else "aarch64").encode()
            files["volunteer.service"] = (snapshot / "release/volunteer.service").read_bytes().replace(
                b"volunteer-linux-amd64", ("volunteer-linux-" + arch).encode())
            with tarfile.open(output / (package + ".tar.gz"), "w:gz") as target:
                for filename, data in files.items():
                    info = tarfile.TarInfo(package + "/" + filename)
                    info.size = len(data)
                    info.mode = 0o755 if filename in (name, "install.sh") else 0o644
                    target.addfile(info, io.BytesIO(data))
    run("git", "archive", "--format=zip", "--prefix=volunteer-" + version + "-source/",
        "--output=" + str(output / f"volunteer-{version}-source.zip"), commit)
    assets = sorted([output / "README.md", *output.glob("*.zip"), *output.glob("*.tar.gz")])
    (output / "SHA256SUMS").write_text("".join(f"{digest(p)}  {p.name}\n" for p in assets), encoding="ascii")
    previous = GitHub().request("/releases/latest")["tag_name"]
    changes = run("git", "log", previous + ".." + commit, "--no-merges", "--format=- %s", capture=True)
    notes = f"明德书院志愿服务 {version}\n\n## 本次变更\n\n{changes}\n"
    notes += "## 升级\n\n升级前备份完整数据目录；Windows 停止程序后替换，Linux 上传对应架构更新包。\n"
    notes += f"\n来源提交：[{commit[:9]}](https://github.com/{REPOSITORY}/commit/{commit})\n"
    notes += f"\n**Full Changelog**: https://github.com/{REPOSITORY}/compare/{previous}...school/{version}\n"
    (output / "release-notes.md").write_text(notes, encoding="utf-8")
    manifest = {"version": version, "commit": commit, "previous": previous,
                "assets": {p.name: digest(p) for p in [*assets, output / "SHA256SUMS"]}}
    (output / "BUILD.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Prepared school/{version} at {commit}. Publish: python scripts/publish-volunteer.py --version {version} --publish", flush=True)


def publish(version, commit, output):
    manifest = json.loads((output / "BUILD.json").read_text(encoding="utf-8"))
    if manifest["commit"] != commit or manifest["version"] != version:
        raise RuntimeError("Prepared release does not match HEAD/version.")
    for name, checksum in manifest["assets"].items():
        if digest(output / name) != checksum:
            raise RuntimeError("Prepared asset changed: " + name)
    github = GitHub()
    remote = run("git", "remote", "get-url", "github", capture=True).strip()
    if remote not in (f"https://github.com/{REPOSITORY}.git", f"git@github.com:{REPOSITORY}.git"):
        raise RuntimeError("The github remote does not match the release repository.")
    run("git", "push", "github", commit + ":refs/heads/main")
    required = {"Backend Tests", "Frontend Tests", "Proto Linter"}
    previous_status = None
    deadline = time.monotonic() + 3600
    while time.monotonic() < deadline:
        runs = github.request("/actions/runs?head_sha=" + commit + "&per_page=100")["workflow_runs"]
        latest = {}
        for item in runs:
            if item["name"] in required and item["name"] not in latest:
                latest[item["name"]] = item
        status = {name: latest[name]["conclusion"] or latest[name]["status"] for name in latest}
        if status != previous_status:
            print("CI:", json.dumps(status), flush=True)
            previous_status = status
        failed = [name for name, item in latest.items() if item["status"] == "completed" and item["conclusion"] != "success"]
        if failed:
            raise RuntimeError("CI failed: " + ", ".join(latest[name]["html_url"] for name in failed))
        if required == latest.keys() and all(item["conclusion"] == "success" for item in latest.values()):
            break
        time.sleep(30)
    else:
        raise RuntimeError("CI did not complete within one hour. No release tag was pushed.")
    tag = "school/" + version
    remote_tag = run("git", "ls-remote", "github", "refs/tags/" + tag, capture=True).strip()
    if remote_tag:
        tagged = github.request("/commits/" + urllib.parse.quote(tag, safe=""))["sha"]
        if tagged != commit:
            raise RuntimeError("Existing release tag belongs to another commit.")
    else:
        local_tag = subprocess.run(["git", "rev-parse", "--verify", "refs/tags/" + tag], cwd=ROOT, capture_output=True)
        if local_tag.returncode == 0:
            if run("git", "rev-list", "-n", "1", tag, capture=True).strip() != commit:
                raise RuntimeError("Existing local tag belongs to another commit.")
        else:
            run("git", "tag", "-a", tag, commit, "-m", "明德书院志愿服务 " + version)
        run("git", "push", "github", "refs/tags/" + tag)
    releases = github.request("/releases?per_page=100")
    release = next((item for item in releases if item["tag_name"] == tag), None)
    notes = (output / "release-notes.md").read_text(encoding="utf-8")
    if release is None:
        release = github.request("/releases", "POST", {"tag_name": tag, "name": "明德书院志愿服务 " + version,
                                  "body": notes, "draft": True, "prerelease": False})
    existing = {asset["name"]: asset for asset in release["assets"]}
    for name, checksum in manifest["assets"].items():
        if name not in existing:
            upload = release["upload_url"].split("{")[0] + "?name=" + urllib.parse.quote(name)
            existing[name] = github.request(upload, "POST", (output / name).read_bytes())
        if existing[name].get("digest") != "sha256:" + checksum or existing[name]["state"] != "uploaded":
            raise RuntimeError("GitHub asset verification failed: " + name)
    if existing.keys() != manifest["assets"].keys():
        raise RuntimeError("Release has unexpected assets; inspect it before publishing.")
    release = github.request("/releases/" + str(release["id"]), "PATCH",
                             {"draft": False, "make_latest": "true", "body": notes})
    latest = github.request("/releases/latest")
    if latest["id"] != release["id"] or latest["draft"] or latest["prerelease"]:
        raise RuntimeError("Published release is not the latest stable release.")
    print("Published:", latest["html_url"], flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", help="YY.MM.N; preparation defaults to the next school tag")
    parser.add_argument("--publish", action="store_true", help="Push main, wait for CI, upload and publish prepared assets")
    args = parser.parse_args()
    version = args.version if args.version else next_version()
    if not re.fullmatch(r"[1-9]\d\.(?:0[1-9]|1[0-2])\.(?:0|[1-9]\d*)", version):
        parser.error("version must be YY.MM.N")
    if run("git", "status", "--porcelain", "--untracked-files=no", capture=True).strip():
        raise RuntimeError("Commit tracked changes before preparing or publishing.")
    commit = run("git", "rev-parse", "HEAD", capture=True).strip()
    output = ROOT / "release" / version
    if args.publish:
        if not (output / "BUILD.json").exists():
            prepare(version, commit, output)
        publish(version, commit, output)
    else:
        prepare(version, commit, output)


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, OSError, KeyError, ValueError, subprocess.CalledProcessError) as error:
        print("Release stopped:", error, file=sys.stderr)
        sys.exit(1)
