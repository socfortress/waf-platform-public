"""Render hostname-scoped NemesIIS rules for the SOCFortress advanced editor."""
import argparse
import json
import re
from pathlib import Path


def hostname(value):
    name = value.removesuffix(".").lower()
    label = r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?"
    if not value.isascii() or len(name) > 253 or not re.fullmatch(fr"{label}(?:\.{label})*", name):
        raise argparse.ArgumentTypeError("expected a literal ASCII hostname without a port or wildcard")
    return name


def render(hosts, mode, out):
    alternatives = "|".join(re.escape(host) for host in sorted(set(hosts)))
    scope = rf"(?i)\A(?:{alternatives})\.?(?::[0-9]+)?\z"
    path_action = "deny,status:403" if mode == "block" else "pass"

    # Coraza supplies the decoded path in REQUEST_FILENAME. Keep the query out
    # of both conditions, including when the path contains an encoded '?'.
    # Literal UTF-8 quotes keep Coraza 3.8.1's @rx on its Unicode matcher.
    quote = r"(?i)(?:[\x22“”＂]|%u(?:0022|201[cd]|ff02))"
    boundary = r"(?i)(?:[\x00\r\n\x{0085}\x{2028}\x{2029}]|%u(?:000[0ad]|0085|202[89]))"
    carrier = (r"(?i)(?:\A|[/\\:=])windows[/\\]winsxs[/\\]"
               r"[^/\\?&#]*aspnet_webadmin[^/\\?&#]*[/\\]")
    entries = [
        ("01-path-characters", "NemesIIS quote and line boundary in path", path_action, [
            f'SecRule REQUEST_FILENAME "@rx {quote}" "t:none,t:urlDecode,chain"',
            f'SecRule REQUEST_FILENAME "@rx {boundary}" "t:none,t:urlDecode"',
        ]),
        ("02-webadmin-component", "NemesIIS WebAdmin component reference", "pass", [
            f'SecRule REQUEST_FILENAME|QUERY_STRING "@rx {carrier}" "t:none,t:urlDecode"',
        ]),
    ]

    out.mkdir(parents=True, exist_ok=False)
    for slug, name, action, conditions in entries:
        first = (f'SecRule REQUEST_HEADERS:Host "@rx {scope}" '
                 f'"id:AUTO,phase:1,t:none,{action},log,auditlog,msg:\'{name}\','
                 f'tag:\'CVE-2026-142748\',chain"')
        conf = "\n".join([first, *conditions]) + "\n"
        (out / f"{slug}.conf").write_text(conf, encoding="utf-8")
        payload = {"name": name, "raw_conf_text": conf}
        (out / f"{slug}.json").write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", action="append", type=hostname, required=True, help="repeat for each alias")
    parser.add_argument("--mode", choices=("observe", "block"), default="observe")
    parser.add_argument("--out", type=Path, required=True, help="new output directory")
    args = parser.parse_args()
    try:
        render(args.host, args.mode, args.out)
    except FileExistsError:
        parser.error(f"output directory already exists: {args.out}")
