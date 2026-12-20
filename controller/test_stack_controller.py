import json
import unittest
from datetime import UTC, datetime, timedelta
from pathlib import Path
from unittest.mock import patch

import stack_controller
from stack_controller import Container, Controller


ENGINE_STARTED = datetime(2026, 1, 1, 12, 0, tzinfo=UTC)
BEFORE_ENGINE = ENGINE_STARTED - timedelta(minutes=1)
AFTER_ENGINE = ENGINE_STARTED + timedelta(minutes=1)


def container(service, *, health="healthy", running=True, started_at=ENGINE_STARTED):
    return Container(service, f"test-{service}", running, health, started_at)


class ControllerLifecycleTest(unittest.TestCase):
    def setUp(self):
        self.groups = [{"engine": "engine", "tunnel": "warp", "proxy": "acexy"}]
        self.controller = Controller(self.groups)
        self.snapshot_patch = patch.object(self.controller, "snapshot")
        self.snapshot = self.snapshot_patch.start()
        self.restart_patch = patch.object(stack_controller, "restart_container")
        self.restart_container = self.restart_patch.start()
        self.addCleanup(self.snapshot_patch.stop)
        self.addCleanup(self.restart_patch.stop)

    def test_restarts_unhealthy_engine_before_any_dependent(self):
        self.snapshot.return_value = {
            "engine": container("engine", health="unhealthy"),
            "warp": container("warp", health="unhealthy", started_at=BEFORE_ENGINE),
            "acexy": container("acexy", health="unhealthy", started_at=BEFORE_ENGINE),
        }

        self.assertTrue(self.controller.step(now=100.0))

        self.restart_container.assert_called_once_with("test-engine")
        self.assertEqual(self.controller.retry_after["engine"], 105.0)

    def test_restarts_old_tunnel_after_engine_becomes_healthy(self):
        self.snapshot.return_value = {
            "engine": container("engine"),
            "warp": container("warp", started_at=BEFORE_ENGINE),
            "acexy": container("acexy", started_at=AFTER_ENGINE),
        }

        self.assertTrue(self.controller.step(now=100.0))

        self.restart_container.assert_called_once_with("test-warp")

    def test_does_not_restart_old_healthy_proxy_after_engine_restart(self):
        self.snapshot.return_value = {
            "engine": container("engine"),
            "warp": container("warp", started_at=AFTER_ENGINE),
            "acexy": container("acexy", started_at=BEFORE_ENGINE),
        }

        self.assertFalse(self.controller.step(now=100.0))

        self.restart_container.assert_not_called()

    def test_restarts_new_tunnel_when_it_is_unhealthy(self):
        self.snapshot.return_value = {
            "engine": container("engine"),
            "warp": container("warp", health="unhealthy", started_at=AFTER_ENGINE),
            "acexy": container("acexy", started_at=AFTER_ENGINE),
        }

        self.assertTrue(self.controller.step(now=100.0))

        self.restart_container.assert_called_once_with("test-warp")

    def test_restarts_proxy_when_it_is_unhealthy(self):
        self.snapshot.return_value = {
            "engine": container("engine"),
            "warp": container("warp", started_at=AFTER_ENGINE),
            "acexy": container("acexy", health="unhealthy", started_at=AFTER_ENGINE),
        }

        self.assertTrue(self.controller.step(now=100.0))

        self.restart_container.assert_called_once_with("test-acexy")

    def test_waits_for_healthy_engine_before_touching_dependents(self):
        self.snapshot.return_value = {
            "engine": container("engine", health="starting"),
            "warp": container("warp", health="unhealthy", started_at=BEFORE_ENGINE),
            "acexy": container("acexy", health="unhealthy", started_at=BEFORE_ENGINE),
        }

        self.assertFalse(self.controller.step(now=100.0))

        self.restart_container.assert_not_called()

    def test_backoff_is_applied_to_repeated_unhealthy_engine(self):
        unhealthy = {
            "engine": container("engine", health="unhealthy"),
            "warp": container("warp", started_at=AFTER_ENGINE),
            "acexy": container("acexy", started_at=AFTER_ENGINE),
        }
        self.snapshot.return_value = unhealthy

        self.assertTrue(self.controller.step(now=100.0))
        self.assertFalse(self.controller.step(now=104.9))
        self.restart_container.assert_called_once_with("test-engine")
        self.assertTrue(self.controller.step(now=105.0))
        self.assertEqual(self.restart_container.call_count, 2)
        self.assertEqual(self.controller.retry_after["engine"], 115.0)


class TopologyConfigTest(unittest.TestCase):
    def test_warp_is_a_tunnel_sidecar_of_the_only_engine(self):
        with open(Path(__file__).with_name("config.json"), encoding="utf-8") as config_file:
            raw = json.load(config_file)

        self.assertEqual(
            raw,
            {"groups": [{"engine": "engine", "tunnel": "warp", "proxy": "acexy"}]},
        )


if __name__ == "__main__":
    unittest.main()
