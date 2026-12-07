#!/usr/bin/env python3
"""Validate Devtron SQL migration numbers on pull requests.

Migration files live in ``scripts/sql`` and are named::

    XXXPPPHH_<description>.up.sql
    XXXPPPHH_<description>.down.sql

    XXX  migration sequence number. It must be greater than every sequence
         already on the base branch, because the migrator applies files in
         numeric order and would skip a lower one. Not being exactly +1 is
         reported as a warning, so two migration PRs in flight at once never
         block each other.
    PPP  packet (sprint) number. Advisory only: because XXX occupies the most
         significant digits, the packet cannot affect ordering. A branch cut in
         one sprint and merged in the next legitimately carries an older packet.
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
# Any other digit-prefixed name. Still rejected when newly added.
TRANSITIONAL_RE = re.compile(
    r"^(?P<seq>[0-9]{4})(?P<hotfix>[0-9]{2})_(?P<packet>[0-9]{3})_"
    r"(?P<name>[A-Za-z0-9][A-Za-z0-9._-]*)\.(?P<direction>up|down)\.sql$"
)
NUMERIC_PREFIX_RE = re.compile(r"^[0-9]+_")


def git(*args: str) -> str:
    proc = subprocess.run(["git", *args], capture_output=True, text=True)
    if proc.returncode != 0:
        sys.stderr.write("git %s failed: %s\n" % (" ".join(args), proc.stderr.strip()))
        raise SystemExit(2)
    return proc.stdout


def git_paths(*args: str) -> list:
    """Run a git command with -z and split on NUL.

    git quotes and backslash-escapes paths containing non-ASCII or control
    characters when core.quotePath is on (the default), so newline-delimited
    output cannot be matched against a file name pattern. -z turns that off
    and makes the separator unambiguous.
    """
    # -z must sit with the other options, before any `--` pathspec separator.
    out = git(args[0], "-z", *args[1:])
    return [p for p in out.split("\0") if p]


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
        # Packet floor is taken from regular migrations only. A hotfix carries
        # the packet of the release it was cut for, which can be ahead of the
        # branch it is back-merged into; letting it raise the floor would block
        # every later regular migration.
        self.regular_max_packet = 0
        self.regular_max_packet_file = "<none>"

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
        if hotfix == 0 and packet > self.regular_max_packet:
            self.regular_max_packet = packet
            self.regular_max_packet_file = filename

    def add_transitional(self, seq: int, hotfix: int, filename: str) -> None:
        """Pre-XXXPPPHH enterprise files contribute sequence and hotfix only."""
        filename = self.stem(filename)
        self.hotfixes[seq].add(hotfix)
        if seq > self.max_seq:
            self.max_seq, self.max_seq_file = seq, filename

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
        transitional = TRANSITIONAL_RE.match(filename)
        if transitional:
            # Only devtron-enterprise has these (028901_019_<desc>). They carry
            # real sequence and hotfix history, so they must be part of the
            # baseline even though the format itself is no longer accepted.
            baseline.add_transitional(int(transitional.group("seq")),
                                      int(transitional.group("hotfix")),
                                      filename)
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


def validate(baseline: Baseline, groups: dict[str, dict[str, str]],
             exempt: set, sequence_mode: str = "increasing") -> tuple:
    errors: list[str] = []
    warnings: list[str] = []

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
        stem = "%s_%s" % (number, up_name)

        if number in baseline.numbers:
            errors.append(
                "%s: migration number %s already exists on the base branch (%s)."
                % (up, number, baseline.numbers[number])
            )
            continue

        # The packet digits carry no ordering guarantee: `seq == max_seq + 1`
        # already makes the full 8-digit version strictly greater, whatever the
        # packet is. A branch cut in one sprint and merged in the next will
        # legitimately carry an older packet, so this is advisory only.
        if stem in exempt:
            # Already present on another protected branch, so this PR is a sync
            # or back-merge rather than a new migration. Its ordering was fixed
            # when it first landed; only uniqueness still matters here.
            print("  %s: already on another protected branch, ordering checks "
                  "skipped (sync/back-merge)." % stem)
            baseline.add(number, os.path.basename(up))
            continue

        if packet < baseline.regular_max_packet:
            warnings.append(
                "%s: packet number %03d is lower than the highest packet already "
                "on the base branch (%03d, from %s). The packet number must never "
                "go backwards."
                % (up, packet, baseline.regular_max_packet,
                   baseline.regular_max_packet_file)
            )

        if hotfix == 0:
            expected = baseline.max_seq + 1
            if sequence_mode == "increasing":
                if seq <= baseline.max_seq:
                    errors.append(
                        "%s: sequence number %03d is not greater than the highest "
                        "sequence on the base branch (%03d, from %s). The migrator "
                        "applies files in numeric order, so this migration would "
                        "sort before ones already applied and be skipped. Renumber "
                        "it to %03d%03d%02d_%s.(up|down).sql"
                        % (up, seq, baseline.max_seq, baseline.max_seq_file,
                           baseline.max_seq + 1, packet, hotfix, up_name)
                    )
                elif seq != expected:
                    warnings.append(
                        "%s: sequence number %03d leaves a gap -- the next free "
                        "number is %03d. This is safe for the migrator but breaks "
                        "the gapless convention." % (up, seq, expected)
                    )
            elif seq != expected:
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
                # A hotfix cut on a release branch often introduces a brand new
                # sequence rather than patching an existing one, so the next free
                # sequence number is equally valid here.
                if sequence_mode == "increasing":
                    # A hotfix deliberately carries a number below the branch
                    # head: it is cut against an older release and applied with
                    # MIGRATE_TO_VERSION rather than a plain `up`. Flagging that
                    # as an error would block every legitimate hotfix PR.
                    if seq < baseline.max_seq:
                        warnings.append(
                            "%s: hotfix migration %s uses sequence number %03d, "
                            "below the highest sequence on the base branch (%03d). "
                            "A plain `migrate up` will not pick it up; it needs to "
                            "be applied explicitly."
                            % (up, number, seq, baseline.max_seq)
                        )
                elif seq != baseline.max_seq + 1:
                    errors.append(
                        "%s: hotfix migration %s uses sequence number %03d. A hotfix "
                        "must either reuse a sequence that exists on the base branch "
                        "or take the next free one (%03d)."
                        % (up, number, seq, baseline.max_seq + 1)
                    )
                elif sequence_mode == "strict" and hotfix != 1:
                    errors.append(
                        "%s: hotfix counter %02d is wrong. Sequence %03d is new on "
                        "this branch, so its first hotfix must be 01 -- expected "
                        "%03d%03d01_%s.(up|down).sql"
                        % (up, hotfix, seq, seq, packet, up_name)
                    )
            else:
                expected_hotfix = max(known) + 1
                if sequence_mode == "increasing":
                    if hotfix != expected_hotfix:
                        warnings.append(
                            "%s: hotfix counter %02d is not the next free one for "
                            "sequence %03d (%02d). Safe, but out of convention."
                            % (up, hotfix, seq, expected_hotfix))
                elif hotfix != expected_hotfix:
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

    return errors, warnings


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
    parser.add_argument("--sequence-mode", choices=("strict", "increasing"),
                        default="increasing",
                        help="strict: XXX must be exactly max+1 (gapless, but two "
                             "concurrent migration PRs collide). increasing: XXX "
                             "must simply be greater than every sequence on the "
                             "base branch (gaps allowed, concurrent PRs never "
                             "block each other).")
    parser.add_argument("--exempt-ref", action="append", default=[],
                        help="Other protected branch (repeatable). Migrations "
                             "already present there are treated as a sync or "
                             "back-merge: their ordering is not re-checked.")
    args = parser.parse_args()

    baseline = build_baseline(
        git_paths("ls-tree", "-r", "--name-only", args.base_ref, "--", args.dir))

    merge_base = git("merge-base", args.base_ref, args.head_ref).strip()
    added = git_paths("diff", "--name-only", "--diff-filter=A",
                      merge_base, args.head_ref, "--", args.dir)

    if not added:
        print("No new migration files added under %s/ -- nothing to validate." % args.dir)
        write_summary(["### Migration number validation",
                       "",
                       "No new migration files added under `%s/`." % args.dir])
        return 0

    exempt = set()
    for ref in args.exempt_ref:
        for path in git_paths("ls-tree", "-r", "--name-only", ref, "--",
                              args.dir):
            name = os.path.basename(path)
            if MIGRATION_RE.match(name):
                exempt.add(Baseline.stem(name))

    groups, errors = collect_added(added)
    new_errors, warnings = validate(baseline, groups, exempt,
                                    args.sequence_mode)
    errors.extend(new_errors)

    print("Base branch: %s (highest migration %s, highest packet %03d)"
          % (args.base_ref, baseline.max_seq_file, baseline.max_packet))
    print("New migration files in this pull request:")
    for path in added:
        print("  %s" % path)
    print("")

    for warning in warnings:
        print("::warning::%s" % warning)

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
