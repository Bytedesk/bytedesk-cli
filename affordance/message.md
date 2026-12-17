# message

## message list (--thread | --topic) [--page-all]
**WHEN**: read a conversation's messages. Exactly one selector is required.
**AVOID**: `message send` — not a command in this release.

## message get --uid / message unread
**WHEN**: one message, or the unread count.

```bash
bytedesk message list --thread <uid>
bytedesk message unread
```
