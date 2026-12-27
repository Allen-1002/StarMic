"""Exercise the private socket without using a music service or user credentials."""
import asyncio
from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace

sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'deploy'))
from word_timing import LIMIT, serve

class Mock:
    def __init__(self):
        self.lyric=self
        self.calls=0

    async def get_lyric(self,mid,*,qrc,trans):
        assert qrc and not trans
        self.calls+=1
        if mid=='errorTest':raise ValueError
        return SimpleNamespace(lyric='A'* (LIMIT+1) if mid=='largeTest' else '[0,300]A(0,300)')

async def test(path):
    client=Mock()
    server=asyncio.create_task(serve(client,path))
    try:
        for _ in range(50):
            if path.is_socket():break
            await asyncio.sleep(.01)
        async def query(msg):
            reader,writer=await asyncio.open_unix_connection(path)
            writer.write(msg+b'\n')
            await writer.drain()
            reply=await asyncio.wait_for(reader.read(),2)
            writer.close()
            await writer.wait_closed()
            return reply
        assert await query(b'../badPath')==b'' and client.calls==0
        assert await query(b'errorTest')==b''
        assert await query(b'largeTest')==b''
        assert await query(b'testMID01')==b'[0,300]A(0,300)'
        print('Timed text socket: identifier, error, size and recovery checks OK')
    finally:
        server.cancel()
        await asyncio.gather(server,return_exceptions=True)

with tempfile.TemporaryDirectory() as folder:
    asyncio.run(test(Path(folder)/'s'))
