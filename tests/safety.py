"""Run in a disposable sandbox against a fresh Compose server."""
from formats import api, wait
import os
from pathlib import Path
import zipfile
from urllib.error import HTTPError

root = Path("sandbox")
api("login", Password=os.environ["ADMIN_PASSWORD"])
for path in ("/config", "/games/..", "/etc"):
    try:
        api("files", Path=path)
    except HTTPError as e:
        assert e.code == 400
    else:
        raise AssertionError(path)

for name, entry, expected in [
    ("photos.zip", "sunrise.txt", "Completed"),
    ("collision.zip", "sunrise.txt", "Failed"),
    ("unsafe.zip", "../outside.txt", "Failed"),
]:
    with zipfile.ZipFile(root/name, "x") as z:
        z.writestr(entry, name)
    os.chmod(root/name, 0o644)
    key = api("add", Path="/games", Name=name, Here=True)
    result = wait([key])[0]
    assert result["State"] == expected, result
    assert (root/name).exists()
    print(name, expected)
assert not (root/"outside.txt").exists()
import subprocess
assert subprocess.check_output(["docker", "compose", "exec", "-T", "extractarr", "cat", "/games/sunrise.txt"]) == b"photos.zip"
