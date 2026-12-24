import json
import sys
# The protocol uses pipes. Work handles terminal cancellation itself.
request = json.load(sys.stdin)
answers = []
for item in request["items"]:
    if "value" not in item:
        # Discovery: append {"id", "value", "label"?, "status"?} when something
        # is found. Leaving the item out means nothing was found.
        continue
    # Description of a saved link. Replace with a real lookup, and report one
    # that fails as {"id": item["id"], "error": "..."}.
    answers.append({"id": item["id"], "label": "example",
                    "status": {"text": "open", "tone": "success"}})
print(json.dumps({"items": answers}))
