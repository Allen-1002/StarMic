"""Local regression ONLY. Requires three artificial calibration signals.
Left/right: shared 937 Hz tone and opposite 95 Hz tone, 48 kHz, 48s each.
"""
from pathlib import Path
from urllib.request import Request, urlopen
from urllib.error import HTTPError
import json, time, threading, os, uuid, struct, math
from collections import deque

BASE = 'http://127.0.0.1:19331/api/'
def call(path, token='', data=None, code=200):
    headers={'Content-Type':'application/json'}
    if token:
        headers['Authorization']='Bearer '+token
    req=Request(BASE+path, headers=headers, data=None if data is None else json.dumps(data).encode())
    try:
        with urlopen(req,timeout=12) as r:
            assert code==r.status, (path,r.status)
            return json.load(r)
    except HTTPError as e:
        if e.code!=code:raise
        return {}

def until(condition,seconds=10):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        if condition():return
        time.sleep(.08)
    raise AssertionError('timeout')

def read(stream, n):
    data=stream.read(n)
    assert len(data)==n
    return data

tv=call('tv',data={'pin':Path(os.environ['STARMIC_TV_PIN_FILE']).read_text().strip()})
assert tv['state']['providerLabel']=='音乐资料库'
token=call('join',data={'code':tv['code']})['token']
frames=deque(maxlen=60)
def receive():
    with urlopen(Request(BASE+'tv/audio',headers={'Authorization':'Bearer '+tv['token']}),timeout=15) as stream:
        assert read(stream,4)==b'SM01'
        while True:
            kind,n=struct.unpack('>BI',read(stream,5))
            b=read(stream,n)
            if kind==2:
                m=s=0
                for left,right in struct.iter_unpack('<hh',b):
                    m+=(left+right)**2
                    s+=(left-right)**2
                frames.append((m/n,s/n))
            elif kind in (1,3,4):frames.clear()
threading.Thread(target=receive,daemon=True).start()
def state():return call('state',token)
def act(action,**kwargs):
    current=state()['current']
    payload=dict(action=action,requestId=uuid.uuid4().hex,entryId=current['entryId'] if current else '',**kwargs)
    return call('control',token,payload)
def level():
    time.sleep(.28)
    frames.clear()
    until(lambda:len(frames)>=10)
    return [round(math.sqrt(sum(col)/len(col)),1) for col in zip(*list(frames))]
until(lambda:state()['outputReady'])
assert state()['volume']==100
songs=call('search?q=Calibration',token)['songs']
assert sorted(x["title"] for x in songs)==['Calibration 1','Calibration 2','Calibration 3']
# Optional full timeout regression against MA's default 30s pause timeout.
if os.environ.get('STARMIC_LONG_PAUSE') == '1':
    for s in songs[:2]:
        call('queue',token,dict(id=s['id'],requestId=uuid.uuid4().hex))
    until(lambda:len(state()['queue'])==1)
    act('seek',positionMs=13000)
    until(lambda:state()['positionMs']>=12000)
    time.sleep(1)
    act('pause')
    until(lambda:state()['paused'])
    parked=state()
    for _ in range(8):
        # Real televisions also poll state while no audio is flowing.
        call('state',tv['token'])
        time.sleep(5)
    after=state()
    assert after['paused'] and after['current']==parked['current']
    assert after['queue']==parked['queue']
    assert abs(after['positionMs']-parked['positionMs'])<1500
    call('queue',token,dict(id=songs[2]['id'],requestId=uuid.uuid4().hex))
    until(lambda:len(state()['queue'])==2)
    assert state()['paused']
    act('resume')
    until(lambda:not state()['paused'] and state()['positionMs']>=12000)
    assert state()['current']['entryId']==parked['current']['entryId']
    assert [s['id'] for s in state()['queue']]==[s['id'] for s in songs[1:]]
    assert level()[0]>0
    print('Timeout, append and resume passed')
    for remaining in (1,0):
        act('next')
        until(lambda:state()['current'] and len(state()['queue'])==remaining)
    time.sleep(2)
    act('seek',positionMs=44000)
    until(lambda:not state()['current'],14)
    assert not state()['queue']
    print('Natural end passed')
    raise SystemExit(0)
for s in songs:
    call('queue',token,dict(id=s['id'],requestId=uuid.uuid4().hex))
until(lambda:len(state()['queue'])==2)
a=state()['current']['entryId']
assert not state()['hasPrevious'] and state()['canSeek'] and state()['canReduce']
original=level()
assert original[0]>0 and original[1]>0
assert not act('vocal',vocal=False)['vocal']
reduced=level()
assert not state()['vocal']
assert act('vocal',vocal=True)['vocal']
restored=level()
act('volume',volume=40)
quiet=level()
act('volume',volume=0)
silent=level()
print('RMS (mid/side)',original,reduced,restored,quiet,silent)
assert reduced[0]<original[0]*.17 and reduced[1]>original[1]*.95
assert abs(restored[0]/original[0]-1)<.08
assert abs(quiet[0]/original[0]-.4)<.04 and silent==[0,0]
act('volume',volume=100)
act('seek',positionMs=25500)
until(lambda:24500<state()['positionMs']<30000)
time.sleep(.9)
print("seek",state()['positionMs'])
act('restart')
until(lambda:state()['positionMs']<3500)
time.sleep(.75)
print('restart',state()['positionMs'])
act('next')
until(lambda:state()['hasPrevious'] and state()['current']['id']==songs[1]['id'])
act('seek',positionMs=12000)
until(lambda:state()['positionMs']>=10000)
time.sleep(1)
act('previous')
until(lambda:state()['current'] and state()['current']['entryId']==a)
print('previous after seek > 5s', state()['current']['title'])
assert len(state()['queue'])==2
act("pause")
until(lambda:state()['paused'])
act("seek",positionMs=6200)
until(lambda:not state()['paused'] and state()['positionMs']>=5000)
assert level()[0]>0
print('controls passed')
