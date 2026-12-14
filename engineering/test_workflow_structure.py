"""Guard against accidental duplicated workflow jobs or truncated edits."""
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parent.parent


class WorkflowStructureTests(unittest.TestCase):
    def test_task_workflow_has_one_definition_per_job(self):
        source = (ROOT / ".github/workflows/task.yml").read_text(encoding="utf-8")
        for job in ("task", "docker", "repository-security"):
            with self.subTest(job=job):
                self.assertEqual(source.count("\n  " + job + ":\n"), 1)

    def test_docker_digest_gate_is_present_once(self):
        source = (ROOT / ".github/workflows/task.yml").read_text(encoding="utf-8")
        self.assertEqual(source.count("python3 engineering/check_docker_digest.py Dockerfile"), 1)
        self.assertEqual(source.count("task docker:resolve"), 1)

    def test_workflow_has_no_unindented_shell_fragments(self):
        source = (ROOT / ".github/workflows/task.yml").read_text(encoding="utf-8")
        self.assertNotIn('\n "$RUNNER_TEMP/docker-base.txt"', source)


if __name__ == "__main__":
    unittest.main()
