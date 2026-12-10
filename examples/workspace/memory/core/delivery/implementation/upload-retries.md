---
repository: acme/api
paths:
  - src/uploads
---
Uploads retry in the request, not from a queue. Do not add a job queue for upload retries.
