---
title: Tailscale Funnel Security
prev: /docs/security
weight: 3
---

Funnel exposes services to the public internet. Use with caution.

## Enabling

> [!IMPORTANT]
> For Docker containers, Funnel is **disabled by default**. The operator must
> set `allowContainerFunnel: true` in the Docker provider configuration before
> containers can use the `tailscale_funnel` port option. See
> [Server Configuration]({{< ref "/docs/v3/serverconfig#allowcontainerfunnel" >}})
> for details. Lists provider configs are operator-controlled and do not require
> this flag.

**Docker:**
```yaml
labels:
  tsdproxy.port.1: "443/https:80/http, tailscale_funnel"
```

**Lists:**
```yaml
public-service:
  ports:
    443/https:
      targets:
        - http://localhost:8080
      tailscale:
        funnel: true
```

## ACL Requirements

Funnel must be enabled in your Tailscale ACL before use. Add the following to
your policy:

```json
"nodeAttrs": [{
  "target": ["autogroup:member", "tag:server"],
  "attr": ["funnel"]
}]
```

See Tailscale's [Funnel documentation](https://tailscale.com/kb/1223/funnel#requirements-and-limitations)
for full requirements and limitations.

## Limitations

- **Per-proxy mode only**. Funnel attaches to a Tailscale node, so each proxy
  needs its own Tailscale machine. Funnel is unavailable in shared mode and
  [services/VIP mode]({{< ref "/docs/v3/advanced/tailscale#services-mode" >}}).
- **Only HTTPS (port 443) is supported** — Funnel does not expose raw TCP ports
- **TLS is handled by Tailscale** — the public URL uses Tailscale's certificate
- **Public URL format**: `https://<hostname>.tailnet-name.ts.net`
- **No Tailscale authentication** — Funnel bypasses tailnet membership checks

> [!CAUTION]
> Funnel bypasses Tailscale authentication. Anyone on the internet can reach
> your service. Ensure your backend has its own authentication.

## Troubleshooting

### Funnel doesn't work

1. Verify Funnel is enabled in your Tailscale ACL (see above)
2. Check that the port option `tailscale_funnel` is set
3. Only HTTPS ports can use Funnel — TCP ports are not supported
4. Check TSDProxy logs for Funnel-related errors
5. Confirm the proxy's Tailscale provider uses per-proxy mode with both
   `services: false` and `shared: false`

> [!NOTE]
> The dashboard's `funnel` badge reflects the port configuration. With
> `services: true` or `shared: true`, TSDProxy accepts the `tailscale_funnel`
> port option or the legacy `tsdproxy.funnel` label but creates no public
> Funnel listener. To expose the container publicly, move it to a per-proxy
> provider.

### "Funnel not available" error

Ensure your Tailscale account has Funnel enabled. The `nodeAttrs` ACL entry
must include the tags used by your proxy.
