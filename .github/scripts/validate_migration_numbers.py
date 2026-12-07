#!/usr/bin/env python3
"""Validate Devtron SQL migration numbers on pull requests.

Migration files live in ``scripts/sql`` and are named::

    XXXPPPHH_<description>.up.sql
    XXXPPPHH_<description>.down.sql

    XXX  migration sequence number -- always +1 from the highest sequence
         number already present on the base branch.
    PPP  packet (sprint) number -- no fixed sprint cadence, so any forward
         value is accepted, but it must never go backwards.
    HH   hotfix counter -- 00 for a regular migration. A hotfix migration
         reuses an existing sequence number and takes the next free HH for
         that sequence (01, 02, ...).

Only files added by the pull request are validated; existing history is used
as the baseline and is never re-validated.

Exit codes: 0 = valid, 1 = validation failed, 2 = usage/internal error.
"""

from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
from collections import defaultdict

MIGRATION_RE = re.compile(
    r"^(?P<number>[0-9]{8})_(?P<name>[A-Za-z0-9][A-Za-z0-9._-]*)"
    r"\.(?P<direction>up|down)\.sql$"
)
# Pre-XXXPPPHH migrations were numbered 1..288 with a plain counter. They are
# accepted as baseline history but can never be added by a pull request.
LEGACY_RE = re.compile(
    r"^(?P<number>[0-9]{1,3})_(?P<name>[A-Za-z0-9][A-Za-z0-9._-]*)"
    r"\.(?P<direction>up|down)\.sql$"
)
# Any other digit-prefixed name, e.g. the handful of transitional
# SSSSHH_PPP_<description> files that exist only in devtron-enterprise
# (028901_019_devtron_ci_trigger_v1_1). They are superseded by their 8-digit
# equivalents, so they are ignored when building the baseline.
NUMERIC_PREFIX_RE = re.compile(r"^[0-9]+_")


def git(*args: str) -> str:
    proc = subprocess.run(["git", *args], capture_output=True, text=True)
    if proc.returncode != 0:
        sys.stderr.write("git %s failed: %s\n" % (" ".join(args), proc.stderr.strip()))
        raise SystemExit(2)
    return proc.stdout


def split_number(number: str):
    """XXXPPPHH -> (sequence, packet, hotfix)."""
    return int(number[0:3]), int(number[3:6]), int(number[6:8])


class Baseline:
    """Migration state of the base branch, advanced as new files are accepted."""

    def __init__(self) -> None:
        self.numbers: dict[str, str] = {}
        self.hotfixes: dict[int, set[int]] = defaultdict(set)
        self.max_seq = 0
        self.max_seq_file = "<none>"
        self.max_packet = 0
        self.max_packet_file = "<none>"

    @staticmethod
    def stem(filename: str) -> str:
        """Drop the .up.sql / .down.sql suffix for use in messages."""
        return re.sub(r"\.(up|down)\.sql$", "", filename)

    def add(self, number: str, filename: str) -> None:
        filename = self.stem(filename)
        seq, packet, hotfix = split_number(number)
        self.numbers.setdefault(number, filename)
        self.hotfixes[seq].add(hotfix)
        if seq > self.max_seq:
            self.max_seq, self.max_seq_file = seq, filename
        if packet > self.max_packet:
            self.max_packet, self.max_packet_file = packet, filename

    def add_legacy(self, number: int, filename: str) -> None:
        """Pre-XXXPPPHH files only contribute their sequence number."""
        filename = self.stem(filename)
        self.hotfixes[number].add(0)
        if number > self.max_seq:
            self.max_seq, self.max_seq_file = number, filename


def build_baseline(paths: list[str]) -> Baseline:
    baseline = Baseline()
    for path in paths:
        filename = os.path.basename(path)
        match = MIGRATION_RE.match(filename)
        if match:
            baseline.add(match.group("number"), filename)
            continue
        legacy = LEGACY_RE.match(filename)
        if legacy:
            baseline.add_legacy(int(legacy.group("number")), filename)
    return baseline


def collect_added(paths: list[str]) -> tuple[dict[str, dict[str, str]], list[str]]:
    """Group newly added migration files by their 8-digit number."""
    errors: list[str] = []
    groups: dict[str, dict[str, str]] = defaultdict(dict)

    for path in sorted(paths):
        filename = os.path.basename(path)
        if not filename.endswith(".sql"):
            continue
        match = MIGRATION_RE.match(filename)
        if not match:
            if NUMERIC_PREFIX_RE.match(filename):
                errors.append(
                    "%s: migration number must be exactly 8 digits (XXXPPPHH). "
                    "Legacy and transitional numbering is no longer accepted, "
                    "e.g. use 37904900_%s"
                    % (path, filename.split("_", 1)[-1])
                )
            else:
                errors.append(
                    "%s: does not match the required migration file name "
                    "XXXPPPHH_<description>.(up|down).sql" % path
                )
            continue
        number = match.group("number")
        direction = match.group("direction")
        if direction in groups[number]:
            errors.append(
                "%s: duplicate .%s.sql for migration number %s (already seen as %s)"
                % (path, direction, number, groups[number][direction])
            )
            continue
        groups[number][direction] = path

    return groups, errors


