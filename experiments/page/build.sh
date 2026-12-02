#!/bin/sh
# Builds the economy page from economy.html, common.css and common.js here,
# with the experiments' results in experiments/data, into one HTML file
# (default _site/index.html, which GitHub Pages publishes). To rerun an
# experiment first (see package experiments):
#
#   go generate -run corridor ./experiments    # one
#   go generate ./experiments                  # all of them
#
#   sh experiments/page/build.sh [OUT]
set -e
data=experiments/data
src=experiments/page
out=${1:-_site/index.html}
mkdir -p "$(dirname "$out")"
tmp=$(mktemp -d)
python3 "$src/prep.py" "$data" "$tmp/explainer-data.json"
python3 - "$src" "$tmp/explainer-data.json" "$out" <<'PY'
import sys
src, data_path, out = sys.argv[1:]
style = open(f"{src}/common.css", encoding="utf-8").read()
common = open(f"{src}/common.js", encoding="utf-8").read()
data = open(data_path, encoding="utf-8").read().replace("</", "<\\/")
page = open(f"{src}/economy.html", encoding="utf-8").read()
page = page.replace("__STYLE__", style).replace("__COMMON__", common).replace("__DATA__", data)
html = ('<!doctype html>\n<html lang="en">\n<head>\n<meta charset="utf-8">\n'
        '<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">\n'
        + page.replace('<div class="page">', '</head>\n<body>\n<div class="page">', 1)
        + "\n</body>\n</html>\n")
open(out, "w", encoding="utf-8").write(html)
PY
rm -r "$tmp"
echo "wrote $out from $data"
