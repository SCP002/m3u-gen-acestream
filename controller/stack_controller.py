#!/usr/bin/env python3
"""Single lifecycle controller for an AceStream Compose stack.

The controller monitors Docker health and startup order for the services
listed in its config. It restarts unhealthy containers and makes sure that a
restarted Engine is followed by its dependent tunnel/proxy containers.
"""

import http.client
import json
import os
import re
import socket
import time
from dataclasses import dataclass
from datetime import UTC, datetime
from urllib.parse import quote

DOCKER_SOCKET = os.environ.get("DOCKER_SOCKET", "/var/run/docker.sock")
CONFIG_PATH = os.environ.get("STACK_CONTROLLER_CONFIG", "/etc/acestream/stack-controller.json")
POLL_SECONDS = float(os.environ.get("STACK_POLL_SECONDS", "1"))
RESTART_TIMEOUT = int(os.environ.get("STACK_RESTART_TIMEOUT", "10"))
BACKOFF_BASE = float(os.environ.get("STACK_BACKOFF_BASE", "5"))
BACKOFF_MAX = float(os.environ.get("STACK_BACKOFF_MAX", "60"))
API_PREFIX = None
PROJECT = None

@dataclass(frozen=True)
class Container:
    service: str
    name: str
    running: bool
    health: str
    started_at: datetime | None


class UnixHTTPConnection(http.client.HTTPConnection):
    """HTTP connection over the local Docker Unix socket."""

    def __init__(self, socket_path, timeout):
        super().__init__("localhost", timeout=timeout)
        self.socket_path = socket_path

    def connect(self):
        sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        sock.settimeout(self.timeout)
        sock.connect(self.socket_path)
        self.sock = sock


def docker_request(method, path, timeout=5):
    connection = UnixHTTPConnection(DOCKER_SOCKET, timeout)
    try:
        connection.request(method, path, headers={"Host": "localhost"})
        response = connection.getresponse()
        return response.status, response.read()
    finally:
        connection.close()


def negotiate_api():
    """Use DOCKER_API_VERSION when set, otherwise the daemon's current version."""
    global API_PREFIX
    if API_PREFIX is not None:
        return API_PREFIX

    override = os.environ.get("DOCKER_API_VERSION", "").strip()
    if override:
        version = override.removeprefix("v")
        if not re.fullmatch(r"\d+\.\d+", version):
            raise RuntimeError(f"invalid DOCKER_API_VERSION: {override!r}")
    else:
        status, body = docker_request("GET", "/version")
        if status != 200:
            raise RuntimeError(f"Docker API version negotiation: HTTP {status}: {body[:200]!r}")
        version = json.loads(body).get("ApiVersion")
        if not isinstance(version, str) or not re.fullmatch(r"\d+\.\d+", version):
            raise RuntimeError(f"Docker API version negotiation returned invalid version: {version!r}")

    API_PREFIX = f"/v{version}"
    return API_PREFIX


def docker_json(path):
    status, body = docker_request("GET", f"{negotiate_api()}{path}")
    if status != 200:
        raise RuntimeError(f"GET {path}: HTTP {status}: {body[:200]!r}")
    return json.loads(body)


def log(message):
    stamp = datetime.now(UTC).isoformat(timespec="seconds")
    print(f"{stamp} controller: {message}", flush=True)


def load_groups(path):
    with open(path, encoding="utf-8") as config_file:
        raw = json.load(config_file)

    if not isinstance(raw, dict):
        raise TypeError("config must be a JSON object")
    groups = raw.get("groups")
    if not isinstance(groups, list):
        raise TypeError("config 'groups' must be a list")
    if not groups:
        raise ValueError("config 'groups' must not be empty")

    result = []
    for group in groups:
        if not isinstance(group, dict):
            raise TypeError("each group must be an object")
        engine = group.get("engine")
        proxy = group.get("proxy")
        tunnel = group.get("tunnel")
        if not isinstance(engine, str) or not isinstance(proxy, str):
            raise TypeError("'engine' and 'proxy' must be strings")
        if not engine or not proxy:
            raise ValueError("each group needs non-empty 'engine' and 'proxy' service names")
        if tunnel is not None and not isinstance(tunnel, str):
            raise TypeError("'tunnel' must be a string when present")
        if tunnel == "":
            raise ValueError("'tunnel' must be a non-empty service name when present")
        result.append({"engine": engine, "proxy": proxy, "tunnel": tunnel})
    return result


def service_names(groups):
    names = []
    for group in groups:
        for role in ("engine", "tunnel", "proxy"):
            name = group.get(role)
            if name and name not in names:
                names.append(name)
    return names


def compose_project():
    global PROJECT
    if PROJECT is not None:
        return PROJECT

    self_name = quote(socket.gethostname(), safe="")
    labels = docker_json(f"/containers/{self_name}/json").get("Config", {}).get("Labels") or {}
    project = labels.get("com.docker.compose.project")
    if not project:
        raise RuntimeError("cannot determine Compose project from controller labels")
    PROJECT = project
    return PROJECT


def discover_services(services):
    """Resolve this controller's Compose services to Docker container names."""
    filters = json.dumps({"label": [f"com.docker.compose.project={compose_project()}"]})
    containers = docker_json(f"/containers/json?all=1&filters={quote(filters, safe='')}")
    result = {}
    for container in containers:
        labels = container.get("Labels") or {}
        service = labels.get("com.docker.compose.service")
        if service not in services:
            continue
        names = container.get("Names") or []
        if not names:
            raise RuntimeError(f"container for service {service!r} has no name")
        if service in result:
            raise RuntimeError(f"multiple containers found for Compose service {service!r}")
        result[service] = names[0].lstrip("/")
    return result


