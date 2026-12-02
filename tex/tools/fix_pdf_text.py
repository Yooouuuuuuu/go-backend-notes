#!/usr/bin/env python3
"""修正 PDF 裡「複製出來的文字」。

問題：Noto CJK 字型裡，ASCII 的 - 和 | 與另外幾個 Unicode 字元共用同一個字形。
XeLaTeX 產生 PDF 時，會把這個字形記成 U+2011（NON-BREAKING HYPHEN）和 U+FFE8，
所以從 PDF 複製路徑或指令時，貼出來的不是鍵盤上的 - 和 |，貼到終端機會出錯。

做法：改寫每個字型的 ToUnicode 對照表，把這幾個字元換回 ASCII。只改對照表，不改版面。

用法：python3 fix_pdf_text.py 輸入.pdf 輸出.pdf
需要：pip install pikepdf
"""
import re
import sys

import pikepdf

# 字形被記成左邊的字元時，改成右邊的字元
REMAP = {
    0x2010: 0x002D,  # HYPHEN -> -
    0x2011: 0x002D,  # NON-BREAKING HYPHEN -> -
    0xFFE8: 0x007C,  # HALFWIDTH FORMS LIGHT VERTICAL -> |
    0x22EF: 0x2026,  # MIDLINE HORIZONTAL ELLIPSIS -> …
}

BFCHAR = re.compile(rb"<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>")
BFRANGE = re.compile(rb"<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>")


def utf16be_hex(codepoints):
    text = "".join(chr(c) for c in codepoints)
    return text.encode("utf-16-be").hex().upper()


def decode_dst(hexstr):
    return [ord(ch) for ch in bytes.fromhex(hexstr.decode()).decode("utf-16-be")]


def fix_cmap(data):
    """回傳 (新的 CMap, 改了幾個對應)。沒有需要改的就回傳 (None, 0)。"""
    mapping = {}  # cid -> list of code points
    width = 4
    for block in re.findall(rb"beginbfchar(.*?)endbfchar", data, re.S):
        for src, dst in BFCHAR.findall(block):
            width = len(src)
            mapping[int(src, 16)] = decode_dst(dst)
    for block in re.findall(rb"beginbfrange(.*?)endbfrange", data, re.S):
        for lo, hi, dst in BFRANGE.findall(block):
            width = len(lo)
            base = decode_dst(dst)
            for i, cid in enumerate(range(int(lo, 16), int(hi, 16) + 1)):
                mapping[cid] = base[:-1] + [base[-1] + i]

    changed = 0
    for cid, cps in mapping.items():
        new = [REMAP.get(c, c) for c in cps]
        if new != cps:
            mapping[cid] = new
            changed += 1
    if not changed:
        return None, 0

    # 保留原本的檔頭與檔尾，中間全部改寫成 bfchar
    head = data[: data.index(b"endcodespacerange") + len(b"endcodespacerange")]
    tail = data[data.rindex(b"endcmap"):]
    items = sorted(mapping.items())
    body = []
    for i in range(0, len(items), 100):
        chunk = items[i : i + 100]
        body.append(b"%d beginbfchar" % len(chunk))
        for cid, cps in chunk:
            body.append(("<%0*X> <%s>" % (width, cid, utf16be_hex(cps))).encode())
        body.append(b"endbfchar")
    return head + b"\n" + b"\n".join(body) + b"\n" + tail, changed


def main(src, dst):
    pdf = pikepdf.open(src)
    seen = set()
    total = 0
    for obj in pdf.objects:
        if not isinstance(obj, pikepdf.Dictionary) or "/ToUnicode" not in obj:
            continue
        stream = obj["/ToUnicode"]
        if stream.objgen in seen:
            continue
        seen.add(stream.objgen)
        new, changed = fix_cmap(stream.read_bytes())
        if new is not None:
            stream.write(new)
            total += changed
    pdf.save(dst)
    print(f"{dst}: 修正了 {total} 個字元對應")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(sys.argv[1], sys.argv[2])
