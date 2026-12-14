#!/bin/sh
# probe.sh IP : IP is an ip binary. Needs root in the initial user namespace (seg6 genl is GENL_ADMIN_PERM)
# and CONFIG_IPV6_SEG6_HMAC. Each row: set key 3 to a 16-character secret, then set it again with a secret
# of LEN characters on stdin. Result: "rc N: " then the length of key 3's secret as shown, or "no key".
IP=$1 bad=0
sec() { head -c "$1" /dev/zero | tr '\0' a; echo; }
row() { # description, expected, LEN, [algo]
	d=$1 e=$2 len=$3 alg=${4:-sha1}
	echo | $IP sr hmac set 3 sha1 >/dev/null 2>&1
	sec 16 | $IP sr hmac set 3 sha1 >/dev/null 2>&1
	sec "$len" | $IP sr hmac set 3 "$alg" >/dev/null 2>&1; rc=$?
	s=$($IP sr hmac show 2>/dev/null | sed -n 's/^hmac 3 .*secret "\(.*\)"$/\1/p')
	if $IP sr hmac show 2>/dev/null | grep -q '^hmac 3 '; then got="rc $rc: ${#s}"; else got="rc $rc: no key"; fi
	[ "$got" = "$e" ] && v="ok  " || { v=FAIL; bad=$((bad + 1)); }
	printf '%s %-52s expected [%s] got [%s]\n' "$v" "$d" "$e" "$got"
}
row "positive: 1 character"                          "rc 0: 1"      1
row "positive: 20 characters, sha256"                "rc 0: 20"     20 sha256
row "boundary: 63 characters"                        "rc 0: 63"     63
row "boundary: 64 characters, the kernel's maximum"  "rc 0: 64"     64
row "boundary: 65, key unchanged"                    "rc 1: 16"     65
row "negative: 255, key unchanged"                   "rc 1: 16"     255
row "boundary: 256 (length wraps to 0), key unchanged"   "rc 1: 16" 256
row "boundary: 257 (length wraps to 1), key unchanged"   "rc 1: 16" 257
row "negative: 300 (length wraps to 44), key unchanged"  "rc 1: 16" 300
row "boundary: 320 (length wraps to 64), key unchanged"  "rc 1: 16" 320
row "negative: 512 (length wraps to 0), key unchanged"   "rc 1: 16" 512
row "corner: blank deletes the key (documented)"     "rc 0: no key" 0
echo "$bad failed"
