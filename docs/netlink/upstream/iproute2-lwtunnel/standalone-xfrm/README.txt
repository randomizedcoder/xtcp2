Standalone XFRM validation

xfrm-pcap-results.txt and pcaps/ contain the refreshed targeted run:
14 rows, 28 stock/patched cases, 0 failed checks. Stock is iproute2 e4cd9f1d;
patched is that base with only this standalone two-line XFRM fix applied.
Each command runs in a fresh unprivileged user/network namespace.

Request byte comparisons normalize nlmsg_seq. The attrs comparisons also
sort top-level attributes. The options-first control checks explicit fields
and compares stock with patched; multipath and nexthop checks assert the
interface, weight where applicable, and XFRM metadata.

Negative checks using modified saved requests confirmed detection of a wrong
table, changed header, wrong weight, wrong interface, and missing request.
A command configured to compare with itself is rejected.

testsuite-rootless.txt is the earlier full-suite log, not a full-suite pass:
both netns/set_nsid tests failed, and ip/tunnel/add_tunnel.t reports a module
removal error without a PASS result. The full suite was not rerun for this
update. xfrm-results.txt remains the earlier observational command table.
