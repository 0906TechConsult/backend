## Summary
<!-- Briefly describe what this PR changes and why. -->

## Engineering Checklist
- [ ] `make test-race` passes locally with zero failures
- [ ] `make lint` passes with zero warnings
- [ ] Database migrations include both `.up.sql` and `.down.sql` (if schema changed)
- [ ] `api/openapi.yaml` updated if any HTTP endpoints or payloads changed
- [ ] Logging follows zero-error discipline (expected 4xx client errors logged at `INFO`/`WARN`, not `ERROR`)
- [ ] No secrets, credentials, or `.env` files committed
