# NemesIIS (CVE-2026-142748)

This optional SOCFortress pack inspects requests to named classic ASP.NET sites. Start in observe mode. On sites where legitimate paths never combine a double quote with a line break or NUL, the path rule is a candidate for blocking.

## What the WAF can see

NemesIIS is a critical pre-authentication code injection flaw in the dynamic compilation used by ASP.NET on .NET Framework. A crafted HTTP path can cause code to execute under the IIS application pool identity. ASP.NET Core is outside the affected runtime. Microsoft released the .NET Framework fix on December 8, 2026 and updated its Azure WAF signatures on December 10. Install the applicable update, restart the server and verify the installed build. For packaged applications, follow the vendor's fixed-version guidance. [Microsoft WAF guidance](https://techcommunity.microsoft.com/blog/azurenetworksecurityblog/addressing-nemesiis-cve-2026-142748-upgrade-guidance-and-azure-waf-mitigations/4580359) · [CERT-EU advisory](https://www.cert.europa.eu/publications/security-advisories/2026-024/)

| Phase 1 rule | Match | Observe | Block |
| --- | --- | --- | --- |
| `01-path-characters` | Two characters occur in the path. One is a double quote (ASCII, curly or fullwidth). The other is NUL, CR, LF, NEL or a Unicode line/paragraph separator. | Log | HTTP 403 and log |
| `02-webadmin-component` | The path or query references a WebAdmin component directory under Windows WinSxS. A component name in isolation is insufficient. | Log | Log |

The first rule uses the parsed path on every HTTP method. A multiline article title could match, while quoted search text in a query alone will pass this rule. The second rule can pick up the file references Huntress observed, including in a query. Inventory and support applications can legitimately carry those references, so this rule always logs. [Huntress incident analysis](https://www.huntress.com/blog/nemesiis-exploitation-iis-aspnet)

Coraza 3.8.1 parses the path before the rules run. The pack applies one additional URL decode to each inspected field and recognizes the listed path characters in literal legacy `%u` notation. These are local heuristics. Coverage depends on what the proxy passes to Coraza and which encodings IIS accepts. Direct origin traffic, omitted aliases and requests that bypass the site's WAF are outside the pack's reach.

## Install and roll back

1. From the repository root, render a copy for the primary hostname and each alias. Use a new output directory. Python 3.9+ is sufficient.

   ```sh
   python3 rule-packs/nemesiis/render.py \
     --host portal.example.org --host legacy.example.org \
     --out /tmp/nemesiis-observe
   ```

2. In **Rules → Custom Rules → Add Custom Rule → Raw / Advanced**, save each generated `.conf` as a separate entry. Alternatively, submit each corresponding `.json` to `POST /api/v1/rules/custom`. The API assigns one ID per entry. Record those IDs for log review and tuning.
3. In staging, check both aliases and representative application traffic. An inert path such as `/catalog/%22sample%0Aheading` should log the path rule. The same characters confined to a search query should leave that rule silent. Inspect the matched IDs because earlier platform rules can also interrupt a request.
4. To enforce, render again with the same hosts, `--mode block` and a new output directory. Update the **existing** path entry in Raw / Advanced with its generated text to preserve its ID. The site must be in blocking mode to return a 403. To roll back, restore the observe text or disable the pack's two entries.

## Investigate a match

Use the request timestamp and host to correlate WAF events with IIS and endpoint logs. Look for unusual children of `w3wp.exe`, unexpected webroot writes and access to ASP.NET machine keys. A 200, 404 or 500 alone cannot establish whether code ran. For evidence of compromise, isolate the host, preserve evidence and rotate exposed keys and service credentials from a clean system. [Huntress detection and response guidance](https://www.huntress.com/blog/nemesiis-exploitation-iis-aspnet)

## Verify the rules

Run the in-process Coraza test with Python and the Go toolchain required by the included `go.mod`.

```sh
cd rule-packs/nemesiis
go test -mod=readonly -count=1 .
```

On December 11, 2026, all 60 request/profile cases passed on Coraza 3.8.1. They check matched IDs and interruption status for query-only inputs, ordinary Web Forms traffic, Unicode, nested encoding, alias boundaries and site detection mode. Six additional checks passed using the backend-generated site directives and bundled CRS at paranoia level 1. Validation used inert requests without an IIS upstream. The [linked lab repository](https://github.com/augustvansickle/NemesisIISVulnerableIISTargetDeployScript) describes a deliberately vulnerable target.
