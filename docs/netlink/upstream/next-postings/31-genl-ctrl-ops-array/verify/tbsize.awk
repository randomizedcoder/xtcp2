# Report parse_rtattr*(tb, MAX, ...) calls where tb was declared with exactly MAX elements.
FNR == 1 { delete size }
{
	line = $0
	while (match(line, /struct (rtattr|nlattr) \*[A-Za-z_0-9]+\[[^]]+\]/)) {
		d = substr(line, RSTART, RLENGTH)
		n = d; sub(/^struct [a-z]+ \*/, "", n); sub(/\[.*/, "", n)
		s = d; sub(/^[^[]*\[/, "", s); sub(/\]$/, "", s); gsub(/[ \t]/, "", s)
		size[n] = s
		line = substr(line, RSTART + RLENGTH)
	}
	if (match($0, /parse_rtattr[a-z_]*\([A-Za-z_0-9]+, *[^,]+,/)) {
		c = substr($0, RSTART, RLENGTH)
		sub(/^[^(]*\(/, "", c); sub(/,$/, "", c)
		n = c; sub(/,.*/, "", n)
		m = c; sub(/^[^,]*,/, "", m); gsub(/[ \t]/, "", m)
		total++
		if (n in size) { known++; if (size[n] == m) printf "%s:%d: %s[%s] parsed with max %s\n", FILENAME, FNR, n, size[n], m }
	}
}
END { printf "calls=%d with-known-array=%d\n", total, known > "/dev/stderr" }
