"""Classify borrIR findings whose shapes a full-tree adjudication has proved
false positives, so they leave the review queue.

Nothing is classified yet. This is the FRR harness's postfilter mechanism
(frr's nix/analysis/borrir/postfilter.py), kept interface-compatible so the
adjudication workflow transfers unchanged:

  1. run the report over the full tree (nix build path:.#borrir-iproute2 -L);
  2. adjudicate every shape in review.txt against the source, the way FRR's
     2026-12-07 full-tree adjudication did;
  3. add a rule per PROVEN false-positive shape here, keying on
     IR-observable features (operands, callees, secondary borrows) and never
     on function names, so the rule keeps working as the tree moves;
  4. extend nix/borrir/fixtures/<target>/cases.c with a row per shape and pin
     it in expected.json, so a borrir bump cannot silently reclassify.

Anything unrecognized stays for review: classify() returning None puts the
finding in review.txt, and report.txt always keeps everything either way.
"""

def classify(_diagnostic, _ir, _rules):
    """Return None (stay in the review queue) or a reason string (classified FP)."""
    return None
