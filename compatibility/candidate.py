"""Candidate process adapter; test doubles do not certify native execution."""
import subprocess
from pathlib import Path
from xml.etree import ElementTree as ET
from compare import compare


def execute(command, fixture, reference, output, expected_code, timeout=120):
    output = Path(output).resolve()
    fixture = Path(fixture).resolve()
    reference = Path(reference).resolve()
    result = {"matched": False, "fixture": fixture.name}
    if output in (reference, fixture):
        return dict(result, error="output must not overwrite inputs")
    try:
        output.unlink(missing_ok=True)
        run = subprocess.run(
            [*command, "--output", str(output), str(fixture)],
            timeout=timeout, check=False, capture_output=True, text=True,
        )
        result["exit_code"] = run.returncode
        result["stdout"] = run.stdout
        result["stderr"] = run.stderr
        if run.returncode != expected_code:
            return dict(result, error="unexpected exit code")
        result.update(compare(reference, output))
    except (OSError, ValueError, ET.ParseError, subprocess.TimeoutExpired) as exc:
        result["error"] = str(exc)
    return result
