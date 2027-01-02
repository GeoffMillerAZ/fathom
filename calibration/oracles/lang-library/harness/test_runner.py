"""Use real local processes to check bounded output, cancellation and teardown."""

import os
import sys
import tempfile
import time
import unittest
import unittest.mock
from pathlib import Path

from runner import Stopped, execute, isolated_environment


@unittest.skipUnless(os.name == "posix", "POSIX process-group runner")
class RunnerTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.env = isolated_environment(self.root)

    def go(self, body, timeout=8, stopping=lambda: False):
        return execute(
            [sys.executable, "-I", "-B", "-c", body], self.root, self.env, timeout, stopping
        )

    def test_clean_environment_and_captured_status(self):
        with unittest.mock.patch.dict(
            os.environ, {"EXAMPLE_SECRET": "test", "GIT_DIR": "wrong", "HTTPS_PROXY": "wrong"}
        ):
            env = isolated_environment(self.root)
        self.assertTrue({"EXAMPLE_SECRET", "GIT_DIR", "HTTPS_PROXY"}.isdisjoint(env))
        self.assertEqual(Path(env["HOME"]), self.root / "home")
        rc = self.go('import sys;print("out");print("err",file=sys.stderr);sys.exit(2)')
        self.assertEqual((rc.returncode, rc.stdout, rc.stderr), (2, b"out\n", b"err\n"))

    def test_output_is_bounded_even_on_nonzero_exit(self):
        with self.assertRaisesRegex(Stopped, "output limit"):
            self.go('import os;os.write(1,b"x"*99000);raise SystemExit(1)')
        with self.assertRaisesRegex(Stopped, "output limit"):
            self.go('import os;os.write(2,b"x"*99000)')

    def test_cancel_before_start(self):
        with self.assertRaisesRegex(Stopped, "cancel"):
            self.go('open("unexpected","w").close()', stopping=lambda: True)
        self.assertFalse((self.root / "unexpected").exists())

    def test_cancel_owns_the_process_group(self):
        marker = self.root / "ready"
        with self.assertRaisesRegex(Stopped, "cancel"):
            self.go(
                """import time,os,subprocess,sys
child=subprocess.Popen([sys.executable,'-I','-B','-c','import time;time.sleep(1.4);open("late","w").close()'])
open("ready","w").write(str(os.getpgrp()))
time.sleep(10)""",
                stopping=marker.exists,
            )
        self.assertTrue(marker.exists())
        time.sleep(1.55)
        self.assertFalse((self.root / "late").exists())

    def test_leader_exit_does_not_leave_a_writer(self):
        with self.assertRaisesRegex(Stopped, "descendant|timeout"):
            self.go(
                """import sys,subprocess
subprocess.Popen([sys.executable,'-I','-B','-c','import time;time.sleep(2);open("late","w").close()'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)""",
                timeout=1,
            )
        time.sleep(2.1)
        self.assertFalse((self.root / "late").exists())

    def test_timeout(self):
        with self.assertRaisesRegex(Stopped, "timeout"):
            self.go("import time;time.sleep(3)", timeout=0.25)

    def test_transient_process_group_permission_error_preserves_uncertainty(self):
        from runner import alive

        with unittest.mock.patch(
            "runner.os.killpg", side_effect=[PermissionError(), ProcessLookupError()]
        ):
            self.assertTrue(alive(111))
            self.assertFalse(alive(111))

    def test_registration_precedes_execution(self):
        import runner

        def register(handle):
            self.assertEqual(runner.status(handle), "active")
            self.assertFalse((self.root / "executed").exists())
            raise ValueError("no journal")

        with self.assertRaisesRegex(ValueError, "no journal"):
            execute(
                [sys.executable, "-I", "-B", "-c", 'open("executed","w").close()'],
                self.root,
                self.env,
                4,
                lambda: False,
                register=register,
            )
        self.assertFalse((self.root / "executed").exists())

    def test_term_reaps_a_running_worker_before_returning(self):
        import runner

        handles = []
        with self.assertRaisesRegex(Stopped, "termination"):
            execute(
                [
                    sys.executable,
                    "-I",
                    "-B",
                    "-c",
                    f"import os,signal,time;assert os.getppid()=={os.getpid()};os.kill({os.getpid()},signal.SIGTERM);time.sleep(8)",
                ],
                self.root,
                self.env,
                5,
                lambda: False,
                register=handles.append,
            )
        self.assertEqual(len(handles), 1)
        self.assertEqual(runner.status(handles[0]), "exited")


class ModeTest(unittest.TestCase):
    def test_private_receipt_mask_does_not_change_worker_file_modes(self):
        import os
        import sys
        import tempfile
        from pathlib import Path

        import runner

        with tempfile.TemporaryDirectory() as temp:
            p = Path(temp).resolve()
            previous = os.umask(0o077)
            try:
                result = runner.execute(
                    [sys.executable, "-IBS", "-c", "open('fixture','wb').close()"],
                    p,
                    runner.isolated_environment(p),
                    5,
                    lambda: False,
                )
            finally:
                os.umask(previous)
            self.assertEqual(result.returncode, 0)
            self.assertEqual((p / "fixture").stat().st_mode & 0o777, 0o644)
            self.assertEqual(p.stat().st_mode & 0o077, 0)
