import unittest
from check_docker_digest import verify


class DockerDigestTests(unittest.TestCase):
    def setUp(self):
        self.digest = "sha256:" + "a" * 64
        self.dockerfile = f"FROM docker.io/library/golang:1.27.5@{self.digest} AS build\\n"
        self.inspect = f"Name: docker.io/library/golang:1.27.5\\nDigest: {self.digest}\\n"

    def test_match(self):
        verify(self.dockerfile, self.inspect)

    def test_mismatch(self):
        with self.assertRaisesRegex(ValueError, "digest mismatch"):
            verify(self.dockerfile, self.inspect.replace("a" * 64, "b" * 64))

    def test_missing_registry_digest(self):
        with self.assertRaisesRegex(ValueError, "exactly one"):
            verify(self.dockerfile, "no digest")

    def test_unpinned_builder(self):
        with self.assertRaisesRegex(ValueError, "exactly one"):
            verify("FROM golang:1.27.5 AS build\\n", self.inspect)


if __name__ == "__main__":
    unittest.main()
