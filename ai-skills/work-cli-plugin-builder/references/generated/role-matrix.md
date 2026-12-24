# role-matrix

Generated from validator/protocol descriptors. Do not edit.

<!-- fixture:descriptor -->
```json
{
  "Identity": {
    "Grammar": "^[A-Za-z0-9][A-Za-z0-9._-]*$",
    "MaxBytes": 64,
    "Reserved": "builtin",
    "Devices": [
      "aux",
      "com1",
      "com2",
      "com3",
      "com4",
      "com5",
      "com6",
      "com7",
      "com8",
      "com9",
      "con",
      "lpt1",
      "lpt2",
      "lpt3",
      "lpt4",
      "lpt5",
      "lpt6",
      "lpt7",
      "lpt8",
      "lpt9",
      "nul",
      "prn"
    ]
  },
  "Semconv": {
    "Facts": [
      "base_branch",
      "base_commit",
      "branch",
      "slug",
      "start_mode",
      "worktree_path"
    ],
    "PublicGrammar": "^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)+$",
    "LocalGrammar": "^[a-z][a-z0-9_]*(\\.[a-z][a-z0-9_]*)*$",
    "PrivatePrefix": "plugin."
  },
  "IPC": {
    "Types": {
      "BacklogDiscoverInput": [
        {
          "Name": "operation",
          "Type": "string"
        },
        {
          "Name": "repository",
          "Type": "ipc.BacklogRepository"
        },
        {
          "Name": "repository_config",
          "Type": "json.RawMessage"
        }
      ],
      "BacklogDiscoverResponse": [
        {
          "Name": "custom_remote_search,omitempty",
          "Type": "bool"
        },
        {
          "Name": "custom_views,omitempty",
          "Type": "bool"
        },
        {
          "Name": "repository_schema,omitempty",
          "Type": "json.RawMessage"
        },
        {
          "Name": "status",
          "Type": "string"
        },
        {
          "Name": "view_schema,omitempty",
          "Type": "json.RawMessage"
        },
        {
          "Name": "views,omitempty",
          "Type": "[]ipc.BacklogViewDefinition"
        }
      ],
      "BacklogItem": [
        {
          "Name": "id",
          "Type": "string"
        },
        {
          "Name": "metadata,omitempty",
          "Type": "string"
        },
        {
          "Name": "title",
          "Type": "string"
        },
        {
          "Name": "url",
          "Type": "string"
        }
      ],
      "BacklogListInput": [
        {
          "Name": "cursor",
          "Type": "*string"
        },
        {
          "Name": "limit",
          "Type": "int"
        },
        {
          "Name": "operation",
          "Type": "string"
        },
        {
          "Name": "repository",
          "Type": "ipc.BacklogRepository"
        },
        {
          "Name": "repository_config",
          "Type": "json.RawMessage"
        },
        {
          "Name": "search,omitempty",
          "Type": "string"
        },
        {
          "Name": "view",
          "Type": "string"
        },
        {
          "Name": "view_config",
          "Type": "json.RawMessage"
        }
      ],
      "BacklogListResponse": [
        {
          "Name": "items",
          "Type": "[]ipc.BacklogItem"
        },
        {
          "Name": "next_cursor,omitempty",
          "Type": "*string"
        },
        {
          "Name": "status",
          "Type": "string"
        }
      ],
      "BacklogRepository": [
        {
          "Name": "git_fetch_urls",
          "Type": "[]string"
        },
        {
          "Name": "name",
          "Type": "string"
        },
        {
          "Name": "path",
          "Type": "string"
        }
      ],
      "BacklogViewDefinition": [
        {
          "Name": "config,omitempty",
          "Type": "json.RawMessage"
        },
        {
          "Name": "id",
          "Type": "string"
        },
        {
          "Name": "remote_search",
          "Type": "bool"
        },
        {
          "Name": "title",
          "Type": "string"
        }
      ],
      "ImporterInput": [
        {
          "Name": "inputs",
          "Type": "map[string]interface {}"
        },
        {
          "Name": "output_dir",
          "Type": "string"
        }
      ],
      "LinkStatus": [
        {
          "Name": "final,omitempty",
          "Type": "bool"
        },
        {
          "Name": "text",
          "Type": "string"
        },
        {
          "Name": "tone",
          "Type": "string"
        }
      ],
      "LinkerInput": [
        {
          "Name": "items",
          "Type": "[]ipc.LinkerItem"
        }
      ],
      "LinkerItem": [
        {
          "Name": "id",
          "Type": "string"
        },
        {
          "Name": "inputs",
          "Type": "map[string]interface {}"
        },
        {
          "Name": "may_replace,omitempty",
          "Type": "bool"
        },
        {
          "Name": "value,omitempty",
          "Type": "string"
        }
      ],
      "LinkerResponse": [
        {
          "Name": "items",
          "Type": "[]ipc.LinkerResult"
        }
      ],
      "LinkerResult": [
        {
          "Name": "error,omitempty",
          "Type": "string"
        },
        {
          "Name": "id",
          "Type": "string"
        },
        {
          "Name": "label,omitempty",
          "Type": "string"
        },
        {
          "Name": "status,omitempty",
          "Type": "*work.LinkStatus"
        },
        {
          "Name": "value,omitempty",
          "Type": "string"
        }
      ],
      "LocatorInput": [
        {
          "Name": "repository",
          "Type": "ipc.RepositoryReference"
        },
        {
          "Name": "repository_roots",
          "Type": "[]string"
        }
      ],
      "LocatorResponse": [
        {
          "Name": "matches",
          "Type": "[]ipc.Match"
        }
      ],
      "Match": [
        {
          "Name": "repo_path",
          "Type": "string"
        }
      ],
      "RepositoryReference": [
        {
          "Name": "git_fetch_urls,omitempty",
          "Type": "[]string"
        },
        {
          "Name": "name,omitempty",
          "Type": "string"
        },
        {
          "Name": "path,omitempty",
          "Type": "string"
        },
        {
          "Name": "query,omitempty",
          "Type": "string"
        }
      ],
      "StarterInput": [
        {
          "Name": "arg",
          "Type": "string"
        }
      ],
      "StarterResponse": [
        {
          "Name": "base_branch,omitempty",
          "Type": "string"
        },
        {
          "Name": "links,omitempty",
          "Type": "map[string]string"
        },
        {
          "Name": "meta,omitempty",
          "Type": "map[string]interface {}"
        },
        {
          "Name": "modes,omitempty",
          "Type": "json.RawMessage"
        },
        {
          "Name": "repository",
          "Type": "ipc.RepositoryReference"
        },
        {
          "Name": "start_modes,omitempty",
          "Type": "[]string"
        }
      ]
    },
    "StdoutLimit": 1048576,
    "StderrTail": 4096
  }
}
```
