"""Exercise the starter through a trusted local TLS proxy with the standard stdio client."""
import argparse
import base64
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import ssl
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

GOADMIN = "github.com/assurrussa/goadmin"


def run(*cmd, cwd=None, env=None, capture=False):
    return subprocess.run(cmd, cwd=cwd, env=env, check=True, text=True,
                          stdout=subprocess.PIPE if capture else None).stdout


def release_tag(value):
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?", value):
        raise argparse.ArgumentTypeError("expected an exact release tag such as v0.35.0")
    return value


def certificates(work):
    ca, leaf = work / "ca.pem", work / "leaf.pem"
    run("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-subj",
        "/CN=Starter QA CA", "-keyout", work / "ca.key", "-out", ca,
        "-addext", "basicConstraints=critical,CA:TRUE", "-addext", "keyUsage=critical,keyCertSign,cRLSign",
        "-addext", "subjectKeyIdentifier=hash")
    run("openssl", "req", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=localhost",
        "-keyout", work / "leaf.key", "-out", work / "leaf.csr")
    (work / "san").write_text("subjectAltName=DNS:localhost\nextendedKeyUsage=serverAuth\n"
                              "authorityKeyIdentifier=keyid:always\nsubjectKeyIdentifier=hash\n")
    run("openssl", "x509", "-req", "-in", work / "leaf.csr", "-CA", ca, "-CAkey", work / "ca.key",
        "-CAcreateserial", "-days", "2", "-out", leaf, "-extfile", work / "san")
    profile = work / "firefox"
    profile.mkdir()
    run("certutil", "-N", "-d", "sql:" + str(profile), "--empty-password")
    run("certutil", "-A", "-d", "sql:" + str(profile), "-n", "Starter QA",
        "-t", "C,,", "-i", ca)


def published_source(work, starter, tag, env):
    dest = work / "source"
    shutil.copytree(starter, dest, ignore=shutil.ignore_patterns("node_modules", ".git", "tmp", ".env", ".env.override"))
    # A previously downloaded or locally populated module cannot prove the public tag resolves.
    env = dict(env, GOENV="off", GOFLAGS="-modcacherw", GOPATH=str(work / "gopath"),
               GOMODCACHE=str(work / "modules"), GOCACHE=str(work / "build-cache"),
               GOTOOLCHAIN="local", GOAUTH="off", GOPRIVATE="", GONOPROXY="", GONOSUMDB="",
               GOPROXY="https://proxy.golang.org", GOSUMDB="sum.golang.org", GOVCS="*:off")
    run("go", "mod", "edit", "-dropreplace=" + GOADMIN, "-require=" + GOADMIN + "@" + tag, cwd=dest, env=env)
    if json.loads(run("go", "mod", "edit", "-json", cwd=dest, env=env, capture=True)).get("Replace"):
        raise RuntimeError("published starter contains a module replacement")
    return dest, env


def build(work, root, published):
    arch = run("docker", "info", "--format", "{{.Architecture}}", capture=True).strip()
    env = dict(os.environ, GOOS="linux", GOARCH={"x86_64": "amd64", "aarch64": "arm64"}.get(arch, arch),
               GOWORK="off", CGO_ENABLED="0")
    starter = root / "examples/starter"
    mode = "-mod=readonly"
    if published:
        starter, env = published_source(work, starter, published, env)
        mode = "-mod=mod"
    for name, pkg in (("admin", "."), ("goadmin-mcp", "github.com/assurrussa/goadmin/cmd/goadmin-mcp")):
        run("go", "build", mode, "-o", work / name, pkg, cwd=starter, env=env)
    if published:
        resolved = run("go", "list", "-mod=readonly", "-m", "-f", "{{.Version}}", GOADMIN,
                       cwd=starter, env=env, capture=True).strip()
        if resolved != published:
            raise RuntimeError(f"expected GoAdmin {published}, starter resolved {resolved}")
    run("go", "build", "-o", work / "edge", root / "scripts/starter-smoke/testdata/edge.go", env=env)


