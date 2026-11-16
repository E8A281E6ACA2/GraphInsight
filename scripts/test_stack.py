#!/usr/bin/env python3
"""Owned, disposable integration stack; all evidence under artifacts/tests/<type>/<batch>.

No dev .env is read. Services run from a source snapshot; only disposable Compose
project labels and child process groups are cleaned. No port-based process killing.
"""
from __future__ import annotations

import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import time
import uuid
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / "artifacts/tests"
PYTHON = ROOT / "backend/.venv/bin/python"
OFFLINE = ["check_m5a_revision_backfill.py", "check_b0_reindex_chunks.py",
           "check_m5_dual_write.py", "check_m5_build_graph_revision.py",
           "check_m5_gate0_coverage.py"]
IMAGES = ["cache.qs.al/library/postgres:16-alpine", "cache.qs.al/library/neo4j:5.26.26",
          "cache.qs.al/milvusdb/milvus:v2.5.4"]


def clean_env():
    # Deliberately exclude all application settings, credentials and proxy variables.
    keys = ("PATH", "HOME", "USER", "LANG", "LC_ALL", "NVM_DIR", "LD_LIBRARY_PATH",
            "XDG_CACHE_HOME", "PLAYWRIGHT_BROWSERS_PATH", "DOCKER_HOST", "DOCKER_CONTEXT")
    env = {**{k: os.environ[k] for k in keys if k in os.environ},
           "PYTHONUTF8": "1", "PYTHONIOENCODING": "utf-8", "NO_PROXY": "*"}
    env.setdefault("PLAYWRIGHT_BROWSERS_PATH", str(Path.home() / ".cache/graphinsight-playwright-browsers"))
    return env


