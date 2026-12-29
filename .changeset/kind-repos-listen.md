---
'grafana-github-datasource': patch
---

**Workflows** and **Deployments** queries that fail because of a GitHub response, such as a missing repository, a token without access or a cancelled request, are now reported as downstream errors instead of plugin errors.
