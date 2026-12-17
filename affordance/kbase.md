# kbase

## kbase list/get, faq list [--kb] / get
Organization-scoped. Semantic search is intentionally not a command (unverified debug endpoint).

## kbase|faq create --data <json|@file> / update --uid --set k=v / delete --uid
- `create` sends the object verbatim.
- `update` reads, merges your `--set` pairs, writes the full object (backend is replace-style).
- `delete` is destructive → exit 10 → `--yes`.

```bash
bytedesk kbase create --data @kb.json
bytedesk kbase update --uid <uid> --set name=New --set published=false
bytedesk --yes kbase delete --uid <uid>
```

```bash
bytedesk kbase list
bytedesk faq list --kb <uid>
```
