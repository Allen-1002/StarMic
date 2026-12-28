"""Refresh the distribution notices from the actual Linux/amd64 Go build graph."""
import os
from pathlib import Path
import subprocess


ROOT = Path(__file__).resolve().parents[1]
ENV = dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0")


def go(*args):
    return subprocess.check_output(["go", *args], env=ENV, cwd=ROOT, text=True).strip()


def notices(label, directory):
    names = [name for name in sorted(directory.iterdir())
             if name.is_file() and name.name.upper().startswith(
                 ("LICENSE", "LICENCE", "NOTICE", "COPYING", "COPYRIGHT"))
             and name.name != "LICENSE-LOGO"]
    if not names:
        raise RuntimeError(f"Missing distribution notice for {label}")
    for source in names:
        text = source.read_text(encoding="utf-8")
        yield f"{label} — {source.name}\n" + "="*72 + "\n" + "\n".join(
            line.rstrip() for line in text.splitlines()).strip()


def main():
    goroot = Path(go("env", "GOROOT")).resolve()
    if not (goroot/"LICENSE").is_file() and (goroot.parent/"LICENSE").is_file():
        goroot = goroot.parent  # Homebrew stores the license next to libexec.
    blocks = ["StarMic server — third-party notices (Linux amd64)",
              *notices("Go standard library and runtime", goroot)]
    fmt = "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}"
    graph = go("list", "-deps", "-mod=readonly", "-f", fmt, ".")
    for row in sorted(set(graph.splitlines())):
        if row.strip():
            name, version, directory = row.split(" ", 2)
            blocks.extend(notices(name+" "+version, Path(directory)))
    (ROOT/"THIRD_PARTY_NOTICES.txt").write_text("\n\n".join(blocks)+"\n",encoding="utf-8")


if __name__ == "__main__":
    main()
