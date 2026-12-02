#!/usr/bin/env python3
"""檢查程式碼區塊：每行不超過 88 個半形字元（中文字算 2 個）、不含 tab、行數不要太多。"""
import sys, re, unicodedata
def width(s):
    return sum(2 if unicodedata.east_asian_width(c) in 'WF' else 1 for c in s)
bad = 0
for p in sys.argv[1:]:
    env = None; n = 0
    for i, line in enumerate(open(p, encoding='utf-8'), 1):
        line = line.rstrip('\n')
        m = re.match(r'\\begin\{(codego|codesh|codeout)\}', line)
        if m: env = m.group(1); n = 0; start = i; continue
        if env and line.startswith('\\end{' + env + '}'):
            if n > 22: print(f'{p}:{start}: {n} lines'); bad += 1
            env = None; continue
        if env:
            n += 1
            if '\t' in line: print(f'{p}:{i}: tab'); bad += 1
            w = width(line)
            if w > 88: print(f'{p}:{i}: width {w}: {line.strip()[:50]}'); bad += 1
sys.exit(1 if bad else 0)
