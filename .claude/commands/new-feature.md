---
description: Create a web feature with the generator
---

1. `make new-feature NAME=$ARGUMENTS`.
2. Add a thin route under `web/src/routes/` that imports `@/features/$ARGUMENTS` only.
3. `make check-arch`, then `make web-check`.
