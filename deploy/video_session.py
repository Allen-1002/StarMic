"""Per-recording MV availability and native playback sessions for StarMic.

The only peer is the StarMic library gateway on a private Unix socket.
No media transfer, arbitrary URL input, login material or disk cache.
"""
import asyncio
import json
import logging
import os
from pathlib import Path
import re
import tempfile
import time
from urllib.parse import unquote, urlsplit

SOCKET = Path("/video/session.sock")
MID = re.compile(r"[A-Za-z0-9]{8,32}")
VID = re.compile(r"[A-Za-z0-9_-]{6,40}")
HEIGHT = {10: 360, 20: 480, 30: 720, 40: 1080}
QUALITY = {"auto": 1080, "720p": 720, "1080p": 1080}
MAX_SIZE = 2 * 1024**3


def trusted(url, filename=""):
    """Accept only complete HTTPS media references usable by the TV."""
    if not isinstance(url, str) or not url or len(url) > 4096 or not url.isascii():
        return False
    if re.search(r'[\x00-\x20\x7f\[\]{}^\\|<>"#\x60]|%(?![a-fA-F0-9]{2})', url):
        return False
    try:
        u = urlsplit(url)
        if (u.scheme != "https" or u.port is not None or u.username is not None
                or len(u.netloc) > 253 or not u.path.startswith("/")
                or not re.fullmatch(r"(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+qq\.com",
                                    u.netloc.lower())):
            return False
        parts = unquote(u.path, errors="strict").split("/")[1:]
        if any(not part.strip() or part in (".", "..") or "\\" in part
               or any(ord(ch) < 32 for ch in part) for part in parts):
            return False
        return not filename or parts[-1] == filename
    except (ValueError, UnicodeError):
        return False


def playback_address(item):
    # With QQMusicApi 0.9.1, url can contain CDN origins only (path "/").
    # Select a complete provider-supplied address from this successful
    # rendition. Never construct a link, change its query or join fields
    # across different renditions. No transport fallback after a refusal.
    filename = getattr(item, "cn", "")
    if not isinstance(filename, str):
        return None
    for field in ("url", "comm_url", "freeflow_url"):
        candidates = getattr(item, field, None)
        if not isinstance(candidates, (list, tuple)):
            continue
        for address in candidates:
            if trusted(address, filename):
                return address
    return None


def rendition(grant, quality):
    """Only complete renditions affirmatively offered by this SDK response."""
    if not grant or not 0 < grant.duration <= 7200:
        return None
    playable = []
    for item in grant.mp4:
        height = HEIGHT.get(item.filetype)
        if (not height or height > QUALITY[quality] or item.code != 0 or
                item.expire <= 0 or item.format not in (264, 265) or not 0 < item.file_size <= MAX_SIZE):
            continue
        address = playback_address(item)
        if address:
            playable.append((height, item.format == 264, item, address))
    if not playable:
        return None
    height, _, item, address = max(playable, key=lambda row: row[:2])
    return dict(url=address, quality=f"{height}p", format=item.format,
                size=item.file_size, durationMs=grant.duration*1000)


class VideoLibrary:
    def __init__(self, client, query_type):
        self.client = client
        self.query_type = query_type
        self.cache = {}  # availability only, never store playback grants
        self.gate = asyncio.Semaphore(3)

    async def recordings(self, ids):
        """Require agreement in both directions. Do not infer identity from a title."""
        response = await self.client.song.query_song([self.query_type(mid=v) for v in ids])
        tracks = {s.mid:s for s in response.tracks if s.mid in ids and s.status == 0
                  and s.mv and VID.fullmatch(s.mv.vid)}
        if not tracks:
            return {}
        vids = list(dict.fromkeys(t.mv.vid for t in tracks.values()))
        detail = (await self.client.mv.get_detail(vids)).data
        return {mid:t.mv.vid for mid,t in tracks.items()
                if (d := detail.get(t.mv.vid)) and d.vid == t.mv.vid and t.id in d.related_songs
                and not d.msg and 0 < d.duration <= 7200}

    async def resolve(self, ids, quality, expected=None):
        mapping = await self.recordings(ids)
        if expected is not None and mapping.get(ids[0]) != expected:
            return {}
        if not mapping:
            return {}
        grants = (await self.client.mv.get_mv_urls(list(dict.fromkeys(mapping.values())))).data
        out = {}
        for mid, vid in mapping.items():
            choice = rendition(grants.get(vid),quality)
            if choice:
                # The separate session call carries the playback reference to
                # the authorized current TV only. Never include it in discovery.
                out[mid] = dict(vid=vid, **choice) if expected is not None else {"vid":vid}
        return out

    async def handle(self, req):
        if not isinstance(req,dict):
            return {}
        ids, quality, op = req.get("mids"), req.get("quality"), req.get("op")
        if op == "ping":
            return {"ready":True}
        if (not isinstance(ids,list) or not 1 <= len(ids) <= 20 or
                not all(isinstance(mid,str) and MID.fullmatch(mid) for mid in ids) or
                quality not in QUALITY):
            return {}
        ids = list(dict.fromkeys(ids))
        async with self.gate:
            if op == "session":
                expected = req.get("vid")
                if len(ids)!=1 or not isinstance(expected,str) or not VID.fullmatch(expected):
                    return {}
                return {"items":await self.resolve(ids,quality,expected)}
            if op != "check":
                return {}
            now = time.monotonic()
            if len(self.cache)>512:
                self.cache.clear()
            missing = [v for v in ids if self.cache.get((v,quality),(0,None))[0]<=now]
            if missing:
                matches = await self.resolve(missing,quality)
                for mid in missing:
                    self.cache[mid,quality] = (now+(180 if mid in matches else 25),matches.get(mid))
            return {"items":{v:val for v in ids if (val:=self.cache.get((v,quality),(0,None))[1])}}


async def serve(lib, path=SOCKET):
    async def connection(reader,writer):
        try:
            line=await asyncio.wait_for(reader.readline(),1)
            reply=await asyncio.wait_for(lib.handle(json.loads(line)),7.5)
            writer.write(json.dumps(reply,separators=(',',':')).encode()+b'\n')
            await asyncio.wait_for(writer.drain(),1)
        except Exception:
            # No exceptions or addresses from the service enter logs.
            pass
        finally:
            writer.close()
    if path.is_socket():
        path.unlink()
    server=await asyncio.start_unix_server(connection,path=str(path),limit=2048,backlog=12)
    async with server:
        await server.serve_forever()


async def main():
    from qqmusic_api import Client
    from qqmusic_api.modules.song import SongQueryInfo
    logging.disable(logging.CRITICAL)
    with tempfile.TemporaryDirectory() as home:
        async with Client(device_path=Path(home)/"device.json") as client:
            await serve(VideoLibrary(client,SongQueryInfo))


if __name__=="__main__":
    os.umask(0o077)
    asyncio.run(main())