def exercise(work, root, args):
    certificates(work)
    build(work, root, args.published)
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    origin = f"https://localhost:{port}"
    project = "goadmin-unpublish-" + secrets.token_hex(6)
    composefile = work / "compose.json"
    compose = ["docker", "compose", "-p", project, "-f", str(composefile)]
    database = dict(POSTGRES_USER="fixture", POSTGRES_DB="fixture", POSTGRES_PASSWORD=secrets.token_hex(24))
    setup = secrets.token_hex(32)
    admin = dict(database, ADMIN_URL=origin, FIRST_ADMIN_SETUP_TOKEN=setup, CSRF_SECRET=secrets.token_hex(32),
                 ADMIN_MODULES="access,users,products,requests,product-events,products-mcp,requests-mcp,product-events-mcp,product-unpublish-mcp,mcp-connections", STARTER_MIGRATE="1",
                 APP_ADMIN_CANONICAL_SESSION_BACKEND=args.sessions, REDIS_DSN="redis://redis:6379/0",
                 MCP_PAIRING_TRUSTED_PROXY_IP="${QA_EDGE_IP:-}", UPLOAD_ROOT="/tmp/uploads")
    if args.draft_mcp:
        admin["ADMIN_MODULES"] += ",jobs,uploads,product-draft-mcp,product-image-mcp"
    for key in ("GOAUTH_SIGNING_KEY", "GOAUTH_TOKEN_KEY", "GOAUTH_ENVELOPE_KEY"):
        admin[key] = base64.b64encode(secrets.token_bytes(32)).decode()
    # The operator browser fills this mounted file with its actual catalog download.
    (work / "goadmin-mcp.json").touch()
    def mount(name):
        return f"{work / name}:/qa/{name}:ro"
    image = "postgres:17-alpine"
    edge_args = ["/qa/edge", "-listen", f":{port}"]
    if args.draft_mcp:
        edge_args.append("-drop-draft-reply")
    services = {
        "postgres": {"image": image, "environment": database, "healthcheck": {
            "test": ["CMD", "pg_isready", "-U", "fixture", "-d", "fixture"], "interval": "2s", "retries": 30}},
        "edge": {"image": image, "entrypoint": edge_args,
                 "ports": [f"127.0.0.1:{port}:{port}"],
                 "volumes": [mount(n) for n in ("edge", "leaf.pem", "leaf.key", "ca.pem", "goadmin-mcp", "goadmin-mcp.json")]},
        "admin": {"image": image, "entrypoint": ["/qa/admin"], "volumes": [mount("admin")], "environment": admin,
                  "depends_on": {"postgres": {"condition": "service_healthy"}}}}
    if args.sessions == "redis":
        services["redis"] = {"image": "redis:7-alpine"}
        services["admin"]["depends_on"]["redis"] = {"condition": "service_started"}
    composefile.write_text(json.dumps({"services": services}))
    try:
        run(*compose, "up", "-d", "postgres", "edge")
        edge = run(*compose, "ps", "-q", "edge", capture=True).strip()
        ip = run("docker", "inspect", "--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}",
                 edge, capture=True).strip()
        env = dict(os.environ, QA_EDGE_IP=ip, ADMIN_URL=origin, FIRST_ADMIN_SETUP_TOKEN=setup,
                   UNPUBLISH_QA_JOURNAL="1", UNPUBLISH_QA_PROFILE=str(work / "firefox"), UNPUBLISH_QA_COMPOSE=str(composefile),
                   NODE_EXTRA_CA_CERTS=str(work / "ca.pem"), UNPUBLISH_QA_PROJECT=project,
                   UNPUBLISH_QA_CLI=str(work / "client"), MULTI_RESOURCE_QA_CLI=str(work / "multi-client"),
                   MULTI_RESOURCE_QA_CONFIG=str(work / "goadmin-mcp.json"))
        if args.candidate:
            env["QA_REQUIRE_COMPACT_CATALOG"] = "1"
        if args.draft_mcp:
            env["QA_DRAFT_MCP"] = "1"
        if args.artifacts:
            args.artifacts.mkdir(parents=True, exist_ok=True)
            env["MCP_QA_SCREENSHOTS"] = str(args.artifacts.resolve())
        (work / "client").write_text("#!/bin/sh\nexec docker exec -i -e SSL_CERT_FILE=/qa/ca.pem " +
                                     edge + ' /qa/goadmin-mcp -resource-path /agent/product-unpublish "$@"\n')
        (work / "client").chmod(0o700)
        (work / "multi-client").write_text("#!/bin/sh\nexec docker exec -i -e SSL_CERT_FILE=/qa/ca.pem " +
                                           edge + " /qa/goadmin-mcp -config /qa/goadmin-mcp.json\n")
        (work / "multi-client").chmod(0o700)
        run(*compose, "up", "-d", "admin", env=env)
        tls = ssl.create_default_context(cafile=str(work / "ca.pem"))
        for _ in range(90):
            try:
                with urllib.request.urlopen(origin + "/healthz", timeout=3, context=tls) as response:
                    if response.status == 204:
                        break
            except (OSError, urllib.error.URLError):
                time.sleep(1)
        else:
            raise RuntimeError("starter did not pass readiness over trusted HTTPS")
        run("node", root / "scripts/starter-smoke/product-unpublish.mjs", cwd=root / "examples/starter", env=env)
    finally:
        run(*compose, "down", "-v")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--candidate", action="store_true")
    source.add_argument("--published", metavar="TAG", type=release_tag)
    parser.add_argument("--sessions", choices=("pgsql", "redis"), default="pgsql")
    parser.add_argument("--draft-mcp", action="store_true", help="also exercise the delegated Products pilot over standard stdio")
    parser.add_argument("--artifacts", type=Path, help="save screenshots of the synthetic operator workflow")
    with tempfile.TemporaryDirectory(prefix="confirmed-https-") as workspace:
        exercise(Path(workspace), Path(__file__).resolve().parents[2], parser.parse_args())
