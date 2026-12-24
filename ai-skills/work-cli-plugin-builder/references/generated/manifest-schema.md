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
    "key",
    "manual",
    "name",
    "on",
    "pattern",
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
        "key",
        "manual",
        "on",
        "pattern"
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
        "manual",
        "on",
        "runtime"
      ],
      "Forbidden": [
        "accepts",
        "describe",
        "description",
        "discover",
        "display_name",
        "key",
        "pattern"
      ],
      "AnyOf": [
        [
          "manual",
          "on"
        ]
      ]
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
        "on",
        "pattern"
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
        "key",
        "manual",
        "on",
        "pattern"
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
        "key",
        "manual",
        "on"
      ],
      "AnyOf": []
    }
  }
}
```
