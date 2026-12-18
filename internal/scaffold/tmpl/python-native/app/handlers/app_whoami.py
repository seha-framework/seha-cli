"""Route app.whoami (GET /v1/me): the authenticated caller."""

OP = "app.whoami"
INPUT = None


def handle(r):
    return {"sub": r.require_subject(), "scopes": r.scopes, "unit": "python"}
