"""Exercise actual decoding via the running Compose server in a disposable sandbox."""
from http.cookiejar import CookieJar
import json
import os
from pathlib import Path
import subprocess
import time
import urllib.request as http

client = http.build_opener(http.HTTPCookieProcessor(CookieJar()))


def api(route, **payload):
    req = http.Request("http://127.0.0.1:30171/api/"+route, json.dumps(payload).encode(),
                       {"X-Extractarr": "1", "Content-Type": "application/json"})
    with client.open(req, timeout=10) as response:
        return json.load(response)


def wait(ids):
    for _ in range(200):
        results = [j for j in api("jobs") if j["ID"] in ids and j["End"]]
        if len(results) == len(ids):
            return results
        time.sleep(.2)
    raise TimeoutError(ids)


if __name__ == "__main__":
    api("login", Password=os.environ["ADMIN_PASSWORD"])
    items = api("files", Path="/games")["items"]
    ids = []
    for item in items:
        if item["Format"] and item["Name"].startswith(("sample-", "bundle-", "legacy.", "game.", "protected.", "test_")):
            ids.append(api("add", Name=item["Name"], Path="/games"))
    results = wait(ids)
    assert len(results) == 14, len(results)
    for j in results:
        if j["Name"] == "protected.7z":
            assert j["State"] == "Waiting for password", j
            api("control", ID=j["ID"], Name="retry", Password="example")
            j = wait([j["ID"]])[0]
        print(j["Name"], j["State"], j["Done"], j["Message"])
    assert all(j["State"] == "Completed" for j in wait(ids))
    for j in wait(ids):
        if j["Name"].startswith(("test_", "legacy.")):
            assert j["Done"] in (20111, 1200)
        else:
            data = subprocess.check_output(["docker", "compose", "exec", "-T", "extractarr",
                                            "find", j["Dest"], "-type", "f", "-exec", "cat", "{}", ";"])
            assert data == Path("sandbox/sample.txt").read_bytes()
