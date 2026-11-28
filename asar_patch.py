"""Rewrite an ASAR header: register unpacked files and/or drop entries.

File offsets in an ASAR are relative to the end of the header, so the data section is
copied through untouched and only the header changes size.

usage: asar_patch.py <in.asar> <out.asar>
           [--add-unpacked <archive-path> <file-on-disk>]... [--remove <archive-path>]...
"""
import argparse
import json
import os
import shutil
import struct


def read_header(f):
    # Chromium Pickle: [u32 4][u32 header_size][u32 payload_size][u32 json_len][json, 4-aligned]
    _, header_size = struct.unpack("<II", f.read(8))
    _, json_len = struct.unpack("<II", f.read(8))
    header = json.loads(f.read(json_len).decode("utf-8"))
    return header, 8 + header_size


def write_header(f, header):
    blob = json.dumps(header, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    padded = len(blob) + (-len(blob) % 4)
    f.write(struct.pack("<IIII", 4, padded + 8, padded + 4, len(blob)))
    f.write(blob.ljust(padded, b"\0"))


def parent_of(header, path, create):
    node = header
    parts = path.split("/")
    for part in parts[:-1]:
        files = node["files"]
        if part not in files:
            if not create:
                return None, parts[-1]
            files[part] = {"files": {}}
        node = files[part]
    return node, parts[-1]


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("source")
    parser.add_argument("target")
    parser.add_argument("--add-unpacked", nargs=2, action="append", default=[], metavar=("PATH", "FILE"))
    parser.add_argument("--remove", action="append", default=[], metavar="PATH")
    args = parser.parse_args()

    with open(args.source, "rb") as src:
        header, data_start = read_header(src)

        for path in args.remove:
            parent, name = parent_of(header, path, create=False)
            if parent is not None:
                parent["files"].pop(name, None)

        for path, on_disk in args.add_unpacked:
            parent, name = parent_of(header, path, create=True)
            entry = {"size": os.path.getsize(on_disk), "unpacked": True}
            if os.access(on_disk, os.X_OK):
                entry["executable"] = True
            parent["files"][name] = entry

        src.seek(data_start)
        with open(args.target, "wb") as dst:
            write_header(dst, header)
            shutil.copyfileobj(src, dst)


if __name__ == "__main__":
    main()
