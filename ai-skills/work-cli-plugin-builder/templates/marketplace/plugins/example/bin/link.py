import json
import sys
# The protocol uses pipes. Work handles terminal cancellation itself.
request = json.load(sys.stdin)
# No discovery result yet; replace with a nonempty string value when found.
print("{}")
