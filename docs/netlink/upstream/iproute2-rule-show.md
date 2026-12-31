# iproute2: `ip rule show` selectors (RL)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-24, while writing goip's rule selectors (wave W17, `docs/netlink/ws-breadth-status.md`).

**Code checked:** iproute2 v7.3.0-88-gee771593 (ip/iprule.c).
**Seen live:** ip 7.3.0 in `unshare -rn` on a 7.3.5 host, over two rules, `pref 100 from 10.0.0.0/8 fwmark 1 table 5
protocol static` and `pref 200 ipproto tcp sport 5 table 6 protocol 9`, and the three default ones.

### RL1: `ip rule show protocol X` shows every rule

- **Site:** `iprule_list_flush_or_save` parses `protocol` into `filter.protocol` and `filter.protocolmask`. Only
  `flush_rule` reads them; `filter_nlmsg`, which `print_rule` uses, does not.
- **Trigger:** `ip rule show protocol 77`.
- **Expected:** no rule, or an error if the word is for flush alone. The man page and usage list `protocol` under
  ACTION, not SELECTOR, so the word is accepted but not documented for show.
- **Outcome:** all five rules, rc 0. `ip rule flush protocol 77` rightly removes none.
- **goip:** shows every rule too, as `ip` does.
- **Status:** confirmed on 7.3.0; the code is unchanged at ee771593.

### RL2: a zero `fwmark`, `ipproto` or `tun_id` filters nothing

- **Site:** `filter_nlmsg` tests `if (filter.fwmark)`, `if (filter.ipproto)` and `if (filter.tun_id)`, so a value of 0
  reads as "not given". `pref` and `tos` keep a separate mask and take 0.
- **Trigger:** `ip rule show fwmark 0`; `ip rule show ipproto 0`; `ip rule show tun_id 0`. The same tests run for
  `flush`.
- **Expected:** the rules without a mark, or an error.
- **Outcome:** every rule, the one with `fwmark 0x1` too, rc 0. `ip rule flush fwmark 0` over a
  `fwmark 1` rule and the default ones deletes every rule that has a preference, main and default too, and leaves
  only `0: from all lookup local`.
- **goip:** copies it.
- **Status:** show and flush confirmed on 7.3.0; the code is unchanged at ee771593. `table 0` does the same, but 0 is
  `RT_TABLE_UNSPEC`, so that may be meant.
