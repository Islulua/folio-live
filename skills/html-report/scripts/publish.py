"""Atomic HTML publication for cooperating agents on Linux/macOS."""
import argparse
import fcntl
import hashlib
import os
import re
import tempfile
from pathlib import Path

import subprocess
import shutil


def git(root, *args, check=True):
    result = subprocess.run(['git', '-C', str(root), *args],
                            stdout=subprocess.PIPE, text=True, check=check)
    if result.returncode not in (0,1):
        raise SystemExit('Git configuration or path check failed.')
    return result.stdout.strip()


def tracked_root(root):
    if not (root / '.git').exists():
        return False
    if not shutil.which('git'):
        raise SystemExit('Install Git to check this library configuration.')
    if Path(git(root, 'rev-parse', '--show-toplevel')).resolve() != root:
        raise SystemExit('Unexpected Git root.')
    return git(root, 'config', '--local', '--bool', '--get',
               'folio.autocommit', check=False) == 'true'


def preflight(root, rel):
    git(root, 'var', 'GIT_AUTHOR_IDENT')
    git(root, 'var', 'GIT_COMMITTER_IDENT')
    if not git(root, 'symbolic-ref', '-q', 'HEAD', check=False):
        raise SystemExit('Detached HEAD; choose a branch before publishing.')
    for marker in ('MERGE_HEAD','REVERT_HEAD','CHERRY_PICK_HEAD','rebase-merge','rebase-apply'):
        if (root / git(root,'rev-parse','--git-path',marker)).exists():
            raise SystemExit('Git operation in progress.')
    if git(root, 'status', '--porcelain', '--untracked-files=all', '--', rel):
        raise SystemExit('Existing target has uncommitted edits. Review it first.')
    if git(root, 'check-ignore', '--', rel, check=False):
        raise SystemExit('Target ignored by Git.')


def commit(root, rel, scope, action, message):
    title = f'docs({scope}): {action} {message}'
    git(root, 'add', '--', rel)
    git(root, 'commit', '--only', '-m', title, '--', rel)
    print('Local commit:', git(root, 'rev-parse', '--short', 'HEAD'))


def digest(data):
    return hashlib.sha256(data).hexdigest()

def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument('source', type=Path)
    cli.add_argument('project')
    cli.add_argument('slug')
    cli.add_argument('--root', type=Path, default=os.getenv('HTML_DOCS_ROOT'))
    cli.add_argument('--expect', help='SHA-256 of existing index.html before editing')
    cli.add_argument('--message', help='Brief description without prefix')
    args = cli.parse_args()
    if args.message and (len(args.message)>72 or not args.message.isprintable()):
        cli.error('Use one short line for the message')
    data = args.source.read_bytes()
    text = data.decode('utf-8')
    md = args.source.suffix.lower() in ('.md','.markdown')
    if md and not text.strip():
        cli.error('Empty Markdown')
    if not md and not all(re.search(pattern,text,re.I) for pattern in
               (r'<title\b[^>]*>\s*[^<\s]',r'<h1\b',r'</html>\s*$')):
        cli.error('Expected a complete UTF-8 HTML report with title and h1')
    if not args.root:
        config = Path.home() / '.config/folio-live/root'
        args.root = Path(config.read_text().rstrip('\n') if config.is_file() else '~/html-docs')
    folder = args.root.expanduser().resolve()
    root = folder
    for part in (args.project, args.slug):
        if not re.fullmatch('[a-z0-9]+(-[a-z0-9]+)*', part):
            cli.error('Use lowercase letters, digits and internal hyphens')
        folder /= part
        if folder.is_symlink():
            cli.error('Symlink directory refused')
    folder.mkdir(parents=True, exist_ok=True)
    target = folder / ('index.md' if md else 'index.html')
    rel = str(target.relative_to(root))
    auto = tracked_root(root)
    # Lock the directory without leaving untracked files in the library.
    fd = os.open(root, os.O_RDONLY)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)

        if target.is_symlink():
            cli.error('Symlink target refused')
        old = digest(target.read_bytes()) if target.exists() else None
        new = digest(data)
        if old == new:
            print('Unchanged', target, new)
            return
        if old != args.expect:
            cli.error('Version conflict. Read existing report and merge changes first.')
        if auto:
            preflight(root, rel)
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
        if auto:
            commit(root, rel, args.project, 'update' if old else 'add', args.message or args.slug)
    finally:
        os.close(fd)

if __name__ == '__main__':
    main()
