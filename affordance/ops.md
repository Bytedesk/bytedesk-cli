# visitor / agent / queue / workgroup

## visitor list / get (--uid | --org + --visitor)
## agent status list
## queue list / get / stats / queuing
## workgroup list
All read-only. Status updates, force-logout, accept, unreplied-all are writes and are not available.

## visitor update --uid --note  ·  visitor tags --uid --tags a,b
Separate endpoints on the server; `tags` replaces the whole list.

## queue unreplied --replied-all
Marks every unreplied thread replied. Exit 10 → `--yes`.

```bash
bytedesk visitor update --uid <uid> --note "VIP"
bytedesk visitor tags --uid <uid> --tags vip,eu
bytedesk queue unreplied --replied-all        # exit 10
bytedesk --yes queue unreplied --replied-all
```

```bash
bytedesk visitor list
bytedesk agent status list
bytedesk queue queuing
```
