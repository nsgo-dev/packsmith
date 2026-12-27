# /// script
# requires-python = ">=3.11"
# dependencies = ["pillow==12.*"]
# ///
"""Writes the picture of each catalog addon to internal/catalog/icons/<id>.png, and what the app needs to know of them to icons.json. It takes the one the addon's .toc names, if the archive holds it, otherwise the GitHub picture the catalog gives, otherwise that of the addon it needs. Run it from the root of the repository after genindex: uv run cmd/genicons/genicons.py [id ...]"""

import io
import json
import math
import re
import shutil
import struct
import sys
import urllib.request
import zipfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from PIL import Image, ImageStat

OUT = Path("internal/catalog/icons")
SIZE = 128  # The largest tile is 64 points.
DARK = (38, 41, 48, 255)
HEADERS = {"User-Agent": "packsmith"}


def get(url):
    with urllib.request.urlopen(urllib.request.Request(url, headers=HEADERS), timeout=60) as res:
        return res.read()


def picture_in(archive, folder):
    """Returns the bytes of the picture the main folder's .toc files name, or None. A path without an extension means .blp or .tga."""
    names = {n.lower().replace("\\", "/"): n for n in archive.namelist()}
    for toc in sorted(n for n in names if re.fullmatch(r"(?:interface/addons/)?" + re.escape(folder.lower()) + r"/[^/]+\.toc", n)):
        text = archive.read(names[toc]).decode("utf-8", "replace")
        for line in text.splitlines():
            key, _, value = line.lstrip("#").partition(":")
            if key.strip().lower() != "icontexture":
                continue
            _, own, path = re.sub(r"[\\/]+", "/", value.strip().lower()).partition("interface/addons/")
            for ext in ("", ".blp", ".tga", ".png", ".jpg"):
                for root in ("", "interface/addons/"):
                    if own and root + path + ext in names:
                        return archive.read(names[root + path + ext])
    return None


def decode(data):
    # Pillow does not read the uncompressed kind of BLP2, encoding 3.
    if data[:4] == b"BLP2" and data[8] == 3:
        width, height, start = struct.unpack_from("<3I", data, 12)
        return Image.frombytes("RGBA", (width, height), data[start : start + width * height * 4], "raw", "BGRA")
    return Image.open(io.BytesIO(data)).convert("RGBA")


def draw(data):
    im = decode(data)
    if im.getbbox() is None or im.getchannel("A").getextrema()[1] == 0:
        raise ValueError("the picture is empty")
    im.thumbnail((SIZE, SIZE), Image.LANCZOS)
    # In the game pictures sit on dark ground, so a white one would vanish in a light window.
    light = ImageStat.Stat(im.convert("L"), im.getchannel("A").point(lambda a: 255 if a > 40 else 0)).mean[0] > 215
    dark = light and im.getchannel("A").getpixel((0, 0)) == 0
    side = round(max(im.size) * (1.25 if dark else 1))
    square = Image.new("RGBA", (side, side), DARK if dark else (0, 0, 0, 0))
    square.alpha_composite(im, ((side - im.width) // 2, (side - im.height) // 2))
    return square


def linear(v):
    v /= 255
    return v / 12.92 if v <= 0.04045 else ((v + 0.055) / 1.055) ** 2.4


def describe(path):
    """Returns the picture's size, the hue and chroma it has on average in OKLCH, vivid parts counting more, whether it fills its square, and whether it is too pale for light ground."""
    im = Image.open(path).convert("RGBA")
    small = im.resize((24, 24), Image.LANCZOS)
    a = b = alpha = lum = 0
    for r, g, bl, al in small.get_flattened_data():
        al /= 255
        r, g, bl = linear(r), linear(g), linear(bl)
        l = math.cbrt(0.4122 * r + 0.5363 * g + 0.0515 * bl)
        m = math.cbrt(0.2119 * r + 0.6807 * g + 0.1074 * bl)
        s = math.cbrt(0.0883 * r + 0.2817 * g + 0.63 * bl)
        p, q = 1.978 * l - 2.4286 * m + 0.4506 * s, 0.0259 * l + 0.7828 * m - 0.8087 * s
        c = math.hypot(p, q)
        a, b, lum, alpha = a + p * c * al, b + q * c * al, lum + (0.21 * l + 0.79 * m) * al, alpha + al
    full = alpha / 576 > 0.88
    return {"hue": round(math.degrees(math.atan2(b, a)) % 360), "chroma": round(math.sqrt(math.hypot(a, b) / alpha), 3), "px": im.width, "full": full, "pale": not full and lum / alpha > 0.8}


def make(addon, release):
    data = None
    try:
        url = release["URL"]
        if addon.get("tukui"):
            url = json.loads(get(url))["url"]
        data = picture_in(zipfile.ZipFile(io.BytesIO(get(url))), addon["folders"][0])
        where = "archive"
        if data is None and addon.get("icon"):
            data, where = get(addon["icon"]), "github"
        if data is None:
            return addon["id"], "none"
        draw(data).save(OUT / (addon["id"] + ".png"), optimize=True)
        return addon["id"], where
    except Exception as err:
        return addon["id"], f"error: {err}"


def main():
    addons = json.loads(Path("internal/catalog/catalog.json").read_text())["addons"]
    releases = json.loads(Path("internal/setup/releases/forever.json").read_text())
    if only := set(sys.argv[1:]):
        addons = [a for a in addons if a["id"] in only]
    OUT.mkdir(exist_ok=True)
    with ThreadPoolExecutor(10) as pool:
        results = list(pool.map(lambda a: make(a, releases[a["id"]]["Release"]), addons))
    # A module without a picture shows that of the addon it belongs to.
    for n, (addon, (_, where)) in enumerate(zip(addons, results)):
        main_picture = OUT / (addon.get("requires", [""])[0] + ".png")
        if where == "none" and main_picture.is_file():
            shutil.copyfile(main_picture, OUT / (addon["id"] + ".png"))
            results[n] = addon["id"], "main addon"
    for where in sorted({w for _, w in results}):
        ids = [i for i, w in results if w == where]
        print(len(ids), where, *ids)
    rows = [f'"{f.stem}": {json.dumps(describe(f))}' for f in sorted(OUT.glob("*.png"))]
    OUT.with_suffix(".json").write_text("{\n  " + ",\n  ".join(rows) + "\n}\n")
    if any(w.startswith("error") for _, w in results):
        sys.exit(1)


if __name__ == "__main__":
    main()
