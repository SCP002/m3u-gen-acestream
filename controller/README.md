# AceStream stack controller

`stack_controller.py` is the single lifecycle controller for this Compose
stack. It replaces both the third-party `autoheal` container and the separate
Acexy watchdog.

The controller resolves its configured services through their
`com.docker.compose.project` and `com.docker.compose.service` labels. It polls
Docker health and performs two kinds of actions:

- restarts a running container that Docker marks `unhealthy`, with exponential
  backoff;
- after an Engine becomes healthy again, restarts its configured `tunnel`
  and/or `proxy` if they were started before that Engine.

Containers with no healthcheck, manually stopped containers, and normal process
exits are left to Docker's `restart: unless-stopped` policy. The controller
keeps no persistent state, so it can itself be restarted at any time.

The managed topology is defined in `config.json`. Every group has an `engine`
and a `proxy`; an optional `tunnel` names a WARP sidecar that shares that
Engine's network namespace.

Docker API version is negotiated through unversioned `GET /version` and the
daemon's reported `ApiVersion` is used for every request. Set
`DOCKER_API_VERSION` to override it explicitly.

The controller runs on Python 3.10 from the Engine image. `ruff.toml` sets the
Ruff target version to `py310` so lint suggestions stay compatible with the
actual runtime.

The service needs `/var/run/docker.sock`; access to that socket is equivalent
to root on the Docker host. The Python script has no external dependencies and
is mounted read-only into a container based on the existing
`acestream-engine` image.
