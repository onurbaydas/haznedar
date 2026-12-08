#!/usr/bin/env python3
"""Record the online demo's data from a running Haznedar.

Every GET the web UI makes is asked once from a real daemon (the lab's demo VM), and the
answers are written to web/src/lib/demo/data.json, made anonymous on the way: the host's name
and addresses, the lab's disk serials and the small lab disks become those of a believable
home NAS. The demo build answers the UI from this file (web/src/lib/demo.ts).

    HZ_URL=https://192.168.122.44:8421 HZ_USER=hzadmin HZ_PASS=… dev/demo/capture.py
"""
import http.cookiejar
import json
import os
import re
import ssl
import sys
import urllib.parse
import urllib.request

URL = os.environ["HZ_URL"].rstrip("/")
OUT = os.path.join(os.path.dirname(__file__), "..", "..", "web", "src", "lib", "demo", "data.json")

ctx = ssl.create_default_context()
ctx.check_hostname = False
ctx.verify_mode = ssl.CERT_NONE  # the lab daemon's own self-signed certificate
jar = http.cookiejar.CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPSHandler(context=ctx), urllib.request.HTTPCookieProcessor(jar))


def call(method, path, body=None, csrf=""):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(URL + "/api/v1" + path, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", "application/json")
    if csrf:
        req.add_header("X-CSRF-Token", csrf)
    with opener.open(req) as r:
        return json.loads(r.read() or b"null")


login = call("POST", "/auth/login", {"user": os.environ["HZ_USER"], "password": os.environ["HZ_PASS"]})
q = urllib.parse.quote
out = {}


def get(path):
    out[path] = call("GET", path)
    return out[path]


for p in ["/auth/me", "/system", "/pools", "/adoptable", "/users", "/jobs", "/ledger", "/monitor",
          "/quotas", "/ssh", "/cloud", "/services", "/iscsi", "/audit", "/auth/tokens",
          "/auth/settings", "/commands"]:
    get(p)
for d in get("/disks"):
    get("/disks/%s/smart" % q(d["name"]))
for s in get("/shares"):
    get("/shares/%s/snapshots" % q(s["name"]))
for t in get("/tasks"):
    if t.get("kind") == "backup":
        get("/tasks/%s/backups" % q(t["id"]))
    for r in (t.get("runs") or [])[:3]:
        get("/tasks/%s/runs/%s" % (q(t["id"]), q(r["start"])))
call("POST", "/auth/logout", {}, login["csrf"])

# --- anonymous and believable ---------------------------------------------------------------
text = json.dumps(out)
for a, b in [("hz-deb13", "family-nas"), ("192.168.122.44", "192.168.1.20"), ("192.168.122.", "192.168.1."),
             ("192.168.1.1\"", "192.168.1.10\""), ("hzadmin", "admin"), ("HZLAB-deb13-", "WD-WX12D80A1B2"),
             ('"lab"', '"deniz"'), ("/home/lab", "/home/deniz"), ('"user": "root"', '"user": "admin"')]:
    text = text.replace(a, b)
text = re.sub(r"virtio-WD-WX12D80A1B2([A-Z])", r"ata-WDC_WD40EFZX-68AWUN0_WD-WX12D80A1B2\1", text)
text = text.replace("ata-WDC_WD40EFZX-68AWUN0_WD-WX12D80A1B2D", "ata-ST4000VN006-3CW104_ZW60A1B2D")
text = text.replace("WD-WX12D80A1B2D", "ZW60A1B2D")  # vdd is a Seagate: its serial looks like one
text = re.sub(r"6\.12\.[0-9]+\+deb13-cloud-amd64", "6.12.57+deb13-amd64", text)
data = json.loads(text)

# The lab's disks are 4 GB: a home NAS has 4 TB ones (and a 500 GB system disk).
SIZE_KEYS = {"size", "used", "free", "total", "avail", "available", "capacity", "quotaBytes", "limit",
             "allocated", "referenced", "usedBytes", "freeBytes", "sizeBytes", "bytes"}


def scale(v, f):
    if isinstance(v, dict):
        return {k: (int(x * f) if k in SIZE_KEYS and isinstance(x, int) and not isinstance(x, bool) else scale(x, f))
                for k, x in v.items()}
    if isinstance(v, list):
        return [scale(x, f) for x in v]
    return v


for k in list(data):
    if k.startswith("/disks"):
        continue
    data[k] = scale(data[k], 1000)

models = {"vdb": "WDC WD40EFZX-68AWUN0", "vdc": "WDC WD40EFZX-68AWUN0", "vdd": "ST4000VN006-3CW104"}
for d in data["/disks"]:
    if d["name"] == "vda":
        d.update(size=500107862016, transport="nvme", rotational=False, kind="ssd", vendor="",
                 model="Samsung SSD 980 500GB", serial="S64DNX0T912345X")
        for p in d.get("partitions") or []:
            p["size"] = int(p["size"] * 19.4)
        d["health"] = {"available": True, "passed": True, "status": "good", "temperature": 38,
                       "powerOnHours": 9120, "wearPercent": 3}
    else:
        d.update(size=4000787030016, transport="sata", rotational=True, kind="hdd", vendor="ATA",
                 model=models.get(d["name"], "WDC WD40EFZX-68AWUN0"))
        d["health"] = {"available": True, "passed": True, "status": "good", "temperature": 34,
                       "powerOnHours": 14260, "lastTest": "Short offline: Completed without error"}
    smart = dict(d["health"])
    smart["raw"] = {"model_name": d["model"], "serial_number": d.get("serial", ""), "smart_status": {"passed": True},
                    "temperature": {"current": smart["temperature"]}, "power_on_time": {"hours": smart["powerOnHours"]}}
    data["/disks/%s/smart" % d["name"]] = smart
for t in data["/monitor"].get("tasks") or []:
    t.pop("noSmart", None)

os.makedirs(os.path.dirname(OUT), exist_ok=True)
with open(OUT, "w") as f:
    json.dump(data, f, indent=1, sort_keys=True)
    f.write("\n")
print("wrote %d answers to %s" % (len(data), os.path.relpath(OUT)), file=sys.stderr)
