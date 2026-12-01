"""Embed assets/mullsocks.ico in the Go build as a Windows resource.

Usage:  python -I scripts/gen_icon_syso.py assets/mullsocks.ico rsrc_windows_amd64.syso

Writes a COFF object with one .rsrc section (RT_ICON images + RT_GROUP_ICON 1);
the Go linker picks up any *.syso in the package and Explorer shows the icon.
"""
import struct
import sys

RT_ICON, RT_GROUP_ICON, LANG = 3, 14, 0x0409


def read_ico(path):
    b = open(path, "rb").read()
    _, kind, n = struct.unpack_from("<HHH", b, 0)
    assert kind == 1, "not an .ico"
    imgs = []
    for i in range(n):
        w, h, colors, res, planes, bpp, size, off = struct.unpack_from("<BBBBHHII", b, 6 + 16 * i)
        imgs.append(((w, h, colors, res, planes, bpp, size), b[off:off + size]))
    return imgs


def build(imgs):
    # resource tree: root → type → id → language → data entry
    types = {RT_ICON: [(i + 1, data) for i, (_, data) in enumerate(imgs)]}
    group = struct.pack("<HHH", 0, 1, len(imgs)) + b"".join(
        struct.pack("<BBBBHHIH", *hdr, i + 1) for i, (hdr, _) in enumerate(imgs))
    types[RT_GROUP_ICON] = [(1, group)]

    def dir_hdr(n):
        return struct.pack("<IIHHHH", 0, 0, 0, 0, 0, n)

    # layout: root dir, type dirs, name dirs (lang), data entries, raw data
    tids = sorted(types)
    root_size = 16 + 8 * len(tids)
    type_off, off = {}, root_size
    for t in tids:
        type_off[t] = off
        off += 16 + 8 * len(types[t])
    lang_off = {}
    for t in tids:
        for rid, _ in types[t]:
            lang_off[(t, rid)] = off
            off += 16 + 8
    entry_off = {}
    for t in tids:
        for rid, _ in types[t]:
            entry_off[(t, rid)] = off
            off += 16
    data_off = {}
    for t in tids:
        for rid, data in types[t]:
            off = (off + 7) & ~7
            data_off[(t, rid)] = off
            off += len(data)
    sec = bytearray(off)
    relocs = []
    sec[0:root_size] = dir_hdr(len(tids)) + b"".join(
        struct.pack("<II", t, 0x80000000 | type_off[t]) for t in tids)
    for t in tids:
        o = type_off[t]
        blob = dir_hdr(len(types[t])) + b"".join(
            struct.pack("<II", rid, 0x80000000 | lang_off[(t, rid)]) for rid, _ in types[t])
        sec[o:o + len(blob)] = blob
        for rid, data in types[t]:
            lo = lang_off[(t, rid)]
            sec[lo:lo + 24] = dir_hdr(1) + struct.pack("<II", LANG, entry_off[(t, rid)])
            eo = entry_off[(t, rid)]
            sec[eo:eo + 16] = struct.pack("<IIII", data_off[(t, rid)], len(data), 0, 0)
            relocs.append(eo)  # OffsetToData is an RVA: the linker adds the section's address
            do = data_off[(t, rid)]
            sec[do:do + len(data)] = data
    return bytes(sec), relocs


def coff(sec, relocs):
    raw_ptr = 20 + 40
    rel_ptr = raw_ptr + len(sec)
    sym_ptr = rel_ptr + 10 * len(relocs)
    out = struct.pack("<HHIIIHH", 0x8664, 1, 0, sym_ptr, 1, 0, 0)
    out += struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(sec), raw_ptr, rel_ptr, 0,
                       len(relocs), 0, 0x40000040)
    out += sec
    out += b"".join(struct.pack("<IIH", r, 0, 3) for r in relocs)  # IMAGE_REL_AMD64_ADDR32NB
    out += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    out += struct.pack("<I", 4)  # empty string table
    return out


if __name__ == "__main__":
    sec, relocs = build(read_ico(sys.argv[1]))
    open(sys.argv[2], "wb").write(coff(sec, relocs))
    print(f"wrote {sys.argv[2]}: {len(sec)} bytes of resources, {len(relocs)} entries")
