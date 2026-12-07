# nix/checks/no-write-encoders.nix
#
# The daemons, xtcp2 and go-link-monitor, must not be able to build a netlink
# mutation: goip's write verbs and pkg/xtcpnl's write builders compile only
# with the goip_write tag, which cmd/goip and cmd/goip-parity alone carry, and
# gotc's tc write builder only with gotc_write, which no daemon carries, and
# gobridge's link, mst, vlan, vni and fdb writes only with gobridge_write, which
# neither does.
#
# One exemption: a build with the `treatment` tag embeds the route treatment
# actuator (internal/goip/actuate), which encodes routes and rules. It may
# carry exactly the route and rule builders (treatmentFiles, treatmentSyms)
# and nothing else of the write set. go-link-monitor and the slim xtcp2
# flavors build without the tag and get no exemption.
#
# Three proofs, each with its positive control so the check cannot pass by
# testing nothing:
#
#   files    `go list -deps` of each daemon, with the tags its binary was
#            built with, names no write file of internal/goip, pkg/xtcpnl or
#            pkg/nlparity, bar treatmentFiles under `treatment` (which must
#            all be named, or the list is stale). The same listing with
#            goip_write, gotc_write or gobridge_write must name more (for
#            gobridge_write, pkg/xtcpnl's xtcpnl_bridge_write.go), and so
#            must cmd/gobridge's with gobridge_write.
#   symbols  `go tool nm` on xtcp2-debug (unstripped, treatment) and
#            go-link-monitor finds no write builder, no Encode*InfoData and
#            no goip write arm, bar treatmentSyms under `treatment`. goip,
#            built with goip_write, must have BuildWriteRequest; the default
#            gobridge, built without gobridge_write, must not. The slim
#            xtcp2 is stripped, so it gets the files and no_exec proofs only.
#   no_exec  no package in either daemon's deps imports os/exec, bar the
#            third-party ones in execAllowed: the daemons never run a
#            program, and a new importer has to be argued for here.
#
{
  pkgs,
  lib,
  vendoredSource,
  binaries,
  linkmonitor,
}:

let
  versions = import ../versions.nix { inherit pkgs; };

  daemons = [
    {
      name = "xtcp2";
      pkg = "./cmd/xtcp2";
      bin = "${binaries.xtcp2-debug}/bin/xtcp2";
      nm = true;
    }
    {
      name = "xtcp2-min";
      pkg = "./cmd/xtcp2";
      bin = "${binaries.xtcp2-min}/bin/xtcp2";
      nm = false;
    }
    {
      name = "go-link-monitor";
      pkg = "./cmd/go-link-monitor";
      bin = "${linkmonitor}/bin/go-link-monitor";
      nm = true;
    }
  ];

  # What `treatment` may compile and link of the write set: the route and rule
  # builders internal/goip/actuate uses, and the BuildWriteRequest gate under
  # them. Link, address, nsid, genl and xfrm writes stay goip_write-only.
  treatmentFiles = map (f: "github.com/randomizedcoder/xtcp2/pkg/xtcpnl/${f}") [
    "xtcpnl_route_write.go"
    "xtcpnl_rule_write.go"
    "xtcpnl_write_request.go"
  ];
  treatmentSyms = "pkg/xtcpnl[.](BuildWriteRequest|BuildRouteWriteRequest|BuildRuleWriteRequest)$";

  # The files goip_write, gotc_write and gobridge_write gate, in the packages
  # that hold them.
  writePkgs = "^github.com/randomizedcoder/xtcp2/(internal/goip|internal/gotc|internal/gobridge|pkg/xtcpnl|pkg/nlparity)$";
  # gotc's write files are not named *_write (qwrite.go, qw_htb.go, fwrite.go,
  # fw_u32.go, awrite.go, aw_police.go, aw_tunnel_key.go, act_parse.go,
  # cbpf.go, inet.go, units.go), so they are matched by name;
  # the gotc control in the script fails when a gotc_write file in
  # internal/gotc falls outside gotcWriteFiles, or any other file inside it.
  gotcWriteFiles = "^(qwrite|fwrite|awrite|qw_[a-z0-9_]+|fw_[a-z0-9_]+|aw_[a-z0-9_]+|act_parse|cbpf|inet|units)[.]go$";
  # gobridge's write files are all named *_write.go; the gobridge control in
  # the script fails when the tag and the name disagree.
  writeFiles = "${gotcWriteFiles}|(_write[a-z0-9_]*|_flush|_restore|link_property|stats_set)[.]go$";

  # minio-go's process credential provider (the s3parquet destination) runs
  # credential_process from an AWS config; xtcp2 builds static credentials
  # (credentials.NewStaticV4), so that provider is never constructed.
  execAllowed = [ "github.com/minio/minio-go/v7/pkg/credentials" ];

  writeSyms = lib.concatStringsSep "|" [
    "pkg/xtcpnl\\.Build[A-Za-z]*WriteRequest"
    "pkg/xtcpnl\\.BuildSetNsidRequest"
    "pkg/xtcpnl\\.Encode[A-Za-z0-9]*InfoData"
    "internal/goip\\.(linkWrite|routeWrite|addrWrite)$"
  ];
