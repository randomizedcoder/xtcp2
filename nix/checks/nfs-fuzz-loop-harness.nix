# nix/checks/nfs-fuzz-loop-harness.nix
#
# Hermetic check for the crasher-collection loop (nix/kernel/nfs-fuzz.nix,
# N4-T02) with a shell stand-in for the guest: no kernel, no VM boots. The
# stub launcher answers NFS_FUZZ_CASE with a canned serial log in the shapes
# the fuzz kernel prints, varying what one real boot varies from the next
# (the printk timestamp, the symbol offsets), so the rows exercise what the
# loop must do with each outcome: classify it, record each crash signature
# once, boot the next run after a panic, cut off a hang, and fail loudly
# when a run is not what its table row expects. The real guest is covered by
# checks.vm-nfs-fuzz-loop.
{ pkgs, lib, nfsFuzzLoop }:

let
  # The guest, as a script: one boot per call, its serial text on stdout.
  stubLauncher = pkgs.writeShellApplication {
    name = "nfs-fuzz-stub-launcher";
    text = ''
      tick=$((SECONDS * 100000 + $$))
      stamp() { printf '[%5d.%06d][  T137] ' "$((tick % 100))" "$((tick % 1000000))"; }
      # kasan TYPE FUNCTION: the first line of a KASAN report, at an
      # offset that differs from the last boot's.
      kasan() {
        stamp
        printf 'BUG: KASAN: %s in %s+0x%x/0xfc0 [nfs_fuzz_repro]\n' "$1" "$2" "$((tick % 4096))"
      }
      pass() { echo 'NFS_FUZZ_REPRO_PASS'; }
      # What the guest's init records through /dev/kmsg, so every serial
      # log, crashed or not, starts with the same identification.
      stamp; echo 'kernel_config_sha256=55e1c0a7b7d0e2e3b0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f607'
      case "''${NFS_FUZZ_CASE:-uaf}" in
        uaf) kasan slab-use-after-free nfs_fuzz_repro_init; pass ;;
        oob) kasan slab-out-of-bounds nfs_fuzz_repro_init; pass ;;
        # A NULL read under DEBUG_PAGEALLOC: a #GP, no KASAN report
        # before it, at an offset that differs from the last boot's.
        oops)
          stamp; echo 'NFS_FUZZ_REPRO_START case=oops'
          stamp; echo 'Oops: general protection fault, kernel NULL pointer dereference 0x0: 0000 [#1] SMP DEBUG_PAGEALLOC KASAN NOPTI'
          stamp; printf 'RIP: 0010:nfs_fuzz_repro_init+0x%x/0xfc0 [nfs_fuzz_repro]\n' "$((tick % 4096))"
          stamp; echo 'Call Trace:'
          stamp; echo 'NFS_FUZZ_INSMOD_RC=139'
          ;;
        panic) stamp; echo 'Kernel panic - not syncing: NFS_FUZZ_REPRO_PANIC' ;;
        # A page fault on a heap address: what one boot's differs from the
        # next's by is the address, and nothing else.
        fault)
          stamp; printf 'BUG: unable to handle page fault for address: ffff8881%08x\n' "$((tick % 4294967296))"
          stamp; echo 'Oops: 0000 [#1] PREEMPT SMP NOPTI'
          ;;
        hang) sleep 60 ;;
        clean) pass ;;
        *) echo "stub: unknown case ''${NFS_FUZZ_CASE:-}" >&2; exit 2 ;;
      esac
    '';
  };

  table =
    name: rows:
    pkgs.writeText "nfs-fuzz-loop-${name}.tsv" (lib.concatMapStrings (r: "${r}\n") rows);

  rows = [
    {
      id = "table";
      category = "positive";
      description = "the repo's case table: every run as its row expects, five crash runs into four records (the repeated uaf counted twice), the run after the panic boots";
      # null: the loop's own default, the table the app runs.
      table = null;
      budget = "2s";
      wantRc = 0;
      want = "NFS_FUZZ_LOOP_DONE runs=7 crash_runs=5 unique=4";
      check = ''
        [ "$(ls "$ev/crashes" | wc -l)" -eq 4 ] \
          && [ "$(cat "$ev"/crashes/bug-kasan-slab-use-after-free-in-*/count)" -eq 2 ] \
          && [ "$(sed -n 3p "$ev"/crashes/bug-kasan-slab-use-after-free-in-*/info.txt)" = first_run=1 ] \
          && [ "$(sed -n 4p "$ev"/crashes/bug-kasan-slab-use-after-free-in-*/info.txt)" = "$pass_sha" ] \
          && [ "$(grep -c . "$ev/index.tsv")" -eq 8 ] \
          && [ "$(sed -n 7p "$ev/index.tsv" | cut -f1-5)" = $'6\thang\ttimeout\ttimeout\t124' ] \
          && [ "$(sed -n 6p "$ev/index.tsv" | cut -f3-4)" = $'oops\toops' ] \
          && [ "$(cat "$ev/runs/03-uaf/summary.txt")" = "run=3 case=uaf outcome=kasan" ] \
          && [ -s "$ev/runs/03-uaf/serial.log" ] && [ ! -e "$ev/runs/03-uaf/serial.raw" ] \
          && grep -q 'kernel_config_sha256=55e1c0a7' "$ev/crashes/kernel-panic-not-syncing-nfs-fuzz-repro-panic/serial.log"
      '';
    }
    {
      id = "panic-first";
      category = "corner";
      description = "a panic in the first run is recorded and the loop boots the second";
      table = table "panic-first" [ "panic	panic" "clean	ok" ];
      budget = "5s";
      wantRc = 0;
      want = "NFS_FUZZ_LOOP_PASS runs=2 unique=1";
      check = ''
        [ "$(cat "$ev/runs/02-clean/summary.txt")" = "run=2 case=clean outcome=ok" ] \
          && [ "$(sed -n 2p "$ev/index.tsv" | cut -f1-5)" = $'1\tpanic\tpanic\tpanic\t0' ]
      '';
    }
    {
      id = "distinct";
      category = "boundary";
      description = "a table with no repeated crash passes: two crash runs, two records";
      table = table "distinct" [ "uaf	kasan" "oob	kasan" ];
      budget = "5s";
      wantRc = 0;
      want = "NFS_FUZZ_LOOP_DONE runs=2 crash_runs=2 unique=2";
      check = ''[ "$(ls "$ev/crashes" | wc -l)" -eq 2 ]'';
    }
    {
      id = "addresses";
      category = "corner";
      description = "two boots of one fault at different addresses are one crash record, counted twice";
      table = table "addresses" [ "fault	oops" "fault	oops" ];
      budget = "5s";
      wantRc = 0;
      want = "NFS_FUZZ_LOOP_DONE runs=2 crash_runs=2 unique=1";
      check = ''
        [ "$(ls "$ev/crashes")" = bug-unable-to-handle-page-fault-for-address-0xn ] \
          && [ "$(cat "$ev"/crashes/bug-unable-to-handle-page-fault-for-address-0xn/count)" -eq 2 ]
      '';
    }
    {
      id = "hang";
      category = "boundary";
      description = "a hung guest is cut off by the run budget and recorded as a timeout";
      table = table "hang" [ "hang	timeout" "clean	ok" ];
      budget = "1s";
      wantRc = 0;
      want = "NFS_FUZZ_LOOP_PASS runs=2 unique=0";
      check = ''[ "$(cat "$ev/runs/01-hang/summary.txt")" = "run=1 case=hang outcome=timeout" ]'';
    }
    {
      id = "off-expectation";
      category = "negative";
      description = "a run whose outcome is not its row's expectation fails the loop, by run, case and both outcomes";
      table = table "off-expectation" [ "clean	kasan" ];
      budget = "5s";
      wantRc = 1;
      want = "NFS_FUZZ_LOOP_FAIL: run=1 case=clean expected=kasan got=ok";
      check = ''! grep -q NFS_FUZZ_LOOP_PASS "$out_file"'';
    }
    {
      id = "unknown";
      category = "negative";
      description = "a guest that printed nothing classifiable is not a pass";
      table = table "unknown" [ "bogus	ok" ];
      budget = "5s";
      wantRc = 1;
      want = "NFS_FUZZ_LOOP_FAIL: run=1 case=bogus expected=ok got=unknown";
      check = ''! grep -q NFS_FUZZ_LOOP_PASS "$out_file"'';
    }
  ];
