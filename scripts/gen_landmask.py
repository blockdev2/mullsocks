"""Rasterise Natural Earth land polygons into the globe's embedded land mask.

Usage:  python -I scripts/gen_landmask.py ne_50m_land.geojson internal/globe/land.bin.gz

Source: Natural Earth 1:50m land (public domain), from
https://github.com/nvkelso/natural-earth-vector/blob/master/geojson/ne_50m_land.geojson

Output: gzip of a 1440x720 bit grid (0.25 degree cells, row 0 = 90N,
column 0 = 180W), 1 = land, packed MSB-first, row-major.
"""
import gzip
import json
import sys

from PIL import Image, ImageDraw

W, H = 1440, 720
SCALE = W / 360.0


def ring(coords):
    return [((lon + 180.0) * SCALE, (90.0 - lat) * SCALE) for lon, lat in coords]


def main(src, dst):
    with open(src, encoding="utf-8") as f:
        data = json.load(f)
    img = Image.new("1", (W, H), 0)
    draw = ImageDraw.Draw(img)
    polys = 0
    for feat in data["features"]:
        g = feat["geometry"]
        shapes = [g["coordinates"]] if g["type"] == "Polygon" else g["coordinates"]
        for poly in shapes:
            draw.polygon(ring(poly[0]), fill=1)
            for hole in poly[1:]:
                draw.polygon(ring(hole), fill=0)
            polys += 1
    raw = img.tobytes()  # mode "1": packed MSB-first, rows padded to bytes (1440 % 8 == 0)
    assert len(raw) == W * H // 8
    with gzip.open(dst, "wb", compresslevel=9) as f:
        f.write(raw)
    land = sum(bin(b).count("1") for b in raw) / (W * H)
    print(f"{polys} polygons, land fraction {land:.3f}, wrote {dst}")


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
