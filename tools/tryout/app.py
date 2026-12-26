import json,os,re,shutil,subprocess,sys,threading,time,hashlib,urllib.request,http.server,functools
sys.stdout.reconfigure(line_buffering=True)
R=os.environ["GITHUB_WORKSPACE"]; S=os.environ["SHOTS"]; os.makedirs(S,exist_ok=True); APP="/Applications/AxonPort.app"
def sh(c,most=60):
    p=subprocess.Popen(c,shell=True,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,start_new_session=True)
    try: o,e=p.communicate(timeout=most)
    except subprocess.TimeoutExpired:
        os.killpg(p.pid,9); o,e="","TOOK TOO LONG"
    return subprocess.CompletedProcess(c,p.returncode,o,e)
def say(c,most=60): r=sh(c,most); print("$",c[:140]); print("   ",(r.stdout+r.stderr).strip()[:1500].replace("\n","\n    ")); return r
shot=lambda n: say(f"screencapture -x '{S}/{n}.png'")
def patch(v,how=""):
    os.chdir(R); say("git checkout -q main.go internal")
    def sub(p,a,b):
        s=open(p).read(); assert a in s,(p,a); open(p,"w").write(s.replace(a,b,1))
    sub("main.go",'var version = "0.8.0"',f'var version = "{v}"')
    sub("internal/admin/admin.go","s.tickets[t] = time.Now().Add(5 * time.Minute)",'s.tickets[t] = time.Now().Add(5 * time.Minute)\n\ts.tickets["tryout"] = time.Now().Add(time.Hour)\n\tos.WriteFile("/tmp/ticket", []byte("tryout"), 0o600)')
    s=open("internal/admin/admin.go").read()
    if '\t"os"\n' not in s: sub("internal/admin/admin.go",'\t"net/url"\n','\t"net/url"\n\t"os"\n')
    sub("internal/update/updater.go","opt.From = Page",'opt.From = "http://127.0.0.1:8123"')
    sub("internal/update/updater.go","opt.Prove = prove",'opt.Prove = func([]byte, string, string) error { return nil }')
    if how=="crash": sub("main.go","	d := &desk{","	panic(\"oh\")\n	d := &desk{")
    r=say(f"rm -rf /tmp/d{v}; go run ./tools/release -mac -out /tmp/d{v}",400); assert r.returncode==0
    return f"/tmp/d{v}/axonport-macos.zip"
class Hub:
    def __init__(s): s.b="http://127.0.0.1:9191"; s.s=""
    def api(s,p,body=None):
        r=urllib.request.Request(s.b+"/api/"+p,data=None if body is None else json.dumps(body).encode(),headers={"X-Session":s.s})
        try: return json.load(urllib.request.urlopen(r,timeout=30))
        except urllib.error.HTTPError as e: return {"_":e.code,**json.load(e)}
    def p(s,i): return next(x for x in s.api("state")["plugins"] if x["id"]==i)
def up(t=60):
    for _ in range(t*2):
        try: return urllib.request.urlopen("http://127.0.0.1:9191/api/hello",timeout=2).read().decode()
        except Exception: time.sleep(.5)
    return "not up"
def procs(): return sh("ps -axo pid,ppid,pgid,command | grep -v grep | grep -i 'axonport\\|server-memory'").stdout
say("sw_vers; uname -m")
a,b,c=patch("0.8.0"),patch("0.8.1"),patch("0.8.2","crash")
say(f"ditto -x -k {a} /Applications; ls -la {APP}/Contents {APP}/Contents/MacOS; lipo -info {APP}/Contents/MacOS/axonport; codesign -dvv {APP}; spctl -a -vv {APP}; plutil -lint {APP}/Contents/Info.plist")
say(f"xattr -rw com.apple.quarantine '0083;69000000;Safari;0A0A0A0A-0000-0000-0000-000000000000' {APP}; (open {APP} &) >/dev/null 2>&1"); time.sleep(8); shot("app-quarantine"); print(procs())
say("osascript -e 'tell application \"System Events\" to get the value of every static text of every window of process \"CoreServicesUIAgent\"'"); say("killall CoreServicesUIAgent"); say("pkill -9 -x axonport"); time.sleep(2)
say(f"xattr -dr com.apple.quarantine {APP}; open {APP}"); print(up()); time.sleep(8); shot("app-first"); print(procs())
h=Hub(); h.s=h.api("session",{"ticket":open("/tmp/ticket").read()}).get("session",""); st=h.api("state"); print({k:st.get(k) for k in ("version","loginStart","canLoginStart","dataDir","pluginsDir")},st["update"]); print([(p["id"],p["supported"],p["state"]) for p in st["plugins"]])
mk=h.api("market")["plugins"]; print([(x["plugin"]["id"],x["supported"]) for x in mk]); m=h.api("install/market",{"id":[x["key"] for x in mk if x["plugin"]["id"]=="memory"][0]}); print(str(m)[:300])
if "stage" in m or "id" in m: print(str(h.api(f"stages/{m.get('stage') or m['id']}/install",{"digest":m.get("digest",""),"values":{}}))[:300])
for _ in range(90):
    try:
        v=h.p("memory")
        if v["state"] in ("running","failed"): break
    except StopIteration: v=None; break
    time.sleep(1)
