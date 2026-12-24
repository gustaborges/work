import pathlib
import subprocess
import json
import sys
# Work starts the reviewer in the review's folder with the terminal. Nothing
# arrives on stdin as JSON; arguments after `--` are in sys.argv.
status = json.loads(subprocess.run(["work", "status", "--json"],
    check=True, capture_output=True, text=True).stdout)
print(f"Reviewing {status['links']['scm.pull_request']} into {status['base_branch']}")
print(f"Code: {status['location']}")
description = pathlib.Path("context/description/description.md")
if description.exists():
    print(description.read_text(encoding="utf-8"))
try:
    input("Press Enter to close. ")
except (EOFError, KeyboardInterrupt):
    sys.exit(0)
