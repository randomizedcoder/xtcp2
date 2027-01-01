# Extract the XDR declarations of RFC 1813, from "2.5 Basic Data Types" on.
# A declaration's first line and each member line have fixed shapes; prose at
# the same indentation does not. Comments are dropped before shapes are
# matched and braces counted.
!begun && /^2\.5 Basic Data Types/ { begun = 1; next }
!begun { next }
/^Callaghan, el al/ || /^\f/ || /^RFC 1813 / { next }
{
  line = $0; sub(/^ +/, "", line)
  n = length($0) - length(line)
  clean = line
  gsub(/\/\*([^*]|\*+[^\/*])*\*\//, "", clean)
  sub(/[ \t]+$/, "", clean)
  if (!open) {
    if (n < 6) next
    if (clean ~ /^(typedef +[A-Za-z_0-9]+( +[A-Za-z_0-9]+)* +[A-Za-z_0-9]+(<[^>]*>|\[[^]]*\])?;|const +[A-Za-z_0-9]+ *= *[^;]+;|(enum|struct) +[A-Za-z_0-9]+ *\{|union +[A-Za-z_0-9]+ +switch *\( *[A-Za-z_0-9]+ +[A-Za-z_0-9]+ *\) *\{)$/) {
      open = 1; depth = 0; sawBrace = 0; start = NR; first = 1
    } else next
  }
  if (clean ~ /^$/) next
  if (clean ~ /^[A-Za-z_0-9]+ *= *[^,;()]+[,;]? *$/) { print clean; next }
  if (first) { first = 0; print clean; depth += gsub(/\{/, "{", clean) - gsub(/\}/, "}", clean); sawBrace = (depth > 0); if (!sawBrace) open = 0; next }
  if (!inc && clean !~ /^(\} *;|\} *[A-Za-z_0-9<>[\]]* *;|case +[A-Za-z_0-9]+ *:|default *:|(void|bool|unsigned |unsigned int|int |unsigned hyper|hyper |float|double|string|opaque|[A-Za-z_0-9]+)\** *[A-Za-z_0-9]*(<[^>]*>|(\[[^]]*\])*[A-Za-z_0-9]*)(( +[A-Za-z_0-9<>[\], *]+)? *;| *;)|void *;) *$/) {
    print "not a member at " NR ": " clean > "/dev/stderr"; open = 0; next
  }
  print clean
  inc = (clean ~ /\/\*/ && clean !~ /\*\//)
  no = gsub(/\{/, "{", clean); nc = gsub(/\}/, "}", clean)
  depth += no - nc
  if (no > 0) sawBrace = 1
  if (!inc && ((sawBrace && depth == 0) || !sawBrace)) open = 0
}
END { if (open) print "still open from " start > "/dev/stderr"; if (!begun) print "heading not found" > "/dev/stderr" }
