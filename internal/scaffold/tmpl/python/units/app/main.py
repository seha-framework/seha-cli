"""Entry point of the Python unit. Started by ./lode run, never exposed to the
network: the gateway authenticates every call before it reaches this process."""

import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "vendor"))

from seha.unit import Server, token_from_env  # noqa: E402

unit = Server(token_from_env())
unit.load_handlers(os.path.join(HERE, "handlers"), os.path.join(HERE, "..", "..", "contract"))
unit.serve_models(os.path.join(HERE, "..", ".."))
unit.serve(os.environ["SEHA_UNIT_SOCKET"])
