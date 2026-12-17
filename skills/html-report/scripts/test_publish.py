import hashlib
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


class PublishTest(unittest.TestCase):
    def test_local_commits(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp) / 'library'
            root.mkdir()
            source = Path(temp) / 'input.md'
            def git(*args):
                return subprocess.check_output(['git', '-C', root, *args], text=True).strip()
            git('init','-q')
            git('config','user.name','Test')
            git('config','user.email','test@example.org')
            git('config','folio.autocommit','true')
            (root/'keep').write_text('unrelated')
            git('add','keep')
            cmd = [sys.executable, Path(__file__).with_name('publish.py'),source,
                   'demo','example','--root',root,'--message','sample']
            source.write_text('# A')
            subprocess.run(cmd,check=True)
            subprocess.run(cmd,check=True)
            self.assertEqual(git('rev-list','--count','HEAD'),'1')
            self.assertEqual(git('diff','--cached','--name-only'),'keep')
            target=root/'demo/example/index.md'
            def update(text):
                source.write_text(text)
                return subprocess.run(cmd+['--expect',hashlib.sha256(target.read_bytes()).hexdigest()],capture_output=True)
            self.assertEqual(update('# B').returncode,0)
            self.assertEqual(git('show','HEAD:demo/example/index.md'),'# B')
            target.write_text('# manual')
            self.assertNotEqual(update('# C').returncode,0)
            self.assertEqual(target.read_text(),'# manual')
            self.assertEqual(git('diff','--cached','--name-only'),'keep')


if __name__ == '__main__':
    unittest.main()
