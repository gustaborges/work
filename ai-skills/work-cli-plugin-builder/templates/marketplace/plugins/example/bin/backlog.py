import json
import sys

# One request object in, one response object out. Never print credentials.
request = json.load(sys.stdin)

# Replace with your tracker. Items keep the provider's own order.
ITEMS = [{"id": str(n), "title": f"Example item {n}", "url": f"https://example.test/items/{n}"} for n in range(1, 4)]

if request["operation"] == "discover":
    print(json.dumps({"status": "applicable", "views": [{"id": "open", "title": "Open items", "config": {}, "remote_search": False}]}))
else:
    start = int(request.get("cursor") or 0)
    end = start + request["limit"]
    response = {"status": "ok", "items": ITEMS[start:end]}
    if end < len(ITEMS):
        response["next_cursor"] = str(end)
    print(json.dumps(response))