def parse_started_at(value):
    """Parse Docker's RFC3339Nano timestamp (supported by Python 3.11+)."""
    if not isinstance(value, str):
        raise TypeError(f"Docker StartedAt must be a string, got {type(value).__name__}")
    try:
        started_at = datetime.fromisoformat(value)
    except ValueError as error:
        raise ValueError(f"invalid Docker StartedAt timestamp: {value!r}") from error
    if started_at.tzinfo is None:
        raise ValueError(f"Docker StartedAt has no timezone: {value!r}")
    return started_at.astimezone(UTC)


def inspect_container(service, name):
    info = docker_json(f"/containers/{quote(name, safe='')}/json")
    state = info.get("State") or {}
    running = bool(state.get("Running"))
    health = (state.get("Health") or {}).get("Status") or "none"
    started_at = parse_started_at(state.get("StartedAt")) if running else None
    return Container(service, name, running, health, started_at)


def restart_container(name):
    status, body = docker_request(
        "POST",
        f"{negotiate_api()}/containers/{quote(name, safe='')}/restart?t={RESTART_TIMEOUT}",
        timeout=RESTART_TIMEOUT + 15,
    )
    if status not in (204, 304):
        raise RuntimeError(f"restart {name}: HTTP {status}: {body[:200]!r}")


class Controller:
    def __init__(self, groups):
        self.groups = groups
        self.services = service_names(groups)
        self.failures = {}
        self.retry_after = {}

    def backoff(self, attempts):
        return min(BACKOFF_MAX, BACKOFF_BASE * (2 ** (attempts - 1)))

    def snapshot(self):
        names = discover_services(self.services)
        return {
            service: inspect_container(service, names[service])
            for service in self.services
            if service in names
        }

    def restart(self, container, reason, now):
        attempts = self.failures.get(container.service, 0) + 1
        self.failures[container.service] = attempts
        self.retry_after[container.service] = now + self.backoff(attempts)
        log(f"{reason}; restarting {container.name}")
        restart_container(container.name)
        log(f"{container.name} restarted")

    def step(self, now=None):
        if now is None:
            now = time.monotonic()
        snapshots = self.snapshot()

        for service, container in snapshots.items():
            if container.running and container.health == "healthy":
                self.failures[service] = 0
                self.retry_after.pop(service, None)

        # Restore Engines first. Do not churn their dependencies while an
        # Engine is unhealthy or still starting.
        engines = []
        for group in self.groups:
            if group["engine"] not in engines:
                engines.append(group["engine"])
        for service in engines:
            container = snapshots.get(service)
            if not container or not container.running or container.health != "unhealthy":
                continue
            if now < self.retry_after.get(service, 0):
                continue
            self.restart(container, f"{container.name} is unhealthy", now)
            return True

        for group in self.groups:
            engine = snapshots.get(group["engine"])
            if not engine or not engine.running or engine.health != "healthy":
                continue

            for role in ("tunnel", "proxy"):
                service = group.get(role)
                container = snapshots.get(service) if service else None
                if not container or not container.running or container.health != "unhealthy":
                    continue
                if now < self.retry_after.get(service, 0):
                    continue
                self.restart(container, f"{container.name} is unhealthy", now)
                return True

        # A dependent container that started before Engine belongs to the old
        # Engine lifecycle and must be restarted after Engine becomes healthy.
        for group in self.groups:
            engine = snapshots.get(group["engine"])
            if not engine or not engine.running or engine.health != "healthy":
                continue

            tunnel_name = group.get("tunnel")
            tunnel = snapshots.get(tunnel_name) if tunnel_name else None
            if (
                tunnel
                and tunnel.running
                and tunnel.health == "healthy"
                and tunnel.started_at < engine.started_at
                and now >= self.retry_after.get(tunnel.service, 0)
            ):
                self.restart(tunnel, f"{tunnel.name} started before {engine.name}", now)
                return True

            proxy = snapshots.get(group["proxy"])
            if (
                proxy
                and proxy.running
                and proxy.health == "healthy"
                and proxy.started_at < engine.started_at
                and now >= self.retry_after.get(proxy.service, 0)
            ):
                self.restart(proxy, f"{proxy.name} started before {engine.name}", now)
                return True

        return False


def describe(group):
    parts = [group["engine"]]
    if group.get("tunnel"):
        parts.append(group["tunnel"])
    parts.append(group["proxy"])
    return " -> ".join(parts)


def main():
    groups = load_groups(CONFIG_PATH)
    controller = Controller(groups)

    while True:
        try:
            negotiate_api()
            compose_project()
            break
        except Exception as error:  # noqa: BLE001 - keep retrying at startup
            log(f"startup error: {error}")
            time.sleep(POLL_SECONDS)

    log(f"using Docker API {API_PREFIX}")
    log(f"managing {'; '.join(describe(group) for group in groups)}")

    while True:
        try:
            controller.step()
        except Exception as error:  # noqa: BLE001 - keep the controller alive
            log(f"error: {error}")
        time.sleep(POLL_SECONDS)


if __name__ == "__main__":
    main()
