import json
import pathlib
import sys
request = json.load(sys.stdin)
link = request["inputs"]["scm.pull_request"]
# A real provider fetches the description from the forge, and exits non-zero
# when it cannot. An empty file means the request has none.
(pathlib.Path(request["output_dir"]) / "description.md").write_text(
    f"Description of {link}\n", encoding="utf-8")