in
pkgs.runCommand "xtcp2-no-write-encoders"
  {
    nativeBuildInputs = [ versions.go ];
    inherit vendoredSource;
  }
  ''
    cp -r $vendoredSource ./xtcp2 && chmod -R +w ./xtcp2
    cd ./xtcp2
    export HOME=$(mktemp -d) GOTOOLCHAIN=local GOFLAGS=-mod=vendor CGO_ENABLED=0
    export GOCACHE=$TMPDIR/go-cache
    fail=0

    tags_of() {
      go version -m "$1" | sed -n 's/^[[:space:]]*build[[:space:]]*-tags=//p'
    }
    # write_files PKG TAGS: the write files in PKG's deps under TAGS.
    write_files() {
      go list -deps -tags "$2" -f '{{.ImportPath}} {{join .GoFiles " "}}' "$1" \
        | awk -v p='${writePkgs}' -v f='${writeFiles}' \
            '$1 ~ p { for (i = 2; i <= NF; i++) if ($i ~ f) print $1 "/" $i }'
    }

    # gotcWriteFiles is complete and exact: every non-test file of
    # internal/gotc that carries gotc_write matches writeFiles, and no other.
    for f in internal/gotc/*.go; do
      case $f in *_test.go) continue ;; esac
      b=''${f##*/}
      want=0; grep -qx '//go:build gotc_write' "$f" && want=1
      got=0; printf '%s\n' "$b" | grep -qE '${writeFiles}' && got=1
      if [ "$want" != "$got" ]; then
        echo "FAIL: internal/gotc/$b: gotc_write tag $want, writeFiles match $got; gotcWriteFiles is stale"; fail=1
      fi
    done

    # internal/gobridge likewise: a file carries gobridge_write exactly when
    # its name matches writeFiles (write_off.go, the untagged stub, does not).
    for f in internal/gobridge/*.go; do
      case $f in *_test.go) continue ;; esac
      b=''${f##*/}
      want=0; grep -qx '//go:build gobridge_write' "$f" && want=1
      got=0; printf '%s\n' "$b" | grep -qE '${writeFiles}' && got=1
      if [ "$want" != "$got" ]; then
        echo "FAIL: internal/gobridge/$b: gobridge_write tag $want, writeFiles match $got; name it *_write.go or drop the tag"; fail=1
      fi
    done

    # has_tag TAGS TAG: TAGS (comma-separated, as go version -m prints them)
    # includes TAG.
    has_tag() {
      case ",$1," in *",$2,"*) return 0 ;; esac
      return 1
    }

    ${lib.concatMapStrings (d: ''
      t=$(tags_of ${d.bin})
      all=$(write_files ${d.pkg} "$t")
      w=$all
      if has_tag "$t" treatment; then
        w=$(printf '%s\n' "$all" | grep -vxF ${
          lib.concatMapStringsSep " " (f: "-e ${f}") treatmentFiles
        } || true)
        for f in ${lib.concatStringsSep " " treatmentFiles}; do
          printf '%s\n' "$all" | grep -qxF "$f" \
            || { echo "FAIL: ${d.name} (tags: $t) does not compile $f; treatmentFiles is stale"; fail=1; }
        done
      fi
      if [ -n "$w" ]; then
        echo "FAIL: ${d.name} (tags: $t) compiles write files:"; echo "$w"; fail=1
      fi
      if [ "$(write_files ${d.pkg} "''${t:+$t,}goip_write" | wc -l)" -le "$(printf '%s' "$all" | grep -c . || true)" ]; then
        echo "FAIL: ${d.name} with goip_write names no further write file; the pattern is stale"; fail=1
      fi
      if [ "$(write_files ${d.pkg} "''${t:+$t,}gotc_write" | wc -l)" -le "$(printf '%s' "$all" | grep -c . || true)" ]; then
        echo "FAIL: ${d.name} with gotc_write names no further write file; the pattern is stale"; fail=1
      fi
      if [ "$(write_files ${d.pkg} "''${t:+$t,}gobridge_write" | wc -l)" -le "$(printf '%s' "$all" | grep -c . || true)" ]; then
        echo "FAIL: ${d.name} with gobridge_write names no further write file; the pattern is stale"; fail=1
      fi

      ${lib.optionalString d.nm ''
        s=$(go tool nm ${d.bin} | grep -E '${writeSyms}' || true)
        if has_tag "$t" treatment; then
          s=$(printf '%s\n' "$s" | grep -vE '${treatmentSyms}' || true)
        fi
        if [ -n "$s" ]; then
          echo "FAIL: ${d.name} links write encoders:"; echo "$s"; fail=1
        fi
      ''}

      e=$(go list -deps -tags "$t" -f '{{.ImportPath}} {{join .Imports " "}}' ${d.pkg} \
        | awk '{ for (i = 2; i <= NF; i++) if ($i == "os/exec") print $1 }' \
        | grep -vxF ${lib.concatMapStringsSep " " (p: "-e ${p}") execAllowed} || true)
      if [ -n "$e" ]; then
        echo "FAIL: ${d.name} (tags: $t) imports os/exec in:"; echo "$e"; fail=1
      fi
    '') daemons}

    if [ -z "$(go tool nm ${binaries.byVariant.debug.goip}/bin/goip | grep -E 'pkg/xtcpnl[.]BuildWriteRequest$' || true)" ]; then
      echo "FAIL: goip lacks xtcpnl.BuildWriteRequest; goip_write is not wired"; fail=1
    fi

    # gobridge's control: with gobridge_write, cmd/gobridge compiles more write
    # files than without (send_write.go at least), so the pattern sees them.
    if [ "$(write_files ./cmd/gobridge gobridge_write | wc -l)" -le "$(write_files ./cmd/gobridge "" | wc -l)" ]; then
      echo "FAIL: gobridge with gobridge_write names no further write file; the pattern is stale"; fail=1
    fi
    if [ -n "$(go tool nm ${binaries.byVariant.debug.gobridge}/bin/gobridge | grep -E '${writeSyms}' || true)" ]; then
      echo "FAIL: the default gobridge links a write builder; gobridge_write leaked into its tags"; fail=1
    fi

    [ "$fail" = 0 ] || exit 1
    echo "ok: ${
      lib.concatMapStringsSep " " (d: d.name) daemons
    } carry no write encoders (bar treatment's route and rule builders) and no unlisted os/exec; goip has them; the default gobridge does not" > $out
  ''
