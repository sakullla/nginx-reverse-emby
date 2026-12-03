#!/usr/bin/env python3
"""Exercise signed release artifacts through the control plane's normal HTTP API."""

import argparse
import contextlib
import hashlib
import http.server
import ipaddress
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
import threading
import time
import urllib.error
import urllib.parse
import urllib.request


PLUGIN = "doh"
MARKET_REPOSITORY = "/sakullla/sakullla-plugins.git"
MARKET_BRANCH = "official-market"
MARKET_API = "/marketplace/sources/official"
PLUGIN_API = f"/plugins/{PLUGIN}"
MARKET_FILES = (
    ".gitattributes", "AGENTS.md", "NOTICE", "SBOM.spdx.json", "THIRD_PARTY_LICENSES.json",
    "market.yaml", "provenance.json", "provenance.signature.json",
)


def git(*args):
    return subprocess.check_output(["git", *map(str, args)], text=True).strip()


def package_refs(provenance, directory):
    result = {}
    for record in provenance["packages"]:
        url = urllib.parse.urlsplit(record["package_url"])
        if url.scheme != "https" or url.netloc != "github.com":
            raise RuntimeError(f"unexpected asset URL {url.geturl()}")
        archive = directory / Path(url.path).name
        if not archive.is_file():
            archive = directory / (record["id"] + ".nrepkg")
        result[url.path] = (archive, record)
    return result


def select_package(provenance):
    return next(record for record in provenance["packages"] if record["id"] == PLUGIN)


class MarketTransport(http.server.ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, cert, key, assets, git_root):
        self.assets = assets
        self.git_root = git_root
        self.damaged_asset = None
        super().__init__(("127.0.0.1", 443), MarketHandler)
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert, key)
        self.socket = tls.wrap_socket(self.socket, server_side=True)


class MarketHandler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        url = urllib.parse.urlsplit(self.path)
        if url.path == MARKET_REPOSITORY + "/info/refs":
            self.git_request(url)
        elif url.path in self.server.assets:
            self.package_request(url.path)
        else:
            self.send_error(404)

    def do_POST(self):
        url = urllib.parse.urlsplit(self.path)
        if url.path == MARKET_REPOSITORY + "/git-upload-pack":
            self.git_request(url)
        else:
            self.send_error(404)

    def git_request(self, url):
        length = int(self.headers.get("Content-Length", "0"))
        env = dict(os.environ, GIT_PROJECT_ROOT=str(self.server.git_root), GIT_HTTP_EXPORT_ALL="1",
                   REQUEST_METHOD=self.command, PATH_INFO=url.path, QUERY_STRING=url.query,
                   CONTENT_TYPE=self.headers.get("Content-Type", ""), CONTENT_LENGTH=str(length),
                   HTTP_GIT_PROTOCOL=self.headers.get("Git-Protocol", ""))
        cgi = subprocess.check_output(["git", "http-backend"], env=env, input=self.rfile.read(length))
        header, body = cgi.split(b"\r\n\r\n", 1)
        fields = [line.decode("ascii").split(": ", 1) for line in header.splitlines()]
        code = next((int(value.split()[0]) for name, value in fields if name.lower() == "status"), 200)
        self.respond(code, fields, body)

    def package_request(self, path):
        archive, record = self.server.assets[path]
        data = archive.read_bytes()
        if len(data) != record["blob_size"] or hashlib.sha256(data).hexdigest() != record["blob_sha256"]:
            self.send_error(500, "test input blob differs from its provenance")
            return
        if self.server.damaged_asset == path:
            data = bytes([data[0] ^ 1]) + data[1:]
        self.respond(200, [("Content-Type", "application/octet-stream")], data)

    def respond(self, code, fields, body):
        self.send_response(code)
        for name, value in fields:
            if name.lower() not in {"status", "content-length"}:
                self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def create_market(work, candidate, label, mutate=None):
    http_root = work / label
    repo = http_root / MARKET_REPOSITORY.lstrip("/")
    repo.mkdir(parents=True)
    git("-C", repo, "init", "--quiet", "--initial-branch", MARKET_BRANCH)
    for relative in MARKET_FILES:
        shutil.copyfile(candidate / relative, repo / relative)
    if mutate is not None:
        mutate(repo)
    git("-C", repo, "add", "--all")
    git("-C", repo, "-c", "user.name=NRE acceptance", "-c", "user.email=nre-acceptance@example.invalid",
        "commit", "--quiet", "-m", label)
    return http_root, git("-C", repo, "rev-parse", "HEAD")


