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
  sidecar if it was started before that Engine. The tunnel shares the Engine's
  network namespace, so it must be recreated with that namespace.

`proxy` containers are still restarted when Docker marks them `unhealthy`, but
their start time is deliberately not compared with the Engine's. Acexy 0.2.4+
re-enqueues a playback session on a new `getstream` request after the Engine
restarts and keeps existing clients on the recovered stream, so recycling a
healthy proxy for an Engine restart is unnecessary.

Containers with no healthcheck, manually stopped containers, and normal process
exits are left to Docker's `restart: unless-stopped` policy. The controller
keeps no persistent state, so it can itself be restarted at any time.

The managed topology is defined in `config.json`. Every group has an `engine`
and a `proxy`; an optional `tunnel` names a WARP sidecar that shares that
Engine's network namespace.

Docker API version is negotiated through unversioned `GET /version` and the
daemon's reported `ApiVersion` is used for every request. Set
`DOCKER_API_VERSION` to override it explicitly.

The controller has its own `python:3.12-alpine` image built from `Dockerfile`,
independent of the AceStream Engine image. `ruff.toml` targets `py312` to
match that runtime. Python 3.12 parses Docker's RFC3339Nano `StartedAt`
timestamps directly with `datetime.fromisoformat`.

The service needs `/var/run/docker.sock`; access to that socket is equivalent
to root on the Docker host. The controller uses only the Python standard
library and is baked into its dedicated image.
