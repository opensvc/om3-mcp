# om3-mcp

A Go Model Context Protocol server providing AI agents with typed tools for the
OpenSVC v3 daemon API: cluster state, nodes, objects, instances, resources and logs.

Tools are mostly read-only, with an explicit instance status refresh. Action
tools, which change the cluster state, are registered only when
`OPENSVC_MCP_ACTIONS=enabled`. The OpenSVC daemon enforces the caller's grants.

## Status

The MCP has two listeners, each with one authentication model:

- **HTTPS `/mcp`** for external agents: OAuth discovery and local JWT
  verification, with no business scopes. For clusters configured with `auth`
  and confidential SSO profiles, daemon tools require `cluster_id` and exchange
  the MCP token for a target-specific daemon token. `list_clusters` discovers
  those clusters. Without exchange configuration, daemon calls remain blocked.
  MCP-audience tokens are never forwarded directly to a daemon.
- **Local Unix socket** for OpenSVC components such as the AI agent used by
  the webapp: the OpenID Connect access token of the user comes with an
  `X-OpenSVC-Cluster-ID` header. The MCP verifies it first with the OpenID
  provider the catalogue names for that cluster, then forwards it unchanged to
  the cluster VIP, whose daemon enforces its grants. The socket also serves
  the `whoami` identity bridge.

See the [tool documentation](docs/tools/README.md) for inputs, outputs and usage.

## Versions and compatibility

`om3-mcp` follows [Semantic Versioning](https://semver.org), from 1.0.0 on. What
a version promises is the names of the tools, their inputs and their outputs,
the environment variables and the cluster catalogue:

| Release | What it may hold |
|---|---|
| Major | One of these removed, renamed or of another type, an input now required |
| Minor | A new tool, optional input, output field or setting |
| Patch | Fixes |

A client has to accept an output field it does not know. Texts for people and
models, such as descriptions and error messages, change in any release, and the
values the daemon reports, such as states, follow om3.

The version of the MCP is not the one of om3. It supports the v3 releases of
om3 and the release candidates of v3.0.0, in clusters of mixed versions too;
the tool documentation says from which version a field or an action is there.
The [contract](contract/README.md) names the om3 it follows, and CI checks it
against the next one.

## Requirements

- Go 1.25.5 or later to build from source.
- For HTTPS: an OAuth/OIDC issuer publishing discovery metadata and public
  signing keys, access JWTs containing the configured MCP resource URL in their
  audience, and a server certificate and private key.
- For the Unix socket: a cluster catalogue with `delegation.issuer` for every
  cluster, and a socket directory shared with the agent account.

A cluster catalogue is required for daemon calls, plus a confidential client
secret for token exchange. HTTPS discovery alone needs neither.

## Build

From the repository root:

```bash
go build -o bin/om3-mcp ./cmd/om3-mcp
```

## Remote HTTPS

Configure the HTTPS listener, public MCP resource URL and trusted OAuth issuer.
The [configuration guide](docs/configuration.md#https) provides a
complete example and the [cluster template](deploy/examples/clusters.yaml).

For demos only, a cluster can set [`tls.insecure: true`](docs/configuration.md#demo-only-tls-bypass).
This disables daemon certificate verification and is strongly discouraged in production.

## Documentation

- [Configuration reference and deployment](docs/configuration.md)
- [Authentication and client setup](docs/authentication.md)
- [Token exchange and multi-cluster deployment](docs/token-exchange.md)
- [Token delegation over the Unix socket](docs/delegation.md)
- [Tools and shared contracts](docs/tools/README.md)

## Development

```bash
go fmt ./...
go test ./...
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.7.0 ./...
```
