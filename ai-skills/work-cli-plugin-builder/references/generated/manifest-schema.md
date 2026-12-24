# manifest-schema

Generated from validator/protocol descriptors. Do not edit.

<!-- fixture:descriptor -->
```json
{
  "TopLevel": [
    "components",
    "conventions",
    "name",
    "version"
  ],
  "Component": [
    "accepts",
    "describe",
    "description",
    "discover",
    "display_name",
    "entrypoint",
    "inputs",
    "into",
    "key",
    "manual",
    "name",
    "on",
    "optional",
    "pattern",
    "provides",
    "requires",
    "role",
    "runtime"
  ],
  "Convention": [
    "name",
    "prefixes"
  ],
  "Roles": [
    "backlog-provider",
    "importer",
    "linker",
    "repository-locator",
    "reviewer",
    "starter"
  ],
  "Accepts": [
    "git_fetch_urls",
    "name",
    "query"
  ],
  "Events": [
    "refresh:requested",
    "start:finalized"
  ],
  "Item": [
    "capability",
    "into"
  ],
  "InputsGrammar": "^(work|meta|link):([^:]+)(:optional)?$",
  "Rules": {
    "backlog-provider": {
      "Required": [
        "entrypoint",
        "name",
        "role"
      ],
      "Allowed": [
        "description",
        "display_name",
        "runtime"
      ],
      "Forbidden": [
        "accepts",
        "describe",
        "discover",
        "inputs",
        "into",
        "key",
        "manual",
        "on",
        "optional",
        "pattern",
        "provides",
        "requires"
      ],
      "AnyOf": []
    },
    "importer": {
      "Required": [
        "entrypoint",
        "name",
        "role"
      ],
      "Allowed": [
        "inputs",
        "into",
        "manual",
        "on",
        "pattern",
        "provides",
        "runtime"
      ],
      "Forbidden": [
        "accepts",
        "describe",
        "description",
        "discover",
        "display_name",
        "key",
        "optional",
        "requires"
      ],
      "AnyOf": []
    },
    "linker": {
      "Required": [
        "entrypoint",
        "key",
        "name",
        "role"
      ],
      "Allowed": [
        "describe",
        "discover",
        "manual",
        "runtime"
      ],
      "Forbidden": [
        "accepts",
        "description",
        "display_name",
        "inputs",
        "into",
        "on",
        "optional",
        "pattern",
        "provides",
        "requires"
      ],
      "AnyOf": [
        [
          "describe",
          "discover",
          "manual"
        ]
      ]
    },
    "repository-locator": {
      "Required": [
        "accepts",
        "entrypoint",
        "name",
        "role"
      ],
      "Allowed": [
        "description",
        "display_name",
        "runtime"
      ],
      "Forbidden": [
        "describe",
        "discover",
        "inputs",
        "into",
        "key",
        "manual",
        "on",
        "optional",
        "pattern",
        "provides",
        "requires"
      ],
      "AnyOf": []
    },
    "reviewer": {
      "Required": [
        "display_name",
        "entrypoint",
        "name",
        "role"
      ],
      "Allowed": [
        "description",
        "optional",
        "requires",
        "runtime"
      ],
      "Forbidden": [
        "accepts",
        "describe",
        "discover",
        "inputs",
        "into",
        "key",
        "manual",
        "on",
        "pattern",
        "provides"
      ],
      "AnyOf": []
    },
    "starter": {
      "Required": [
        "entrypoint",
        "name",
        "role"
      ],
      "Allowed": [
        "pattern",
        "runtime"
      ],
      "Forbidden": [
        "accepts",
        "describe",
        "description",
        "discover",
        "display_name",
        "inputs",
        "into",
        "key",
        "manual",
        "on",
        "optional",
        "provides",
        "requires"
      ],
      "AnyOf": []
    }
  }
}
```
