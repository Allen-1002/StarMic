"""Optional QQ timed text for the current recording, through the installed library SDK."""
import asyncio
import logging
import os
import re
import tempfile
from pathlib import Path

SOCKET = Path("/words/timing.sock")
LIMIT = 256 * 1024


async def lookup(client, mid):
    result = await asyncio.wait_for(
        client.lyric.get_lyric(mid, qrc=True, trans=False), timeout=6
    )
    text = (result.lyric or "").encode("utf-8")
    return text if len(text) <= LIMIT else b""


async def serve(client, path=SOCKET):
    slots = asyncio.Semaphore(2)

    async def handle(reader, writer):
        try:
            line = await asyncio.wait_for(reader.readline(), timeout=1)
            if not re.fullmatch(rb"[a-zA-Z0-9]{8,32}\n", line):
                return
            if slots.locked():
                return
            async with slots:
                data = await lookup(client, line[:-1].decode("ascii"))
            writer.write(data)
            await asyncio.wait_for(writer.drain(), timeout=1)
        except Exception:
            # Don't log the library response, titles, identifiers, or exceptions.
            pass
        finally:
            writer.close()

    if path.is_socket():
        path.unlink()
    server = await asyncio.start_unix_server(handle, path=str(path), limit=64, backlog=6)
    async with server:
        await server.serve_forever()


async def main():
    from qqmusic_api import Client
    logging.disable(logging.CRITICAL)
    with tempfile.TemporaryDirectory() as private:
        async with Client(device_path=Path(private) / "device.json") as client:
            await serve(client)


if __name__ == "__main__":
    os.umask(0o077)
    asyncio.run(main())