class Control:
    def __init__(self, work, token, cert):
        self.work = work
        self.token = token
        self.cert = cert
        self.http = urllib.request.build_opener(urllib.request.ProxyHandler({}))

    @contextlib.contextmanager
    def start(self, binary, data, lock, label):
        with socket.socket() as port:
            port.bind(("127.0.0.1", 0))
            listen_port = port.getsockname()[1]
        self.endpoint = f"http://127.0.0.1:{listen_port}/panel-api"
        env = dict(os.environ, API_TOKEN=self.token, MASTER_REGISTER_TOKEN=secrets.token_hex(32),
                   SSL_CERT_FILE=str(self.cert), NO_PROXY="github.com,127.0.0.1",
                   PANEL_BACKEND_HOST="127.0.0.1", PANEL_BACKEND_PORT=str(listen_port),
                   NRE_CONTROL_PLANE_DATA_DIR=str(data), NRE_ENABLE_LOCAL_AGENT="1",
                   PANEL_OFFICIAL_MARKET_LOCK_FILE=str(lock),
                   NRE_MARKETPLACE_REFRESH_TIMEOUT="30s")
        log = self.log = self.work / f"{label}.log"
        with log.open("wb") as output:
            child = subprocess.Popen([binary], cwd=self.work, env=env, stdout=output, stderr=subprocess.STDOUT)
            try:
                for _ in range(100):
                    if child.poll() is not None:
                        raise RuntimeError(f"{label} exited with {child.returncode}")
                    try:
                        self.api("/health")
                        break
                    except (urllib.error.URLError, RuntimeError):
                        time.sleep(0.2)
                else:
                    raise RuntimeError(f"{label} did not become ready")
                yield self
            except BaseException:
                lines = log.read_text(errors="replace").splitlines()
                print("\n".join(lines[-35:]), flush=True)
                raise
            finally:
                if child.poll() is None:
                    child.terminate()
                    try:
                        child.wait(timeout=15)
                    except subprocess.TimeoutExpired:
                        child.kill()
                        child.wait()

    def request(self, path, body=None):
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request(self.endpoint + path, data=data, headers={
            "X-Panel-Token": self.token, "Content-Type": "application/json"})
        try:
            with self.http.open(req, timeout=35) as response:
                return response.status, json.load(response)
        except urllib.error.HTTPError as error:
            return error.code, json.load(error)

    def api(self, path, body=None):
        code, document = self.request(path, body)
        if not 200 <= code < 300:
            raise RuntimeError((code, document))
        return document

    def refresh(self, expected_oid=None, reject=None):
        for _ in range(20):
            code, document = self.request(MARKET_API + "/refresh", {})
            if "lease is already held" not in document.get("message", ""):
                break
            time.sleep(0.25)
        if reject is not None:
            if code < 400 or reject not in json.dumps(document):
                raise RuntimeError(f"expected {reject!r} at refresh, got {(code, document)}")
            print("refresh rejected", code, document["message"], flush=True)
            return
        if code != 200 or document["snapshot"]["commit"] != expected_oid:
            raise RuntimeError(f"unexpected refresh {code}: {document}")
        snapshot = document["snapshot"]
        print("refresh promoted", snapshot["commit"], snapshot["id"], flush=True)
        return snapshot

    def current_snapshot(self):
        return self.api(MARKET_API + "/entries")["snapshot"]["id"]

    def package_selection(self, record, artifact_details=True):
        selection = {"source_id": "official", "plugin_id": PLUGIN, "version": record["version"],
                     "digest": record["package_sha256"]}
        if artifact_details:
            detail = self.api("/plugins/package-detail", selection)["package"]
            if detail["digest"] != record["package_sha256"]:
                raise RuntimeError("package-detail digest differs")
            selection.update(confirmed_permissions=detail["permissions"], risk_accepted=True)
        return selection

    def install(self, record):
        self.api("/plugins/install", self.package_selection(record))
        self.expect_plugin(record, "disabled")

    def configure_and_enable(self, record):
        configured = self.api(PLUGIN_API + "/configure", {
            "instance_id": PLUGIN + "-migration", "resource_group_id": "default", "targets": ["local"],
            "policy_chains": [], "config": {}
        })
        self.operation(configured["result"]["pending_operation_id"])
        enabled = self.api(PLUGIN_API + "/enable", {})["result"]
        self.operation(enabled["last_operation_id"], active=record)
        self.expect_plugin(record, "active")

    def upgrade(self, record):
        upgraded = self.api(PLUGIN_API + "/upgrade", self.package_selection(record))["result"]
        self.operation(upgraded["last_operation_id"], active=record)
        self.expect_plugin(record, "active")

    def operation(self, operation_id, active=None):
        for _ in range(120):
            rows = self.api(PLUGIN_API + "/operations")["operations"]
            result = next((row for row in rows if row["id"] == operation_id), None)
            if result and result["status"] == "succeeded":
                if active is not None:
                    runtime = result["agent_results"][f"local/{PLUGIN}-migration"]
                    if runtime["state"] != "active" or runtime["package_digest"] != active["package_sha256"]:
                        raise RuntimeError(f"wrong active runtime: {runtime}")
                    print("loaded RPC generation", runtime["generation_id"], runtime["artifact_digest"],
                          runtime["details"]["sandbox_provider"], flush=True)
                return
            if result and result["status"] in {"failed", "superseded"}:
                raise RuntimeError(f"operation failed: {result}")
            time.sleep(0.25)
        raise RuntimeError(f"operation did not complete: {operation_id}")

    def expect_plugin(self, record, lifecycle):
        plugin = self.api(PLUGIN_API)["plugin"]
        observed = (plugin["active_version"], plugin["active_package_digest"], plugin["current_lifecycle"])
        expected = (record["version"], record["package_sha256"], lifecycle)
        if observed != expected:
            raise RuntimeError(f"wrong plugin state: {observed} != {expected}")
        print("plugin state", *observed, flush=True)


