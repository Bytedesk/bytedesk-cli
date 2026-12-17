# thread

## thread list [--org] [--status] [--owner-uid] [--page-all]
**WHEN**: overview of conversations; `--org` for the whole organization.
**AVOID**: when you already have a uid — use `get`.

## thread get --uid
**WHEN**: you have the uid. **AVOID**: listing to find one uid when you could filter.

## thread topics / thread topic
**WHEN**: group/topic threads; `topic` = only the ones the current agent owns.

## thread star|mute|top|hide --uid <uid> --value <v>
**WHEN**: reversible personal settings on a thread. No `--yes`.
**AVOID**: closing a thread — not available in this release.

```bash
bytedesk thread top --uid <uid> --value true
bytedesk thread mute --uid <uid> --value false
```

```bash
bytedesk --format table thread list --status STARTED
bytedesk thread list --org --page-all
bytedesk thread get --uid <uid>
```
