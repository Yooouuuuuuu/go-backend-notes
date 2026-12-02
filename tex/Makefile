# 產生 PDF：在這個資料夾執行 make，結果會放到專案根目錄的 go-backend-notes.pdf。
#
# 需要：XeLaTeX、latexmk、Noto CJK 字型（Serif、Sans、Sans Mono 的 TC 版本）。
# 第二步的 fix_pdf_text.py 需要 pikepdf（pip install pikepdf）。
# 沒有 pikepdf 時會直接複製未修正的 PDF：版面一樣，只是複製 - 和 | 時可能變成別的字元。
#
# 第一步的 keep_rows.py 會改寫 chapters 裡的表格：在列的結尾加上 *，讓表格跨頁時前後至少各留兩列。
# 它只動這個記號，重複執行的結果相同。

PDF = ../go-backend-notes.pdf

all:
	python3 tools/keep_rows.py chapters/*.tex
	latexmk -xelatex -interaction=nonstopmode -halt-on-error -output-directory=build main.tex
	python3 tools/fix_pdf_text.py build/main.pdf $(PDF) || cp build/main.pdf $(PDF)

# 檢查程式碼區塊的寬度（一行最多 88 個半形字元）和行數
check:
	python3 tools/check_code.py chapters/*.tex

clean:
	rm -rf build

.PHONY: all check clean
