# Provider data-rights gate

Skyvisor treats API access, raw retention, derived-data creation, model training, and redistribution as separate permissions. Missing or expired review evidence denies the requested purpose.

Before enabling an archive or model pipeline, legal/contract owners must record:

- provider and purchased product;
- executed contract or policy version and effective dates;
- named reviewer and review timestamp;
- raw storage and retention rights;
- derived-data rights;
- model-training rights;
- customer display, export, and redistribution rights;
- attribution, territory, deletion, and contract-termination obligations.

`internal/datarights.Registry.Require` is the application boundary for archive, derivation, training, and redistribution. Do not bypass it because a provider payload is already present in a watch snapshot or request cache.

No provider is approved by default. In particular, the current Aviationstack integration is not permission to build a historical archive until its executed agreement has been reviewed and represented as a validated policy.

## Explicit implementation TODOs

These are the only intentionally deferred parts of the aviation event lake:

- [ ] Confirm raw payload storage and permitted retention period for every provider.
- [ ] Confirm whether normalized observations and cross-provider joins are permitted derived data.
- [ ] Confirm whether historical observations, derived features, labels, and outcomes may train or evaluate models.
- [ ] Confirm customer display, export, webhook, and redistribution rights.
- [ ] Record attribution, deletion, geography, subprocessors, and contract-termination obligations.
- [ ] Add an approved, dated `datarights.Policy` for each provider and purpose.
- [ ] Enable the archive writer only after `Registry.Require` passes for `archive`.
- [ ] Enable feature-generation and training jobs only after separate `derive` and `train` checks pass.

Operational cases, decisions, human/agent actions, customer-authored context, and final outcomes are stored now because they are first-party product records. Provider payload archiving remains fail-closed.
