"""Allow running AVDC via `python3 -m avdc`."""

from __future__ import annotations

import sys

from avdc.cli import main

if __name__ == "__main__":
    sys.exit(main())