class Run:
    def __init__(self, profile, batch, ordinal):
        self.profile = profile
        self.id = f"{batch}-{ordinal}"
        self.project = f"gi-test-{self.id}".lower()
        self.out = ARTIFACTS / profile / self.id
        self.out.mkdir(parents=True, exist_ok=False)
        self.runtime = self.out / "runtime"
        self.work = self.runtime / "source"
        self.env = clean_env()
        self.secret_values = []
        self.children = []
        self.compose_started = False
        self.result = {"run_id": self.id, "environment_id": self.project,
                       "commit": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
                       "dirty": bool(subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT)),
                       "entrypoint": f"scripts/test-stack.sh --profile {profile}",
                       "started_at": datetime.now(timezone.utc).isoformat(),
                       "shared_dev_touched": False, "production_verdict": "待验收",
                       "model": "deterministic HTTP double; not model quality evidence", "steps": []}

    def redact(self, value):
        for secret in sorted(self.secret_values, key=len, reverse=True):
            value = value.replace(secret, "[REDACTED]")
        value = re.sub(r"\$2[aby]\$\d{2}\$[./A-Za-z0-9]{53}", "[REDACTED_HASH]", value)
        value = re.sub(r"eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+", "[REDACTED_JWT]", value)
        return value

    def save(self, name, value):
        path = self.out / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(self.redact(value), encoding="utf-8")

    def step(self, name, cmd, cwd=None, env=None, expected=0, timeout=900):
        started = time.monotonic()
        interrupted = False
        try:
            proc = subprocess.Popen([str(c) for c in cmd], cwd=cwd or self.work / "backend",
                                    env=env or self.env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                    text=True, encoding="utf-8", errors="replace", start_new_session=True)
            try:
                output, _ = proc.communicate(timeout=timeout)
                code = proc.returncode
            except (subprocess.TimeoutExpired, KeyboardInterrupt) as exc:
                interrupted = isinstance(exc, KeyboardInterrupt)
                os.killpg(proc.pid, signal.SIGKILL)
                output, _ = proc.communicate()
                code = 130 if interrupted else 124
                output += "\nINTERRUPTED\n" if interrupted else "\nTIMEOUT\n"
        except OSError as exc:
            code, output = 127, f"command unavailable: {type(exc).__name__}\n"
        self.save(f"logs/{name}.log", output)
        record = {"name": name, "exit_code": code, "expected_exit_code": expected,
                  "status": "passed" if code == expected else "failed",
                  "duration_seconds": round(time.monotonic() - started, 2),
                  "evidence": f"logs/{name}.log"}
        # Keep native assertion summaries; do not conflate assertions with test files.
        record["native_summaries"] = re.findall(r"^.*(?:SUMMARY|passed=|failed=|all .* checks passed).*$", output, re.M)[-8:]
        if name.startswith("check_"):
            native = re.search(r"SUMMARY passed=(\d+) failed=(\d+)", output)
            scenario = re.search(r"CONTRACT_OK scenarios=(\d+)", output)
            record["assertion_counts"] = {
                "passed": int(native[1]) if native else int(scenario[1]) if scenario else len(re.findall(r"^\s*✓ (?!all )", output, re.M)),
                "failed": int(native[2]) if native else len(re.findall(r"^\s*✗ ", output, re.M)),
                "skipped": 0,
                "unit": "native assertions/scenarios; not test files",
            }
        record["command"] = [self.redact(str(c).replace(str(self.work), "<snapshot>")) for c in cmd]
        if name == "go-contract":
            events = [json.loads(line) for line in output.splitlines() if line.startswith('{"Time"')]
            record["test_counts"] = {action: sum(e.get("Action") == action and "Test" in e for e in events)
                                     for action in ("pass", "fail", "skip")}
            if code == 0 and (not record["test_counts"]["pass"] or record["test_counts"]["skip"]):
                code = record["exit_code"] = 1
                record["status"] = "failed"
                record["reason"] = "required Go cases did not run or were skipped"
        self.result["steps"].append(record)
        print(f"{self.id} {name} exit={code} expected={expected}", flush=True)
        if interrupted:
            raise KeyboardInterrupt()
        if code != expected:
            raise RuntimeError(f"{name} failed; see {self.out}/logs/{name}.log")
        return output

    def snapshot(self):
        self.work.mkdir(parents=True)
        files = subprocess.check_output(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"], cwd=ROOT).decode().split("\0")
        manifest = {}
        for name in sorted(set(files)):
            if not name or (Path(name).parts[0] not in {"backend", "go-backend", "frontend", "scripts"}
                            and name != "docker-compose.test.yml"):
                continue
            path = ROOT / name
            if not path.is_file() or path.is_symlink() or Path(name).name.startswith(".env"):
                continue
            target = self.work / name
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(path, target)
            manifest[name] = hashlib.sha256(target.read_bytes()).hexdigest()
        self.save("source-manifest.json", json.dumps(manifest, indent=2))
        for folder in (self.work, self.work / "backend", self.work / "go-backend", self.work / "frontend"):
            (folder / ".env").write_text("GRAPHINSIGHT_TEST_SNAPSHOT=1\n")
        (self.work / "frontend/node_modules").symlink_to(ROOT / "frontend/node_modules", target_is_directory=True)
        self.env.update({"GRAPHINSIGHT_BACKEND_ENV_FILE": str(self.work / "backend/.env"),
                         "PYTHONPATH": str(self.work / "backend"), "GUARD_PYTHON": str(PYTHON)})

    def compose(self, *args):
        return ["docker", "compose", "--env-file", "/dev/null", "-p", self.project,
                "-f", self.work / "docker-compose.test.yml", *args]

    def preflight(self):
        self.step("python-dependencies", [PYTHON, "-c", "import sqlalchemy, bcrypt, neo4j, pymilvus, uvicorn, pydantic_core; print('dependencies imported')"])
        self.step("preflight-negative-contracts", [PYTHON, "tests/check_e2e_preflight_unit.py"])
        if self.profile == "full":
            self.step("docker", ["docker", "info", "--format", "{{.ServerVersion}}"])
            self.step("compose", ["docker", "compose", "version"])
            self.step("node", ["node", "-e", "if(process.version!=='v22.22.2')process.exit(1); console.log(process.version)"])
            self.step("browser", ["node", "--input-type=module", "-e",
                      "import {chromium} from '@playwright/test'; const b=await chromium.launch(); await b.close(); console.log('browser ready')"], cwd=self.work / "frontend")

    def offline(self):
        for filename in OFFLINE:
            status = self.out / "network" / f"{filename}.status.jsonl"
            violations = self.out / "network" / f"{filename}.violations.jsonl"
            status.parent.mkdir(exist_ok=True)
            guarded = {**self.env,
                "PYTHONPATH": str(self.work / "backend/tests/netguard") + os.pathsep + self.env["PYTHONPATH"],
                "GUARD_NET_STATUS": str(status), "GUARD_NET_VIOLATIONS": str(violations)}
            self.step(filename[:-3], [PYTHON, self.work / "backend/tests" / filename], env=guarded)
            if not status.exists() or (violations.exists() and violations.read_text().strip()):
                raise RuntimeError(f"{filename} network isolation evidence missing or unexpected connect attempt")

    def provision(self):
        for kind, command in [("containers", ["docker", "ps", "-aq"]), ("volumes", ["docker", "volume", "ls", "-q"]), ("networks", ["docker", "network", "ls", "-q"])]:
            found = self.step(f"ownership-{kind}", [*command, "--filter", f"label=com.docker.compose.project={self.project}"])
            if found.strip():
                raise RuntimeError(f"project already owns {kind}; refusing reuse")
        names = ["pg", "neo4j_http", "neo4j_bolt", "milvus", "milvus_http", "python", "go", "frontend", "model"]
        # Reserve all ports together, release just before binding. Bind collision fails, never reuses a service.
        reservations = [socket.socket() for _ in names]
        for sock in reservations:
            sock.bind(("127.0.0.1", 0))
        ports = {name: sock.getsockname()[1] for name, sock in zip(names, reservations)}
        self.result["ports"] = ports
        db_pass, neo_pass, admin_pass, jwt_secret = [secrets.token_hex(24) for _ in range(4)]
        self.secret_values += [db_pass, neo_pass, admin_pass, jwt_secret]
        self.kb_id = str(uuid.uuid4())
        self.result["kb_id"] = self.kb_id
        self.env.update({f"GI_TEST_{key.upper()}_PORT": str(value) for key, value in ports.items()})
        self.env.update({"GI_TEST_DB_PASSWORD": db_pass, "GI_TEST_NEO4J_PASSWORD": neo_pass,
            "ADMIN_DATABASE_URL": f"postgresql://gi_test:{db_pass}@127.0.0.1:{ports['pg']}/gi_test",
            "NEO4J_URI": f"bolt://127.0.0.1:{ports['neo4j_bolt']}", "NEO4J_USER": "neo4j",
            "NEO4J_PASSWORD": neo_pass, "NEO4J_DATABASE": "neo4j", "NEO4J_CONFIG_SOURCE": "env",
            "MILVUS_URI": f"http://127.0.0.1:{ports['milvus']}", "MILVUS_COLLECTION": "gi_test_chunks_v3",
            "MILVUS_INDEX_TYPE": "FLAT", "MILVUS_METRIC_TYPE": "IP", "MILVUS_DUAL_WRITE": "false",
            "MILVUS_WRITE_SCOPE_KB_IDS": self.kb_id, "EMBEDDING_DIMENSION": "4",
            "VECTOR_STORE_ENABLED": "true", "EMBEDDING_ENABLED": "true",
            "EMBEDDING_API_KEY": "test-fixture", "EMBEDDING_BASE_URL": f"http://127.0.0.1:{ports['model']}/v1",
            "EMBEDDING_MODEL": "test-embedding", "DOCQA_RETRIEVAL_MODE": "hybrid",
            "LLM_ENABLED": "true", "LLM_API_KEY": "test-fixture", "LLM_MODEL": "test-model",
            "LLM_BASE_URL": f"http://127.0.0.1:{ports['model']}/v1", "HTTP_CLIENT_TRUST_ENV": "false",
            "ADMIN_SECRET_KEY": jwt_secret, "RBAC_AUTHZ_MODE": "go_db", "RBAC_FAIL_OPEN_WHEN_UNBOUND": "false",
            "API_HOST": "127.0.0.1", "GRAPHINSIGHT_ENVIRONMENT_ID": self.project,
            "ADMIN_EMAIL": "e2e-admin@local.test", "ADMIN_PASSWORD": admin_pass,
            "SEED_ADMIN_EMAIL": "e2e-admin@local.test", "SEED_ADMIN_PASSWORD": admin_pass,
            "E2E_KB_ID": self.kb_id, "E2E_STRICT": "1", "E2E_CHECK_UI_LOGIN": "1",
            "E2E_BASE_URL": f"http://127.0.0.1:{ports['frontend']}",
            "ADMIN_BASE_URL": f"http://127.0.0.1:{ports['go']}",
            "GO_BASE_URL": f"http://127.0.0.1:{ports['go']}",
            "E2E_API_BASE_URL": f"http://127.0.0.1:{ports['go']}",
            "VITE_API_BASE_URL": f"http://127.0.0.1:{ports['go']}",
            "CORS_ALLOWED_ORIGINS": f"http://127.0.0.1:{ports['frontend']}",
            "E2E_ARTIFACT_DIR": str(self.out / "e2e")})
        self.env["E2E_VITE_CACHE_DIR"] = str(self.runtime / "vite-cache")
        for key, folder in [("MEDIA_STORAGE_PATH", "media"), ("DOCUMENT_STORAGE_PATH", "documents"),
                            ("PARSED_DOCUMENT_STORAGE_PATH", "parsed")]:
            path = self.runtime / "storage" / folder
            path.mkdir(parents=True)
            self.env[key] = str(path)
        self.result["storage"] = {k: self.env[k] for k in ("MEDIA_STORAGE_PATH", "DOCUMENT_STORAGE_PATH", "PARSED_DOCUMENT_STORAGE_PATH")}
        for sock in reservations:
            sock.close()
        self.compose_started = True
        self.step("stack-up", self.compose("up", "-d", "--wait", "--wait-timeout", "300"), cwd=ROOT, timeout=420)
        self.step("image-inventory", ["docker", "image", "inspect", "--format", "{{json .RepoDigests}}", *IMAGES], cwd=ROOT)
        self.result["images"] = IMAGES
        self.step("fresh-services", [PYTHON, "tests/check_test_stack_services.py", "fresh"])
        self.step("schema", [PYTHON, "-c", "from admin import models; from admin.database import init_db; init_db(); from admin.migrate_rbac_core import seed_roles_and_permissions; seed_roles_and_permissions(); from admin.migrate_chunk_revisions import _run; _run('migrate'); from admin.migrate_jobs_targets_hash import _run; _run('migrate')"])
        self.step("seed", [PYTHON, "scripts/seed_e2e_local_stack.py"])
        # Re-seeding must prove idempotency, not select another accessible KB.
        self.step("seed-idempotent", [PYTHON, "scripts/seed_e2e_local_stack.py"])
        self.step("vector-schema", [PYTHON, "-c", "from services.vector_store import vector_store; vector_store.ensure_collection(dimension=4); assert vector_store.has_content_revision_field(); print('VECTOR_SCHEMA explicit_content_revision=INT64 dimension=4 collection=gi_test_chunks_v3')"])
        self.step("go-build", ["go", "build", "-o", self.runtime / "go-api", "./cmd/api"], cwd=self.work / "go-backend")
        self.step("go-contract", ["go", "test", "-json", "./internal/adminstore", "./internal/httpserver", "-run", "Test(Reindex|GroupReindex|EnqueueReindex|AdminJobCreateRoute|WriteAdminJobMutation)", "-count=1"], cwd=self.work / "go-backend")
        self.start("model", [PYTHON, "tests/test_model_fixture.py", str(ports['model'])])
        self.start("python", [PYTHON, "-m", "uvicorn", "main:app", "--host", "127.0.0.1", "--port", str(ports['python'])])
        go_env = {**self.env, "API_PORT": str(ports["go"]), "PYTHON_BACKEND_BASE_URL": f"http://127.0.0.1:{ports['python']}"}
        self.start("go", [self.runtime / "go-api"], cwd=self.work / "go-backend", env=go_env)
        self.step("http-self-proof", [PYTHON, "tests/check_test_stack_services.py", "http"], timeout=150)
        self.step("preflight-missing-kb", [PYTHON, "tests/check_e2e_preflight.py"], env={**self.env, "E2E_KB_ID": str(uuid.uuid4())}, expected=1)
        self.step("preflight", [PYTHON, "tests/check_e2e_preflight.py"])
        login = urllib.request.Request(self.env["GO_BASE_URL"] + "/api/v1/admin/auth/login",
            data=json.dumps({"username": self.env["ADMIN_EMAIL"], "password": admin_pass}).encode(),
            headers={"Content-Type": "application/json"})
        with urllib.request.urlopen(login, timeout=15) as response:
            token = json.load(response)["data"]["token"]
        self.secret_values.append(token)
        self.env["ADMIN_TOKEN"] = token

    def start(self, name, cmd, cwd=None, env=None):
        handle = (self.out / "logs" / f"service-{name}.log").open("w")
        proc = subprocess.Popen([str(c) for c in cmd], cwd=cwd or self.work / "backend",
                                env=env or self.env, stdout=handle, stderr=subprocess.STDOUT, start_new_session=True)
        self.children.append((proc, handle))

    def e2e(self):
        try:
            self.step("e2e", ["node", "node_modules/@playwright/test/cli.js", "test"], cwd=self.work / "frontend", timeout=1500)
        finally:
            report = self.out / "e2e/results.json"
            if report.exists():
                data = json.loads(report.read_text())
                stats = data.get("stats", {})
                self.result["e2e"] = {"passed": stats.get("expected", 0), "failed": stats.get("unexpected", 0),
                                      "skipped": stats.get("skipped", 0), "flaky": stats.get("flaky", 0), "cases": []}
                def collect(suite):
                    for spec in suite.get("specs", []):
                        for case in spec.get("tests", []):
                            self.result["e2e"]["cases"].append({"name": spec["title"], "status": case["status"],
                                "results": [{"status": r["status"], "errors": r.get("errors", []), "annotations": case.get("annotations", [])} for r in case.get("results", [])]})
                    for child in suite.get("suites", []):
                        collect(child)
                for suite in data.get("suites", []):
                    collect(suite)
        counts = self.result.get("e2e", {})
        if counts.get("passed") != 8 or counts.get("skipped") or counts.get("flaky"):
            raise RuntimeError("strict E2E requires all 8 cases passed; no skips/retries allowed")

    def cleanup(self):
        errors = []
        for proc, handle in reversed(self.children):
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGTERM)
                try:
                    proc.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    os.killpg(proc.pid, signal.SIGKILL)
                    proc.wait(timeout=5)
            handle.close()
        if self.compose_started:
            for name, cmd in [("stack-logs", self.compose("logs", "--no-color")),
                              ("stack-down", self.compose("down", "--volumes", "--remove-orphans", "--timeout", "15"))]:
                try:
                    self.step(name, cmd, cwd=ROOT, timeout=120)
                except Exception as exc:
                    errors.append(str(exc))
            for kind, command in [("containers", ["docker", "ps", "-aq"]), ("volumes", ["docker", "volume", "ls", "-q"]), ("networks", ["docker", "network", "ls", "-q"])]:
                try:
                    output = self.step(f"cleanup-{kind}", [*command, "--filter", f"label=com.docker.compose.project={self.project}"], cwd=ROOT)
                    if output.strip():
                        errors.append(f"owned {kind} remain")
                except Exception as exc:
                    errors.append(str(exc))
        # Archive app-generated logs before removing the runtime copy and uploaded files.
        for path in self.runtime.rglob("*.log"):
            self.save(f"application/{path.relative_to(self.runtime)}", path.read_text(errors="replace"))
        if self.runtime.exists():
            shutil.rmtree(self.runtime)
        for path in self.out.rglob("*"):
            if path.is_file() and path.suffix in {".log", ".json", ".jsonl", ".html", ".md", ".txt"}:
                path.write_text(self.redact(path.read_text(errors="replace")), encoding="utf-8")
        scan = [PYTHON, ROOT / "backend/tests/check_artifact_secrets.py", "--path", self.out,
                "--exclude", "*/e2e/html/*"]
        for key in ("GI_TEST_DB_PASSWORD", "GI_TEST_NEO4J_PASSWORD", "ADMIN_PASSWORD", "ADMIN_SECRET_KEY", "ADMIN_TOKEN"):
            scan.extend(["--secret-env-var", key])
        try:
            self.step("artifact-secret-scan", scan, cwd=ROOT)
        except Exception as exc:
            errors.append(str(exc))
        self.result["cleanup"] = {"status": "failed" if errors else "passed", "errors": errors, "runtime_removed": not self.runtime.exists()}
        if errors:
            raise RuntimeError("cleanup failed: " + "; ".join(errors))

    def execute(self):
        code = 0
        try:
            self.snapshot()
            self.preflight()
            self.offline()
            if self.profile == "full":
                self.provision()
                self.step("reindex-live", [PYTHON, "tests/check_test_stack_reindex.py"], timeout=300)
                self.e2e()
                self.step("real-service-readback", [PYTHON, "tests/check_test_stack_services.py", "readback"])
        except (Exception, KeyboardInterrupt) as exc:
            code = 1
            self.result["failure_reason"] = self.redact(str(exc))
        finally:
            try:
                self.cleanup()
            except Exception as exc:
                code = 1
                self.result["cleanup_failure"] = self.redact(str(exc))
            self.result["exit_code"] = code
            self.result["finished_at"] = datetime.now(timezone.utc).isoformat()
            steps = self.result["steps"]
            self.result["step_counts"] = {"passed": sum(s["status"] == "passed" for s in steps), "failed": sum(s["status"] == "failed" for s in steps), "skipped": 0}
            native = [s for s in steps if s["name"] in {f[:-3] for f in OFFLINE}]
            self.result["m5_script_counts"] = {"passed": sum(s["status"] == "passed" for s in native),
                "failed": sum(s["status"] == "failed" for s in native), "skipped": 0,
                "not_run": len(OFFLINE) - len(native), "reason": self.result.get("failure_reason") if len(native) < len(OFFLINE) else None}
            if "e2e" not in self.result:
                self.result["e2e"] = {"passed": 0, "failed": 0, "skipped": 0,
                    "not_run": 8 if self.profile == "full" else 0,
                    "reason": self.result.get("failure_reason", "not included in offline profile")}
            self.save("summary.json", json.dumps(self.result, ensure_ascii=False, indent=2))
            print(f"RUN_SUMMARY exit={code} evidence={self.out}/summary.json", flush=True)
        return code


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--profile", choices=["full", "offline"], default="full")
    parser.add_argument("--repeat", type=int, choices=range(1, 11), default=1)
    args = parser.parse_args()
    def terminate(_signum, _frame):
        raise KeyboardInterrupt("termination requested")
    signal.signal(signal.SIGTERM, terminate)
    batch = datetime.now(timezone.utc).strftime("%Y%m%dt%H%M%S") + "-" + secrets.token_hex(3)
    codes = [Run(args.profile, batch, i + 1).execute() for i in range(args.repeat)]
    index = {"batch": batch, "profile": args.profile, "entrypoint": f"scripts/test-stack.sh --profile {args.profile} --repeat {args.repeat}",
             "runs": [{"run_id": f"{batch}-{i+1}", "exit_code": code, "summary": f"{batch}-{i+1}/summary.json"} for i, code in enumerate(codes)],
             "exit_code": int(any(codes))}
    path = ARTIFACTS / args.profile / f"{batch}-batch.json"
    path.write_text(json.dumps(index, indent=2))
    print(f"BATCH_SUMMARY exit={index['exit_code']} evidence={path}")
    return index["exit_code"]


if __name__ == "__main__":
    sys.exit(main())
