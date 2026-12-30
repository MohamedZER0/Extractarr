"""Generate disposable input files in an empty Compose sandbox."""
import os
from pathlib import Path
import zipfile

root = Path("sandbox")
root.mkdir(exist_ok=True)
with zipfile.ZipFile(root/"Studio Sessions.zip","x",zipfile.ZIP_STORED,allowZip64=True) as z:
    with z.open("session.dat","w",force_zip64=True) as f:
        for _ in range(512):
            f.write(bytes(1024*1024))
os.chmod(root/"Studio Sessions.zip",0o644)
