# Index of the 2026-11-27 drafts (tc write-ups)

Generated from each folder's README and patch. One folder per finding; a patch where there is a small, safe fix,
otherwise a README with the reason. All unsent. Checked 2026-11-27: every patch applies alone to `origin/main`
`35033e47`, passes `checkpatch.pl --no-tree` (at most the unknown-`Fixes:`-id note) and has no LLM line.

**2026-11-28:** every patch was checked for the same bug at other sites ([SIBLINGS.md](SIBLINGS.md)). 16 tc patches were widened; their rows below show the new subject and size. Widening made some drafts overlap (W20 inside W15; Q41/Q42 after Q40; Q76 after Q74; AC04, AC21, AC37 with their neighbours): each still applies alone, but they need a series order. W01, W11, W21, W22 and AC06 are now carried by `series-1-tc-small-fixes/` and `series-2-lib-overflow/`.

Size: **XS** obvious, **S** small but touches more, **discuss** = changes output or behaviour that someone may rely on.


## tc-write ([write-up](../iproute2-tc-write.md)): 25 folders, 14 with a patch

| Folder | Patch subject, or why none | +/- |
|---|---|---|
| [W26-ets-quanta-overflow](tc-write/W26-ets-quanta-overflow/) | tc: ets: reject more than 16 quanta | +5/-0 |
| [W27-ets-priomap-u8](tc-write/W27-ets-priomap-u8/) | tc: ets: reject a priomap band that does not fit in a u8 | +2/-2 |
| [W28-fp-max-sdu-overread](tc-write/W28-fp-max-sdu-overread/) | tc: mqprio, taprio: reject more than 16 fp or max-sdu entries | +15/-0 |
| [W29-taprio-fp-max-sdu-overread](tc-write/W29-taprio-fp-max-sdu-overread/) | *no patch:* shares W28's patch | - |
| [W30-mqprio-queues-repeat](tc-write/W30-mqprio-queues-repeat/) | *no patch:* last-wins or a duplicate error is a choice, to be made with W28's `fp` | - |
| [W31-mqprio-hw-word-order](tc-write/W31-mqprio-hw-word-order/) | *no patch:* both orders already fail; moving the check changes what the parser accepts | - |
| [W32-mqprio-rate-count-check](tc-write/W32-mqprio-rate-count-check/) | *no patch:* a count check would refuse short lists accepted today | - |
| [W33-mqprio-invarg-rc](tc-write/W33-mqprio-invarg-rc/) | *no patch:* exit-status convention, waits on W04 | - |
| [W34-taprio-time-break](tc-write/W34-taprio-time-break/) | tc: taprio: reject a bad base-time, cycle-time or cycle-time-extension | +12/-6 |
| [W35-taprio-silent-errors](tc-write/W35-taprio-silent-errors/) | tc: taprio: name the bad value in flags, txtime-delay and unknown words | +5/-3 |
| [W36-taprio-map-without-num-tc](tc-write/W36-taprio-map-without-num-tc/) | *no patch:* leaving the priomap out is how `change` keeps the installed one | - |
| [W37-taprio-sched-entry-leak](tc-write/W37-taprio-sched-entry-leak/) | tc: taprio: free the schedule entries after parsing | +23/-7 |
| [W38-hfsc-rate-zero-sigfpe](tc-write/W38-hfsc-rate-zero-sigfpe/) | tc: hfsc: do not divide by a zero rate | +5/-2 (series 3, 6/8) |
| [W39-hfsc-convex-d-wraps](tc-write/W39-hfsc-convex-d-wraps/) | tc: hfsc: compute the convex curve's d in floating point | +1/-1 (series 3, 7/8) |
| [W40-hfsc-concave-m1-range](tc-write/W40-hfsc-concave-m1-range/) | tc: hfsc: reject a concave curve slope that does not fit in 32 bits | +4/-0 (series 3, 8/8) |
| [W41-hfsc-duplicate-curves](tc-write/W41-hfsc-duplicate-curves/) | *no patch:* refusing a repeated `rt`/`sc` changes commands that install today | - |
| [W42-gred-prio-unchecked](tc-write/W42-gred-prio-unchecked/) | tc: gred: check the per-VQ prio | +4/-2 |
| [W43-red-max-p-probability-1](tc-write/W43-red-max-p-probability-1/) | tc: red: send max_P 0xffffffff for a probability of 1 | +13/-4 (series 3, 4/8) |
| [W44-choke-threshold-bytes-wrap](tc-write/W44-choke-threshold-bytes-wrap/) | tc: choke: reject thresholds whose byte size overflows | +5/-0 |
| [W45-gred-default-vqs-order](tc-write/W45-gred-default-vqs-order/) | tc: gred: check default against the final vqs | +4/-3 |
| [W46-gred-flags-before-setup](tc-write/W46-gred-flags-before-setup/) | tc: gred: reject ecn or harddrop before setup | +1/-1 |
| [W47-cake-rtt-zero](tc-write/W47-cake-rtt-zero/) | *no patch:* `rtt 0` as an error or as "default" is a choice | - |
| [W48-cake-autorate-order](tc-write/W48-cake-autorate-order/) | *no patch:* `bandwidth X autorate-ingress` is documented and must keep working | - |
| [W49-cake-framing-overhead-sum](tc-write/W49-cake-framing-overhead-sum/) | *no patch:* summing framing words is deliberate; a cap changes accepted installs | - |
| [W50-cake-preset-duparg](tc-write/W50-cake-preset-duparg/) | *no patch:* exit status and last-wins are conventions (duparg names the presets the wrong way round) | - |
| [W51-cake-zero-not-sent](tc-write/W51-cake-zero-not-sent/) | *no patch:* needs a class-wide rule for an explicit 0 (shows on `change`) | - |
| [W52-dualpi2-alpha-nan](tc-write/W52-dualpi2-alpha-nan/) | lib: reject NaN in get_float_min_max() | +1/-1 |
| [W53-dualpi2-max-rtt-wraps](tc-write/W53-dualpi2-max-rtt-wraps/) | tc: dualpi2: reject a typical_rtt whose max_rtt does not fit | +7/-3 |
| [W54-dualpi2-step-thresh](tc-write/W54-dualpi2-step-thresh/) | *no patch:* a bare number meaning time is documented; the 0 is W51's class | - |
| [W55-percent-empty-number](tc-write/W55-percent-empty-number/) | tc: parse_percent: reject a percentage with no number | +2/-0 |
| [W56-red-default-burst-32bit](tc-write/W56-red-default-burst-32bit/) | tc: red, gred: compute the default burst in 64 bits | +2/-2 |
| [W57-red-limit-min-max-unchecked](tc-write/W57-red-limit-min-max-unchecked/) | *no patch:* the kernel accepts both; refusing changes accepted behaviour | - |
| [W58-choke-avpkt-zero](tc-write/W58-choke-avpkt-zero/) | tc: choke: reject avpkt 0 | +1/-1 |
| [W59-sfb-max-target-32bit](tc-write/W59-sfb-max-target-32bit/) | tc: sfb: derive max and target in 64 bits | +8/-5 |
| [W60-plug-last-action-wins](tc-write/W60-plug-last-action-wins/) | *no patch:* the kernel takes one action per message; an error refuses commands that install today | - |
| [W62-cake-literal-backslash-n](tc-write/W62-cake-literal-backslash-n/) | tc: cake: end the overhead and mpu range errors with a newline | +2/-2 |
| [W63-cake-overhead-narrowed](tc-write/W63-cake-overhead-narrowed/) | tc: cake: range-check overhead and mpu before narrowing to int | +8/-4 |
