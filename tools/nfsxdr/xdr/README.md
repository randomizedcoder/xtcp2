# The wire definitions the walker follows

XDR is not self-describing, so `tools/nfsxdr` walks a message by a
definition of its type. These are those definitions, in the RPC
language of RFC 4506 section 6, each from where the protocol's
authors wrote it down.

| File | Of | From |
| --- | --- | --- |
| `nfs4.x` | NFSv4.1 (all of NFSv4.0's operations too) and its callbacks | RFC 5662, whole, as the RFC marks it |
| `nfs3.x` | NFSv3 | RFC 1813, extracted |
| `mount3.x` | The mount protocol, version 3 | RFC 1813, Appendix I, copied by hand |
| `nlm4.x` | The Network Lock Manager, version 4 | the kernel's `Documentation/sunrpc/xdr/nlm4.x` |
| `portmap.x` | The port mapper, version 2 | RFC 1833, section 3.1, copied by hand |
| `statd.x` | The Network Status Monitor | the kernel's `fs/lockd/mon.c` |

The tests over the capture corpus in `tools/nfsreplay` are the check on
all of them: every call and every reply in `pkg/nfswire/testdata` whose
program bytes are in the clear has to be walked to its last byte by
these definitions, or the walk fails naming the byte where a definition
and the wire disagree. Two kinds are not program bytes and are left
alone: a payload under the RPCSEC_GSS privacy service, which is
encrypted, and the tokens of a context exchange, which the kernel sends
as the arguments of a NULL call.

## Regenerating an extracted file

`extract-rfc1813.awk` pulls the declarations out of the text of RFC
1813: a declaration is recognised by the shape of its first line and of
each member's, since the RFC prints its language at the same indentation
as its prose.

    curl -s https://www.rfc-editor.org/rfc/rfc1813.txt \
      | awk -f extract-rfc1813.awk \
      | awk '/^struct mountres3_ok \{/ { exit } { print }'

and the result replaces the body of `nfs3.x`, below its header and the
three size constants.

RFC 5662 marks every line of its language with `///`:

    curl -s https://www.rfc-editor.org/rfc/rfc5662.txt \
      | awk '/^   \/\/\/ /{sub(/^   \/\/\/ ?/,""); print} /^   \/\/\/$/{print ""}'

and the result is the body of `nfs4.x`, below its header.

The files the RFCs write in are not changed beyond what their headers
say; a correction to one is a deliberate edit, recorded there.
