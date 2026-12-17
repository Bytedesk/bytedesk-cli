# robot

## robot list/get
Robot testing is not available; creating an LLM thread is not a conversation test.

## robot create / update / delete  ·  robot prompt|model|kb
CRUD as for kbase. Single-field setters need no `--yes`:

```bash
bytedesk robot prompt --uid <uid> --text @prompt.txt
bytedesk robot model --uid <uid> --model <model-id>
bytedesk robot kb --uid <uid> --kb <kbase-uid>
bytedesk --yes robot delete --uid <uid>
```

```bash
bytedesk robot list
```
