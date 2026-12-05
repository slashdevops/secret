# ✍️ Developer Certificate of Origin

Every contribution to `github.com/slashdevops/secret` must be signed off under
the Developer Certificate of Origin (DCO) 1.1 below. Signing off certifies that
you wrote the change, or otherwise have the right to submit it under the
project's [Apache License 2.0](LICENSE).

## How to sign off

Add a `Signed-off-by` line, with your real name and the email you commit with,
to **every commit**:

```text
Signed-off-by: Jane Doe <jane.doe@example.com>
```

Git adds it for you with `-s`:

```bash
git commit -s -m "feat: add a fragmenter for ..."
```

Forgot? Sign off the commits already on your branch and force-push:

```bash
git rebase --signoff main
git push --force-with-lease
```

The `DCO` check on every pull request fails until each commit is signed off.

```mermaid
flowchart LR
    A["✏️ commit -s"] --> B["⬆️ push"] --> C{"🔎 DCO check"}
    C -- "every commit signed off" --> D["✅ ready for review"]
    C -- "a commit is missing it" --> E["❌ git rebase --signoff main"] --> B
```

## The certificate

```text
Developer Certificate of Origin
Version 1.1

Copyright (C) 2004, 2006 The Linux Foundation and its contributors.

Everyone is permitted to copy and distribute verbatim copies of this
license document, but changing it is not allowed.


Developer's Certificate of Origin 1.1

By making a contribution to this project, I certify that:

(a) The contribution was created in whole or in part by me and I
    have the right to submit it under the open source license
    indicated in the file; or

(b) The contribution is based upon previous work that, to the best
    of my knowledge, is covered under an appropriate open source
    license and I have the right under that license to submit that
    work with modifications, whether created in whole or in part
    by me, under the same open source license (unless I am
    permitted to submit under a different license), as indicated
    in the file; or

(c) The contribution was provided directly to me by some other
    person who certified (a), (b) or (c) and I have not modified
    it.

(d) I understand and agree that this project and the contribution
    are public and that a record of the contribution (including all
    personal information I submit with it, including my sign-off) is
    maintained indefinitely and may be redistributed consistent with
    this project or the open source license(s) involved.
```

Source: <https://developercertificate.org/>
