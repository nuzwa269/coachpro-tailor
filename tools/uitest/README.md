UI smoke tests that drive the real screens in jsdom (`npm i jsdom@26`).
1. `go run ./cmd/devserver -db /tmp/t.db` (shop) or `-keygen /tmp/kg -addr 127.0.0.1:8766` (Key Maker)
2. `node run.mjs ../../web/static http://127.0.0.1:8765 en` (or `ur`): setup wizard, order, prints, every page.
   `node lic.mjs ../../web/static` after restarting devserver with `-today` past the trial: read-only / locked screens.
   `node kg.mjs ../../web/keygen/ui MACHINE-CODE`: Key Maker flow.