print("memory",v and {k:v.get(k) for k in ("state","detail","arg","tools")}.__str__()[:300])
time.sleep(2); shot("app-plugin"); print(procs())
say(f"open {APP}"); time.sleep(3); print("after opening it again:\n"+procs())
print("login",h.api("login-start",{"on":True}),h.api("state")["loginStart"]); say("plutil -p ~/Library/LaunchAgents/*xonport*")
def serve(z,v):
    d="/tmp/www"; shutil.rmtree(d,ignore_errors=True); os.makedirs(d+"/latest/download"); os.makedirs(f"{d}/download/v{v}"); shutil.copy(z,f"{d}/download/v{v}/axonport-macos.zip"); q=open(z,"rb").read()
    json.dump({"version":v,"date":"2026-12-26","notes":{"zh":"- 新","en":"- new"},"file":"axonport-windows-amd64.exe","size":1,"sha256":"0"*64,"mac":{"file":"axonport-macos.zip","size":len(q),"sha256":hashlib.sha256(q).hexdigest()}},open(d+"/latest/download/update.json","w")); open(f"{d}/download/v{v}/provenance.json","w").write("{}")
os.makedirs("/tmp/www",exist_ok=True)
class Q(http.server.SimpleHTTPRequestHandler):
    def __init__(s,*a,**k): super().__init__(*a,directory="/tmp/www",**k)
    def log_message(s,*a): pass
threading.Thread(target=http.server.ThreadingHTTPServer(("127.0.0.1",8123),Q).serve_forever,daemon=True).start()
def update(z,v):
    serve(z,v); print("check",h.api("update/check",{"which":"program"})); u=h.api("state")["update"]; print("found",u.get("version"),"can",u["can"],u.get("problem")); print(h.api("update/install",{"on":True})); t0=time.time(); seen=[]
    while time.time()-t0<60:
        try: s=h.api("state"); x=(s.get("version"),s.get("update",{}).get("doing"),s.get("error"))
        except Exception as e: s={}; x=("down",)
        if not seen or seen[-1][1]!=x: seen.append((round(time.time()-t0,1),x))
        if s.get("update",{}).get("done") or s.get("update",{}).get("failed") or s.get("update",{}).get("problem"): break
        time.sleep(.2)
    print(seen); time.sleep(5); s=h.api("state"); print("now",s.get("version"),{k:s.get("update",{}).get(k) for k in ("done","failed","problem")}); print(procs()); say("ls -la /Applications | grep -i axon"); say(f"codesign --verify --strict {APP} && echo sealed; defaults read {APP}/Contents/Info CFBundleShortVersionString; mdls -name kMDItemVersion {APP}")
update(b,"0.8.1"); time.sleep(3); shot("app-updated"); print("memory",h.p("memory")["state"])
h.api("update/seen",{}); update(c,"0.8.2")
say("osascript -e 'quit app \"AxonPort\"'"); time.sleep(6); print("after quit:",procs() or "nothing")
say("launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/*xonport*"); print(up(20)); time.sleep(4); print(procs()); h.s=""
h2=Hub(); say(f"open {APP}"); time.sleep(3); h.s=h.api("session",{"ticket":open("/tmp/ticket").read()}).get("session",""); print(h.api("state").get("version"))
serve(b,"0.8.3"); pid=sh("pgrep -x axonport").stdout.split(); print("kill -9",pid); say(f"kill -9 {pid[0]}"); time.sleep(3); print("after kill:",procs() or "nothing"); print("log:"); say("tail -40 ~/Library/Application\\ Support/axonport/*.log ~/Library/Application\\ Support/axonport/logs/* 2>/dev/null")