def replace_file(path, contents):
    replacement = path.with_suffix(".next")
    replacement.write_bytes(contents)
    replacement.replace(path)

def tamper_provenance(repo):
    path = repo / "provenance.json"
    value = json.loads(path.read_bytes())
    digest = value["sdk_descriptor_sha256"]
    value["sdk_descriptor_sha256"] = ("0" if digest[0] != "0" else "1") + digest[1:]
    path.write_text(json.dumps(value, indent=2) + "\n")

def isolated_acceptance(args, work):
    addresses = {item[4][0] for item in socket.getaddrinfo("github.com", 443, type=socket.SOCK_STREAM)}
    if not addresses or not all(ipaddress.ip_address(ip).is_loopback for ip in addresses):
        raise RuntimeError("run using --network none --add-host github.com:127.0.0.1")
    old_oid = git("--git-dir", args.frozen_git, "rev-parse", f"refs/heads/{MARKET_BRANCH}")
    old_provenance = json.loads(git("--git-dir", args.frozen_git, "show", old_oid + ":provenance.json"))
    new_provenance = json.loads((args.candidate / "provenance.json").read_bytes())
    old_package = select_package(old_provenance)
    new_package = select_package(new_provenance)
    if new_package["version"] == old_package["version"]:
        raise RuntimeError("the new release must keep its own immutable package version")
    current_root, new_oid = create_market(work, args.candidate, "signed-candidate")
    damaged_root, _ = create_market(work, args.candidate, "missing-provenance-signature",
                                   lambda repo: (repo / "provenance.signature.json").unlink())
    tampered_root, _ = create_market(work, args.candidate, "tampered-provenance", tamper_provenance)
    reused_root, _ = create_market(work, args.reused_market, "reused-frozen-version")
    old_root = work / "frozen"
    path = old_root / MARKET_REPOSITORY.lstrip("/")
    path.parent.mkdir(parents=True)
    path.symlink_to(args.frozen_git.resolve(), target_is_directory=True)
    cert, key = work / "market.crt", work / "market.key"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-noenc", "-days", "1",
                    "-subj", "/CN=github.com", "-addext", "subjectAltName=DNS:github.com",
                    "-out", cert, "-keyout", key], stderr=subprocess.DEVNULL, check=True)
    assets = package_refs(old_provenance, args.frozen_blobs) | package_refs(new_provenance, args.candidate / "blobs")
    public_lock = work / "official-market.lock"
    shutil.copyfile(args.trust_lock, public_lock)
    original_policy = public_lock.read_bytes()
    changed_policy, count = re.subn(rb"(?m)^(\s*key_id:)[^\r\n]+$", rb"\1 test-wrong-acceptance-signer",
                                    original_policy, count=1)
    if count != 1 or changed_policy == original_policy:
        raise RuntimeError("test trust lock does not have a replaceable post_quantum_signer.key_id")
    data = work / "rolling"
    with MarketTransport(cert, key, assets, old_root) as market:
        thread = threading.Thread(target=market.serve_forever, daemon=True)
        thread.start()
        try:
            ctrl = Control(work, secrets.token_hex(32), cert)
            with ctrl.start(args.legacy_control, data, args.legacy_lock, "legacy-host"):
                ctrl.refresh(old_oid)
                ctrl.install(old_package)
                ctrl.configure_and_enable(old_package)
            with ctrl.start(args.control, data, public_lock, "upgraded-host"):
                ctrl.expect_plugin(old_package, "active")
                market.git_root = current_root
                original_snapshot = ctrl.refresh(new_oid)["id"]
                damaged_path = urllib.parse.urlsplit(new_package["package_url"]).path
                market.damaged_asset = damaged_path
                code, failure = ctrl.request("/plugins/package-detail", ctrl.package_selection(new_package, False))
                if code < 400 or "signed size or SHA-256" not in ctrl.log.read_text(errors="replace"):
                    raise RuntimeError(f"wrong result for corrupted package: {(code, failure)}")
                print("corrupted package rejected", code, failure["message"], flush=True)
                market.damaged_asset = None
                ctrl.upgrade(new_package)
                for bad_root, reason in ((damaged_root, "signature"), (tampered_root, "signature"),
                                         (reused_root, "frozen official version")):
                    market.git_root = bad_root
                    ctrl.refresh(reject=reason)
                    if ctrl.current_snapshot() != original_snapshot:
                        raise RuntimeError("untrusted refresh replaced successful snapshot")
                market.git_root = current_root
                replace_file(public_lock, changed_policy)
                code, failure = ctrl.request("/plugins/package-detail", ctrl.package_selection(new_package, False))
                if code < 400:
                    raise RuntimeError(f"unauthorized trust policy reused package cache: {failure}")
                print("cached package rejected under replaced trust policy", code, failure["message"], flush=True)
                replace_file(public_lock, original_policy)
                ctrl.package_selection(new_package)
                ctrl.refresh(new_oid)
                ctrl.expect_plugin(new_package, "active")
            with ctrl.start(args.control, work / "fresh", public_lock, "fresh-host"):
                ctrl.refresh(new_oid)
                ctrl.install(new_package)
                ctrl.configure_and_enable(new_package)
        finally:
            market.shutdown()
            thread.join()
    for record in new_provenance["packages"]:
        package = args.candidate / "packages" / record["id"] / record["version"]
        check = [args.validator, "--official-trust-lock", public_lock, "--id", record["id"],
                 "--version", record["version"], "--sha256", record["package_sha256"], "--root"]
        subprocess.run([*check, package], check=True)
        if record["id"] == PLUGIN:
            without_signature = work / "unsigned-package"
            shutil.copytree(package, without_signature)
            (without_signature / "signature.json").unlink()
            result = subprocess.run([*check, without_signature], capture_output=True, check=False)
            codes = set(json.loads(result.stdout).get("codes", ()))
            if result.returncode == 0 or codes.isdisjoint({"package_files", "signature_missing"}):
                raise RuntimeError(f"unsigned package was not rejected as intended: {result.stdout!r}")
            print("package without required signature rejected", result.stdout.decode().strip(), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("legacy-control", "control", "validator", "legacy-lock", "trust-lock",
                 "frozen-git", "frozen-blobs", "candidate", "reused-market"):
        parser.add_argument("--" + name, required=True, type=lambda value: Path(value).resolve(strict=True))
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="nre-market-") as work:
        isolated_acceptance(args, Path(work))


if __name__ == "__main__":
    main()

