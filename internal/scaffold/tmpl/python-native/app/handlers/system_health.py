"""Route system.health (GET /v1/health)."""

OP = "system.health"
INPUT = None


def handle(r):
    return {"status": "up"}
