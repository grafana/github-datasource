---
'grafana-github-datasource': patch
---

Query results are now cached for five minutes, as intended. The cache was never applied, so every dashboard refresh called GitHub. Errors and incomplete results are not cached.
