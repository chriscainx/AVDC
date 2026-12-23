#!/usr/bin/env python3
"""Desktop GUI launcher for AVDC v4.0."""

from __future__ import annotations

import sys

from avdc.gui import run_gui

if __name__ == "__main__":
    sys.exit(run_gui())
