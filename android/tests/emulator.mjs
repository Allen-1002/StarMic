// Run with the emulator build and an isolated demo server only. This test consumes its own queue.
// node tests/emulator.mjs <six-digit TV pairing code> [server port] [emulator serial]
import {execFileSync} from "node:child_process";
import {randomUUID} from "node:crypto";
import {mkdirSync, writeFileSync} from "node:fs";
import assert from "node:assert/strict";

const [code,port="19322",serial="emulator-5634"] = process.argv.slice(2);
assert.match(code||"", /^\d{6}$/);
assert.match(serial, /^emulator-\d+$/);
assert.match(port, /^\d{1,5}$/);
const base = "http://127.0.0.1:" + port;
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const adb = (...args) => execFileSync("adb", ["-s",serial,...args], {maxBuffer:9*1024*1024});
const key = (...keys) => adb("shell","input","keyevent",...keys.map(String));
let token;
async function request(path,data) {
    const headers={"Content-Type":"application/json"};
    if (token) headers.Authorization="Bearer "+token;
    const res=await fetch(base+"/api/"+path,{
        method:data?"POST":"GET", headers, body:data?JSON.stringify(data):undefined,
        redirect:"error", signal:AbortSignal.timeout(4000)
    });
    const value=await res.json();
    assert.equal(res.ok,true,value.error);
    return value;
}
const add = id => request("queue",{id,requestId:randomUUID()});
const control = (action,entryId) => request("control",{action,entryId,requestId:randomUUID()});
async function snap(name) {
    await delay(450);
    writeFileSync("build/"+name+".png",adb("exec-out","screencap","-p"));
}

mkdirSync("build",{recursive:true});
assert.match(adb("shell","dumpsys","activity","activities").toString(),/ResumedActivity[^\n]+app\.starmic\.tv/i);
const join = await request("join",{code});
assert.equal(join.state.mode,"demo");
assert.equal(join.state.current,null,"Use a fresh empty demo room");
assert.equal(join.state.queue.length,0);
token=join.token;
console.log("TV joined");
await add("aurora");
await add("ferry");
await add("tide");
await delay(6500);
await snap("playing");
key(23);
await delay(250);
assert.equal((await request("state")).paused,false,"first OK should only reveal the controls");
key(23);
await delay(450);
let state=await request("state");
assert.equal(state.paused,true);
const pausedAt=state.positionMs;
key(22,22,23);
await delay(450);
state=await request("state");
assert.equal(state.vocal,true);
assert.equal(state.positionMs,pausedAt);
await snap("paused");
state=await control("resume",state.current.entryId);
await delay(900);
assert.ok((await request("state")).positionMs>pausedAt);
state=await control("next",state.current.entryId);
assert.equal(state.current.id,"ferry");
await snap("second");
key(87);
await delay(500);
state=await request("state");
assert.equal(state.current.id,"tide");
assert.equal(state.lyrics.length,0);
await snap("nolyrics");
console.log("Queue, D-pad pause, audio variant, resume and skip passed");
await add("blue");
await delay(30000);
state=await request("state");
assert.equal(state.current.id,"blue");
await snap("auto");
console.log("Automatic advancement passed");
