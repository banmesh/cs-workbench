# cs-workbench

Web workbench for developing CrowdSec parsers and scenarios. Use it on a dev instance, not production.

## Setup
1. In PocketID, create a client with callback `https://<WB_HOST>/callback` and put yourself in `ALLOWED_GROUP`.
2. `cp .env.example .env` and fill it in.
3. `docker network create wb-proxy`, then attach your Traefik container to it.
4. `docker compose up -d --build`

## Notes
- Save runs `crowdsec -t` and restores the previous file if it fails.
- Explain reads the saved files; Reload is only needed for the running service.
- Only your own files in `parsers/s01-parse` and `scenarios` are editable; hub items are not.
- A new parser needs a `filter` matching the log type you test with.
- Sessions are in memory, so a restart logs you out.
- If the UI process exits it is not restarted; restart the container.
- Copy .env.example to .env .
- Secrets: run chmod 600 .env .

## Test cases, history and AI helper
- A case passes when every expected parser or scenario name has a green line in `cscli explain`. One line does not prove a scenario overflows; use `cscli hubtest` for that.
- Every run is appended to `/var/lib/workbench/results.jsonl` (rotated at 10 MiB). `rev` changes when your YAML changes.
- The log holds raw lines, which may include real IPs or credentials. Treat the volume and downloads as sensitive.
- The AI helper is off unless `AI_URL` and `AI_MODEL` are set. It sends the line, output and your YAML, with best-effort redaction. Prefer a local model, and review suggestions before saving.

## License
MIT — see [LICENSE](LICENSE).