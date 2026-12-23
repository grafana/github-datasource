---
'grafana-github-datasource': minor
---

Saved **Workflow Runs** queries with a blank **Workflow** field previously failed. They now return all runs across the repository that match the query's filters. Use the new **Workflow Job Steps** query to analyze individual GitHub Actions job step durations.

The **Workflow** field of **Workflow Runs** and **Workflow Usage** now accepts only a workflow ID, a `.yml` or `.yaml` file name, or (for runs) nothing. Other values, which GitHub could silently match to the wrong workflow, now return an error.
