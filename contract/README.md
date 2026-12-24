# Contract with the daemon API

The daemon API moves on, each cluster at its own version. This directory
says which part of it om3-mcp uses, and CI checks it against the om3 of the
day.

| File | What it is |
|---|---|
| `om3-api.yaml` | The API of opensvc/om3 this MCP follows, `daemon/api/api.yaml` at the commit of `om3-api.ref` |
| `om3-api.ref` | That commit |
| `routes.txt` | The operations the core calls, `METHOD /path`, as `om3-api.yaml` names them |
| `cluster-status.txt` | The fields of the answer to `GET /api/cluster/status` at that commit, with their JSON types |
| `cluster-status-used.txt` | The ones the core reads |
| `check.sh` | Fails when om3, at a branch or a tag, breaks one of those operations or fields |
| `news.sh` | Tells what om3 has that the files above do not |
| `issue.sh` | Keeps one GitHub issue of these news |
| `update.sh` | Takes om3, at a branch or a tag, as the new reference |
| `status_fields.go`, `lib.sh` | What the scripts share |

`om3-api.yaml` describes the cluster status as any JSON, while
`get_cluster_status` and `get_node_status` read it. `status_fields.go` lists
its fields instead, from the Go type the daemon encodes, run with the sources
of om3.

## How they are kept

- **`routes.txt` and `cluster-status-used.txt` come from the tests, not by
  hand.** The tests of `internal/core` record every request the core sends its
  fake daemon clients, and map it to an operation of `om3-api.yaml`; they look
  for every field the core decodes of the cluster status in
  `cluster-status.txt`. A request no operation matches, or a field that is not
  there or of another type, fails the tests; so does a file that is not what
  the core uses. A field only older daemons give is listed in
  `contract_status_test.go`. After a change of what the core uses:

  ```sh
  OM3MCP_UPDATE_ROUTES=1 go test ./internal/core/
  ```

- **`check.sh` runs in the Contract workflow**, on every pull request, on
  `main` and daily, against the `main` branch of om3, which fails the run,
  and against its latest release, which reports only: a warning and the
  summary of the run, the job green. It fails on what
  `oasdiff breaking` calls an error for a client of those operations: an
  operation gone, a parameter now required, a response of another shape; and on
  a field read of the cluster status gone or of another type.

- **`news.sh` runs there too**, against `main`, and never fails for what it
  finds: the fields, the parameters and the codes of error added to the
  operations in use, the fields of the cluster status, the new operations, and
  the titles of the new entries of the changelog of om3, for the changes of
  behavior no description shows. A failure to read them fails the job, and
  never passes for no news. On `main` and daily, the workflow keeps one
  issue of them, which it closes once the contract follows om3.

- **Following om3**: adapt the code and its tests to what is worth it, then
  take om3 as the new reference, in the same pull request; the next run
  closes the issue:

  ```sh
  contract/update.sh main
  OM3MCP_UPDATE_ROUTES=1 go test ./internal/core/
  ```

`OM3_SOURCE=directory` makes the scripts read a local clone of om3, as it is
checked out, rather than fetch it; `update.sh` refuses one with changes not
committed.

## What it does not catch

It compares descriptions and types. A requirement of the MCP the API never
made, such as a field the API declares optional and the MCP read as always
there, does not show: the tests and the reading of the MCP have to follow the
API as it is declared. Nor does a change of behavior, but for its entry in the
changelog of om3.
