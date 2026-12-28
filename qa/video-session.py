"""Offline exercise for the library metadata boundary. No HTTP or media requests."""
import asyncio
import json
import sys
import tempfile
from pathlib import Path
from types import SimpleNamespace as Row

sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'deploy'))
from video_session import VideoLibrary, serve, trusted, rendition, playback_address

MID="testMID001"
VID="fixtureVideo"
ADDRESS="https://fixture.video.qq.com/example.mp4?fixture=unit-test"

ROOT_URL="https://fixture.video.qq.com/"
def split_option(**changes):
    fields=dict(url=["http://fixture.video.qq.com/",ROOT_URL],comm_url=[],
                cn="example.mp4",freeflow_url=["http://fixture.video.qq.com/example.mp4",ADDRESS])
    fields.update(changes)
    return option(**fields)

def option(**changes):
    args={"filetype":30,"code":0,"format":265,"expire":3600,"file_size":1200000,"url":[ADDRESS]}
    args.update(changes)
    return Row(**args)

class Library:
    def __init__(self):
        self.song=self.mv=self
        self.track=Row(mid=MID,id=7,status=0,mv=Row(vid=VID))
        self.info=Row(vid=VID,related_songs=[7],msg="",duration=155)
        self.grant=Row(duration=155,mp4=[split_option(),split_option(filetype=40,code=1000)])
        self.resolved=0

    async def query_song(self,ids):
        assert [row.mid for row in ids]==[MID]
        return Row(tracks=[self.track])

    async def get_detail(self,ids):
        assert ids==[VID]
        return Row(data={VID:self.info})

    async def get_mv_urls(self,ids):
        self.resolved+=1
        assert ids==[VID]
        return Row(data={VID:self.grant})

async def main(sock):
    lib=Library()
    backend=VideoLibrary(lib,Row)
    service=asyncio.create_task(serve(backend,sock))
    try:
        for _ in range(40):
            if sock.is_socket():break
            await asyncio.sleep(.02)
        async def req(op,**props):
            reader,writer=await asyncio.open_unix_connection(sock)
            data=dict(op=op,mids=[MID],quality="auto")
            data.update(props)
            writer.write(json.dumps(data).encode()+b'\n')
            await writer.drain()
            out=await asyncio.wait_for(reader.read(),1)
            writer.close()
            await writer.wait_closed()
            return json.loads(out)
        assert (await req("ping"))=={"ready":True}
        for bad in [[],[MID]*21,["../untrusted"],[ADDRESS]]:
            assert await req("check",mids=bad)=={}
        assert await req("session",vid="../untrusted")=={}
        assert await req("session",vid="wrong-VID")=={"items":{}}
        assert lib.resolved==0
        q=await req("check")
        assert q=={"items":{MID:{"vid":VID}}} and lib.resolved==1
        assert await req("check")==q and lib.resolved==1
        assert ADDRESS not in repr(backend.cache)
        result=(await req("session",vid=VID))["items"][MID]
        assert result["quality"]=="720p" and result["format"]==265 and result["url"]==ADDRESS
        assert lib.resolved==2
        lib.grant.mp4=[option(code=2000)]
        assert await req("session",vid=VID)=={"items":{}}
        assert lib.resolved==3
        lib.info.related_songs=[234]
        assert await req("session",vid=VID)=={"items":{}}
        lib.info.related_songs=[7]
        lib.track.status=1
        assert await req("session",vid=VID)=={"items":{}}
        assert lib.resolved==3
        print('Catalog checks, endpoint isolation, cache privacy, current rights and association verified')
    finally:
        service.cancel()
        await asyncio.gather(service,return_exceptions=True)

if __name__=="__main__":
    assert playback_address(split_option())==ADDRESS
    assert playback_address(split_option(url=[ADDRESS],freeflow_url=[]))==ADDRESS
    assert playback_address(split_option(comm_url=[ADDRESS],freeflow_url=[]))==ADDRESS
    stale=ADDRESS+"%2Fopaque&next=1%2B2"
    assert playback_address(split_option(freeflow_url=[stale]))==stale
    assert playback_address(split_option(cn="other.mp4")) is None
    assert playback_address(split_option(freeflow_url=[])) is None
    assert playback_address(split_option(freeflow_url=[None,False])) is None
    assert playback_address(split_option(freeflow_url=["https://bad.domain/example.mp4"])) is None
    assert rendition(Row(duration=130,mp4=[split_option(code=1000)]),"auto") is None
    assert rendition(Row(duration=130,mp4=[split_option(expire=0)]),"auto") is None
    assert rendition(Row(duration=130,mp4=[split_option(freeflow_url=[])]),"auto") is None
    mixed=Row(duration=200,mp4=[split_option(filetype=40,freeflow_url=[]), split_option(filetype=30)])
    assert rendition(mixed,"auto")["quality"]=="720p"
    for suffix in ("","?q=foo","a/","../a.mp4","a/..","%2e%2E","//","%00","file|bad","%ZZ","%FF"):
        assert not trusted(ROOT_URL+suffix),suffix
    for bad in ["https://example.invalid/","https://video.qq.com.evil.invalid/","https://video.qq.com:8443/a",
                "https://user@video.qq.com/","http://video.qq.com/","https://127.0.0.1/video",
                "https://video.qq.com/clip#fragment","https://a.qq.com/evil\n"]:
        assert not trusted(bad)
    for invalid in [option(code=1000),option(expire=0),option(file_size=0),option(url=[]),option(format=0),
                    option(file_size=1<<35),option(url=["file:///tmp/demo"])]:
        assert rendition(Row(duration=200,mp4=[invalid]),'auto') is None
    options=Row(duration=240,mp4=[option(filetype=10),option(filetype=30),option(filetype=40)])
    assert rendition(options,"720p")["quality"]=="720p"
    assert rendition(options,"auto")["quality"]=="1080p"
    with tempfile.TemporaryDirectory() as folder:
        asyncio.run(main(Path(folder)/"s"))
