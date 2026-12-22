# nix/checks/nfs-docs.nix
#
# Documentation gates over docs/nfs, the mirror of test-goip-docs that
# docs/nfs/upstream/README.md's "What gates this directory" owes once
# the first finding lands (it landed 2026-12-19): every markdown link
# resolves (relative path and anchor), no trailing whitespace or conflict
# markers, and the NFS findings record under docs/nfs/upstream is
# complete — the index lists every artifact and every note is linked from
# a reader. No blob rule: the NFS corpus's fixtures are pinned by the
# borrIR selftests, not by documents. Negative cases live in
# nix/tests/test_goip_docs.py beside the netlink ones.
{
  pkgs,
  src,
}:

pkgs.runCommand "xtcp2-test-nfs-docs"
  {
    nativeBuildInputs = [ pkgs.python3 ];
    inherit src;
  }
  ''
    cp -r $src/. ./xtcp2 && chmod -R +w ./xtcp2
    cd ./xtcp2
    python3 -m unittest discover -s nix/tests -p test_goip_docs.py -v
    python3 nix/tests/goip_docs.py nfs-docs . > $out
  ''