in
pkgs.runCommand "xtcp2-nfs-fuzz-loop-harness"
  {
    nativeBuildInputs = with pkgs; [
      coreutils
      gnugrep
    ];
  }
  ''
    fails=0
    # row <category> <description> <table|-> <budget> <want_rc> <want> <assert>
    row() {
      local cat=$1 desc=$2 table=$3 budget=$4 want_rc=$5 want=$6 assert=$7 dir ev out_file rc=0
      dir=$(mktemp -d)
      ev=$dir/evidence
      out_file=$dir/out
      if [ "$table" = - ]; then
        unset NFS_FUZZ_LOOP_CASES
      else
        export NFS_FUZZ_LOOP_CASES=$table
      fi
      QEMU_OPTS='-machine accel=tcg' NFS_FUZZ_LAUNCHER=${stubLauncher}/bin/nfs-fuzz-stub-launcher \
        NFS_FUZZ_RUN_BUDGET=$budget ${nfsFuzzLoop}/bin/nfs-fuzz-loop "$ev" > "$out_file" 2>&1 || rc=$?
      if [ "$rc" -ne "$want_rc" ]; then
        echo "FAIL $cat: $desc: rc=$rc (want $want_rc)"; cat "$out_file"; fails=$((fails + 1))
      elif ! grep -qF -- "$want" "$out_file"; then
        echo "FAIL $cat: $desc: output lacks '$want':"; cat "$out_file"; fails=$((fails + 1))
      elif ! (eval "$assert"); then
        echo "FAIL $cat: $desc: assertion failed: $assert"; cat "$out_file"; fails=$((fails + 1))
      else
        echo "ok   $cat: $desc"
      fi
    }

    pass_sha=kernel_config_sha256=55e1c0a7b7d0e2e3b0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f607
    ${lib.concatMapStrings (row: ''
      row ${
        lib.escapeShellArgs [
          row.category
          row.description
          (if row.table == null then "-" else row.table)
          row.budget
          (toString row.wantRc)
          row.want
        ]
      } ${lib.escapeShellArgs [ row.check ]}
    '') rows}

    # The loop takes the guest from its environment, not from its closure.
    unset NFS_FUZZ_LOOP_CASES
    stub=${stubLauncher}/bin/nfs-fuzz-stub-launcher
    loop=${nfsFuzzLoop}/bin/nfs-fuzz-loop
    rc=0; "$loop" > /dev/null 2>&1 || rc=$?
    if [ "$rc" -ne 2 ]; then
      echo "FAIL negative: no evidence directory: rc=$rc (want 2)"; fails=$((fails + 1))
    else
      echo "ok   negative: no evidence directory: usage error, rc=2"
    fi
    rc=0; "$loop" "$(mktemp -d)" > /dev/null 2>&1 || rc=$?
    if [ "$rc" -ne 1 ]; then
      echo "FAIL negative: QEMU_OPTS unset: rc=$rc (want 1)"; fails=$((fails + 1))
    else
      echo "ok   negative: QEMU_OPTS unset: refused, rc=1"
    fi
    rc=0; QEMU_OPTS='-machine accel=tcg' "$loop" "$(mktemp -d)" > /dev/null 2>&1 || rc=$?
    if [ "$rc" -ne 1 ]; then
      echo "FAIL negative: NFS_FUZZ_LAUNCHER unset: rc=$rc (want 1)"; fails=$((fails + 1))
    else
      echo "ok   negative: NFS_FUZZ_LAUNCHER unset: refused, rc=1"
    fi

    # With no NFS_FUZZ_RUN_BUDGET, the budget follows how the guest runs.
    unset NFS_FUZZ_RUN_BUDGET
    auto_budget=600s
    [ -w /dev/kvm ] && auto_budget=120s
    for spec in 'accel=kvm 120s' 'accel=tcg 600s' "accel=kvm:tcg $auto_budget"; do
      opts=''${spec%% *} want_budget=''${spec##* } rc=0
      dir=$(mktemp -d)
      QEMU_OPTS="-machine $opts" NFS_FUZZ_LAUNCHER=$stub NFS_FUZZ_LOOP_CASES=${table "budget" [ "clean	ok" ]} \
        "$loop" "$dir/evidence" > "$dir/out" 2>&1 || rc=$?
      if [ "$rc" -ne 0 ] || ! grep -qF "NFS_FUZZ_LOOP_RUN run=1 case=clean expected=ok budget=$want_budget" "$dir/out"; then
        echo "FAIL corner: the budget follows how the guest runs ($opts): want budget=$want_budget"; cat "$dir/out"; fails=$((fails + 1))
      else
        echo "ok   corner: the budget follows how the guest runs: $opts, budget=$want_budget"
      fi
    done

    if [ "$fails" -ne 0 ]; then
      echo "FAIL: nfs-fuzz-loop-harness: $fails row(s)"
      exit 1
    fi
    echo "PASS: nfs-fuzz-loop-harness: 13 rows"
    touch "$out"
  ''
