"""One operation over a private UNIX socket. No caller-supplied MA commands or URLs."""
import json
import os
from pathlib import Path
import secrets
import socket
import time
import urllib.request as http

SOCKET = Path("/sync/playlist.sock")
OWNER = Path("/run/owner-password")
BASE = "http://127.0.0.1:8095"

class NoRedirect(http.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None

client = http.build_opener(http.ProxyHandler({}), NoRedirect())

def request(path, data, token=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    req = http.Request(BASE + path, data=json.dumps(data).encode(), headers=headers)
    with client.open(req, timeout=4) as resp:
        return json.loads(resp.read(2 << 20))

def synchronize():
    login = request("/auth/login", {
        "provider_id": "builtin", "device_name": "StarMic playlist sync",
        "credentials": {"username": "starmic-owner", "password": OWNER.read_text().strip()},
    })
    token = login["token"]
    def rpc(cmd, **args):
        return request("/api", {"command": cmd, "args": args,
                                "message_id": secrets.token_hex(12)}, token)
    try:
        configs = rpc("config/providers", provider_domain="qqmusic", include_values=False)
        ids = [c["instance_id"] for c in configs if c["domain"] == "qqmusic"]
        if len(ids) != 1:
            return b"unavailable"
        task_id = "music_sync_" + ids[0] + "_playlist"
        task = rpc("tasks/get", task_id=task_id)
        if task["status"] not in ("pending", "running"):
            task = rpc("tasks/run", task_id=task_id)
        end = time.monotonic() + 18
        while task["status"] in ("pending", "running") and time.monotonic() < end:
            time.sleep(0.5)
            task = rpc("tasks/get", task_id=task_id)
        if task["status"] == "success" and task["id"] == task_id:
            return b"ok"
        return b"timeout" if task["status"] in ("pending", "running") else b"failed"
    finally:
        for attempt in range(3):
            try:
                if request("/auth/logout", {}, token).get("success"):
                    break
            except Exception:
                time.sleep(0.2)
        else:
            print("Temporary library session logout unconfirmed", flush=True)

def serve():
    os.umask(0o077)
    if SOCKET.is_socket():
        SOCKET.unlink()
    with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as listener:
        listener.bind(str(SOCKET))
        listener.listen(3)
        last = -60
        while True:
            conn, _ = listener.accept()
            with conn:
                conn.settimeout(2)
                try:
                    if conn.recv(5, socket.MSG_WAITALL) != b"SYNC\n":
                        continue
                    if time.monotonic() - last < 30:
                        result = b"busy"
                    else:
                        last = time.monotonic()
                        try:
                            result = synchronize()
                        except Exception:
                            result = b"failed"
                    conn.sendall(result)
                except OSError:
                    continue

if __name__ == "__main__":
    serve()
