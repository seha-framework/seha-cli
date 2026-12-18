"""WSGI entry of the project: ./lode run serves it, and so can any WSGI
server behind a reverse proxy (module wsgi, attribute application)."""

import os
import sys

ROOT = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(ROOT, "vendor"))

from seha.app import wsgi  # noqa: E402

application = wsgi(ROOT)
