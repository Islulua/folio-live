"""Atomic HTML publication for cooperating agents on Linux/macOS."""
import argparse
import fcntl
import hashlib
import os
import re
import tempfile
from pathlib import Path

def digest(data):
    return hashlib.sha256(data).hexdigest()

def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument('source', type=Path)
    cli.add_argument('project')
    cli.add_argument('slug')
    cli.add_argument('--root', type=Path, default=os.getenv('HTML_DOCS_ROOT') or '~/html-docs')
    cli.add_argument('--expect', help='SHA-256 of existing index.html before editing')
    args = cli.parse_args()
    data = args.source.read_bytes()
    text = data.decode('utf-8')
    if not all(re.search(pattern,text,re.I) for pattern in
               (r'<title\b[^>]*>\s*[^<\s]',r'<h1\b',r'</html>\s*$')):
        cli.error('Expected a complete UTF-8 HTML report with title and h1')
    folder = args.root.expanduser().resolve()
    for part in (args.project, args.slug):
        if not re.fullmatch('[a-z0-9]+(-[a-z0-9]+)*', part):
            cli.error('Use lowercase letters, digits and internal hyphens')
        folder /= part
        if folder.is_symlink():
            cli.error('Symlink directory refused')
    folder.mkdir(parents=True, exist_ok=True)
    target = folder / 'index.html'
    with (folder / '.publish.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if target.is_symlink():
            cli.error('Symlink target refused')
        old = digest(target.read_bytes()) if target.exists() else None
        new = digest(data)
        if old == new:
            print('Unchanged', target, new)
            return
        if old != args.expect:
            cli.error('Version conflict. Read existing report and merge changes first.')
        tmp = None
        try:
            with tempfile.NamedTemporaryFile(dir=folder,prefix='.publish-',delete=False) as f:
                tmp = Path(f.name)
                f.write(data)
                f.flush()
                os.fsync(f.fileno())
            os.replace(tmp, target)
        finally:
            if tmp and tmp.exists():
                tmp.unlink()
        print('Published',target,new)

if __name__ == '__main__':
    main()
