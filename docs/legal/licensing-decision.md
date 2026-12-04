# Licensing decision record (step 5, DRAFT)

> To be confirmed by the owner and reviewed by a lawyer.

| What | License | Why |
| --- | --- | --- |
| Slate core (backend, frontend, hosted service) | **Proprietary, all rights reserved.** No license file in `bertbeck/slate`. | Slate is offered as SaaS. The core is the business. |
| Plugin SDK, sandbox, sample plugin, developer docs (slate_dev) | **Apache License 2.0** (`slate_dev/LICENSE`, `NOTICE`) | Permissive, so developers are comfortable building on it. It includes an explicit patent grant and is widely understood by companies. |
| Contributor plugins | Contributed under the **CLA** (`slate_dev/CLA.md`), and published in slate_dev under Apache 2.0 | The CLA lets us ship contributions inside the proprietary product and relicense them if the model changes later, for example to source-available. |
| Trusted-contributor access to non-public material | **NDA** (`docs/legal/NDA-draft.md`) | Only needed for the roadmap, staging access and early features; not for slate_dev itself. |

## Choices considered

- **MIT instead of Apache 2.0 for the SDK.** It is simpler, but has no patent grant. Either works; Apache 2.0 is recommended.
- **DCO instead of a CLA.** A DCO is lighter: contributors certify each commit with "Signed-off-by". It does not grant relicensing rights, which matters if Slate later goes source-available, so a CLA is recommended.
- **CLA tooling.** For the trial, a signed copy plus the `CLA-SIGNATURES.md` check in slate_dev CI is enough. At scale, switch to a CLA bot that collects signatures on pull requests.

## Open points for the lawyer

1. The legal entity name and jurisdiction (the drafts say "Tenfins").
2. Whether employees of contributors' companies need a corporate CLA.
3. The final wording of the CLA and NDA, and how signatures are collected (e-signature).
4. Confirm the Apache 2.0 `NOTICE` text and the copyright line ("Copyright 2026 Tenfins").