def validate(baseline: Baseline, groups: dict[str, dict[str, str]]) -> list[str]:
    errors: list[str] = []

    for number in sorted(groups):
        files = groups[number]
        up, down = files.get("up"), files.get("down")

        if up is None or down is None:
            missing = "down" if down is None else "up"
            errors.append(
                "%s: migration %s is missing its .%s.sql file. Every migration "
                "needs both an up and a down script."
                % (up or down, number, missing)
            )
            continue

        up_name = MIGRATION_RE.match(os.path.basename(up)).group("name")
        down_name = MIGRATION_RE.match(os.path.basename(down)).group("name")
        if up_name != down_name:
            errors.append(
                "migration %s: up and down scripts have different descriptions "
                "(%r vs %r). They must share the same %s_<description> prefix."
                % (number, up_name, down_name, number)
            )
            continue

        seq, packet, hotfix = split_number(number)

        if number in baseline.numbers:
            errors.append(
                "%s: migration number %s already exists on the base branch (%s)."
                % (up, number, baseline.numbers[number])
            )
            continue

        if packet < baseline.max_packet:
            errors.append(
                "%s: packet number %03d is lower than the highest packet already "
                "on the base branch (%03d, from %s). The packet number must never "
                "go backwards." % (up, packet, baseline.max_packet, baseline.max_packet_file)
            )

        if hotfix == 0:
            expected = baseline.max_seq + 1
            if seq != expected:
                errors.append(
                    "%s: sequence number %03d is wrong. The last migration on the "
                    "base branch is %s, so the next one must be %03d -- expected "
                    "%03d%03d00_%s.(up|down).sql" % (
                        up, seq, baseline.max_seq_file, expected,
                        expected, max(packet, baseline.max_packet), up_name,
                    )
                )
        else:
            known = baseline.hotfixes.get(seq)
            if not known:
                errors.append(
                    "%s: hotfix migration %s uses sequence number %03d, which does "
                    "not exist on the base branch. A hotfix must reuse the sequence "
                    "number of the migration it patches; use HH=00 and sequence %03d "
                    "for a new migration instead."
                    % (up, number, seq, baseline.max_seq + 1)
                )
            else:
                expected_hotfix = max(known) + 1
                if hotfix != expected_hotfix:
                    errors.append(
                        "%s: hotfix counter %02d is wrong for sequence %03d. The "
                        "highest hotfix counter already used for %03d is %02d, so the "
                        "next one must be %02d -- expected %03d%03d%02d_%s.(up|down).sql"
                        % (
                            up, hotfix, seq, seq, max(known), expected_hotfix,
                            seq, packet, expected_hotfix, up_name,
                        )
                    )

        baseline.add(number, os.path.basename(up))

    return errors


def write_summary(lines: list[str]) -> None:
    summary_path = os.environ.get("GITHUB_STEP_SUMMARY")
    if not summary_path:
        return
    with open(summary_path, "a", encoding="utf-8") as handle:
        handle.write("\n".join(lines) + "\n")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base-ref", required=True,
                        help="Git ref of the base branch, e.g. origin/develop")
    parser.add_argument("--head-ref", default="HEAD",
                        help="Git ref of the pull request head (default: HEAD)")
    parser.add_argument("--dir", default="scripts/sql",
                        help="Migration directory (default: scripts/sql)")
    args = parser.parse_args()

    base_tree = git("ls-tree", "-r", "--name-only", args.base_ref, "--", args.dir)
    baseline = build_baseline([p for p in base_tree.splitlines() if p])

    merge_base = git("merge-base", args.base_ref, args.head_ref).strip()
    diff = git("diff", "--name-only", "--diff-filter=A",
               merge_base, args.head_ref, "--", args.dir)
    added = [p for p in diff.splitlines() if p]

    if not added:
        print("No new migration files added under %s/ -- nothing to validate." % args.dir)
        write_summary(["### Migration number validation",
                       "",
                       "No new migration files added under `%s/`." % args.dir])
        return 0

    groups, errors = collect_added(added)
    errors.extend(validate(baseline, groups))

    print("Base branch: %s (highest migration %s, highest packet %03d)"
          % (args.base_ref, baseline.max_seq_file, baseline.max_packet))
    print("New migration files in this pull request:")
    for path in added:
        print("  %s" % path)
    print("")

    if errors:
        for error in errors:
            print("::error::%s" % error)
        write_summary(
            ["### Migration number validation failed", "",
             "Expected format: `XXXPPPHH_<description>.(up|down).sql`", ""]
            + ["- %s" % e for e in errors]
        )
        return 1

    print("All migration numbers are valid.")
    write_summary(
        ["### Migration number validation passed", ""]
        + ["- `%s`" % p for p in added]
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
