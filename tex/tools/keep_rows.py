#!/usr/bin/env python3
"""讓表格跨頁時，前後各至少留兩列。

用法：python3 tools/keep_rows.py chapters/*.tex

表格的每一列在原始檔裡寫成一行，以「 \\\\」結尾。這個工具會把每張表
第一列和倒數第二列的結尾改成「\\\\*」，也就是「這一列的後面不可以換頁」。
四列以下的表格整張不換頁。寫完或改過表格之後執行一次；重複執行的結果相同。
"""
import re
import sys

BLOCK = re.compile(r'(\\endhead\n)(.*?)(\\bottomrule)', re.S)


def fix_body(body: str) -> str:
    lines = body.split('\n')
    rows = [i for i, ln in enumerate(lines) if ln.rstrip().endswith('\\\\') or ln.rstrip().endswith('\\\\*')]
    for i in rows:  # 先全部還原
        ln = lines[i].rstrip()
        if ln.endswith('\\\\*'):
            lines[i] = ln[:-1]
    n = len(rows)
    if n <= 1:
        return '\n'.join(lines)
    starred = rows[:-1] if n <= 4 else [rows[0], rows[-2]]
    for i in starred:
        lines[i] = lines[i].rstrip() + '*'
    return '\n'.join(lines)


def main() -> None:
    for path in sys.argv[1:]:
        with open(path, encoding='utf-8') as f:
            src = f.read()
        out = BLOCK.sub(lambda m: m.group(1) + fix_body(m.group(2)) + m.group(3), src)
        if out != src:
            with open(path, 'w', encoding='utf-8') as f:
                f.write(out)
            print(f'{path}: 已更新')


if __name__ == '__main__':
    main()
