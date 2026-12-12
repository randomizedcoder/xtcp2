# iproute2 patch holding area

**Status:** three patches are built and locally validated; none has been sent.

The series is based on iproute2 `d7e038f99479` and ordered as follows:

1. `0001-bridge-fdb-preserve-large-flush-port-ifindices.patch` (B115)
2. `0002-bridge-fdb-validate-flush-VLAN-IDs-before-narrowing.patch` (B116)
3. `0003-bridge-fdb-stop-flush-after-help.patch` (B117)

Run `verify.sh IP STOCK_BRIDGE PATCHED_BRIDGE` from the parent directory to repeat the stock-versus-patched
namespace matrix. Exact results from 2026-12-08 are in `test-results.txt` there.
