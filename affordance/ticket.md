# ticket

## ticket list [--org | --workbench] [filters]
Three different server views. Filters: `--status --priority --assignee --reporter --workgroup`.

## ticket get (--uid | --thread) / stats / actions / history / comment list
`actions` returns the server-computed valid action keys — never guess them.

## ticket action --uid <uid> --action <key> [--to <uid>] [--reason r]
**WHEN**: `ticket actions` listed the key and the user approved. Exit 10 → `--yes`.
**AVOID**: guessing a key. Always discover first.

## ticket close --uid <uid>
Discovers the close action from the server, quotes it in the gate message. Exit 10 → `--yes`.

```bash
bytedesk ticket actions --uid <uid>
bytedesk ticket action --uid <uid> --action assign --to <agent-uid>   # exit 10
bytedesk --yes ticket close --uid <uid>
```

```bash
bytedesk --format table ticket list --status OPEN
bytedesk ticket actions --uid <uid>
bytedesk ticket stats
```
