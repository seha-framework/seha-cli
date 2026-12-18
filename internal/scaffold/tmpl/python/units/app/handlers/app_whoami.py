"""Route app.whoami (GET /v1/me): who the gateway says is calling."""

OP = "app.whoami"
INPUT = None


def handle(r):
    return {"sub": r.require_subject(), "scopes": r.scopes, "unit": "python"}
