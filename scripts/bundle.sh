#!/bin/sh
# Run from the repository root after building a Linux binary.
set -eu
binary=${1:-./folio-live}
out=${2:-folio-live-linux-amd64.tar.gz}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
target=$work/folio-live
mkdir -p "$target/docs/guide" "$target/docs/performance" "$target/reader"
install -m755 "$binary" "$target/folio-live"
cp README.md folio-live.service "$target/"
cp reader/README.md reader/NOTICE.txt "$target/reader/"
cp -R skills "$target/"
cp examples/reading.md skills/html-report/assets/example.html "$target/docs/guide/"
for mode in log compare; do
 python3 skills/html-report/scripts/performance.py skills/html-report/assets/experiment.json "$mode" "$target/docs/performance/$mode.html"
done
cat > "$target/start.sh" <<'START'
#!/bin/sh
set -eu
cd "$(dirname "$0")"
exec ./folio-live -root "${HTML_DOCS_ROOT:-$PWD/docs}" -listen "${FOLIO_LISTEN:-127.0.0.1:8080}" "$@"
START
chmod +x "$target/start.sh"
COPYFILE_DISABLE=1 tar --exclude=.DS_Store --exclude=__pycache__ --exclude='*.pyc' -C "$work" -czf "$out" folio-live
