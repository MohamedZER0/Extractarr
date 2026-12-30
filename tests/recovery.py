"""Run after fixtures.py, before manual.spec.ts, with disposable mounts."""
from formats import api, wait
import os
import subprocess
import time
from pathlib import Path
from urllib.error import HTTPError

name = "Studio Sessions.zip"
source = Path("sandbox") / name
for operation in ("cancel", "restart"):
    api("login", Password=os.environ["ADMIN_PASSWORD"])
    key = api("add", Name=name, Path="/games")
    for _ in range(500):
        job = next(j for j in api("jobs") if j["ID"] == key)
        if job["State"] == "Extracting" and job["Done"] > 0:
            break
        time.sleep(.01)
    else:
        raise AssertionError(job)
    if operation == "cancel":
        api("control", ID=key, Name="cancel")
        assert wait([key])[0]["State"] == "Cancelled"
    else:
        subprocess.run(["docker","compose","restart","extractarr"],check=True)
        subprocess.run(["docker","compose","up","--no-build","-d","--wait"],check=True)
        try:
            api("jobs")
        except HTTPError as e:
            assert e.code == 401
        else:
            raise AssertionError("session survived restart")
        api("login", Password=os.environ["ADMIN_PASSWORD"])
        assert wait([key])[0]["State"] == "Interrupted"
    assert source.exists() and not (source.parent / source.stem).exists()
    print(operation, "passed")
