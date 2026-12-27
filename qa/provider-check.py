"""Optional validation for an owner-operated local StarMic. Never prints a code or logs in.
Without --consent-test it does not ask Music Assistant for a provider consent screen.
"""
import argparse
import base64
import http.client
from ipaddress import IPv4Address
import json
from pathlib import Path
import struct
import time

parser=argparse.ArgumentParser()
parser.add_argument('--pin-file',type=Path,required=True)
parser.add_argument('--consent-test',action='store_true')
parser.add_argument('--host',default='127.0.0.1')
parser.add_argument('--port',default=9321,type=int)
args=parser.parse_args()
host=IPv4Address(args.host)
if not (host.is_loopback or host.is_private) or host.is_unspecified:
    parser.error('Use a loopback or private IPv4 address')

def call(path, token='', data=None, expect=200):
    c=http.client.HTTPConnection(args.host,args.port,timeout=20)
    try:
        h={'Content-Type':'application/json'}
        if token:
            h['Authorization']='Bearer '+token
        c.request('POST' if data is not None else 'GET','/api/'+path, json.dumps(data) if data is not None else None,h)
        r=c.getresponse()
        assert r.status==expect, (path, r.status)
        return json.loads(r.read())
    finally:
        c.close()

health=call('health')
assert not health['demo'] and health['apk']
if health.get('lanJoin'):
    tv=call('tv',data={'demo':False})
else:
    assert call('tv',data={'demo':False},expect=403)['code']=='TV_PIN'
    tv=call('tv',data={'demo':False,'pin':args.pin_file.read_text().strip()})
assert tv['state']['mode']=='library'
token=tv['token']
remote=call('join',data={'code':tv['code']})['token']
call('tv/connect',remote,{'action':'start'},expect=403)
call('tv/audio',remote,expect=403)
print('Bound TV required. Remote has no account or audio access.')
c=http.client.HTTPConnection(args.host,args.port,timeout=20)
try:
    c.request('GET','/api/tv/audio',headers={'Authorization':'Bearer '+token})
    response=c.getresponse()
    assert response.status==200 and response.read(4)==b'SM01'
    for i in range(35):
        s=call('state',token)
        if s.get('canConnect') or s.get('outputReady'):
            break
        time.sleep(0.7)
    print('Player registration:',s.get('sourceStatus'),s.get('providerLabel'))
    assert s.get('canConnect') or s.get('outputReady')
    if s.get('canConnect') and args.consent_test:
        try:
            t=call('tv/connect',token,{'action':'start'})
            for i in range(10):
                if t['status']!='waiting' or t.get('image'):
                    break
                time.sleep(1)
                t=call('tv/connect',token,{'action':'poll'})
            assert t['status']=='waiting',t['status']
            img=base64.b64decode(t['image'],validate=True)
            assert img.startswith(b'\x89PNG')
            width,height=struct.unpack('>II',img[16:24])
            assert 32<=width<=1536 and width==height
            assert t['image'] not in json.dumps(call('state',remote))
            print('Consent screen image valid. Not sent to remote.')
        finally:
            assert call('tv/connect',token,{'action':'cancel'})['status']=='cancelled'
            assert call('tv/connect',token,{'action':'poll'})['status']=='expired'
            print('Consent flow cancelled. No user account linked by test.')
finally:
    c.close()
