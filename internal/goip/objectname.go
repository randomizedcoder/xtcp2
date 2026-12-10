package goip

import (
	"errors"
	"fmt"
)

// ErrNoObject is ObjectOf's answer for an argv whose options leave no object
// word: `ip -batch FILE`, `ip -V`, or nothing at all.
var ErrNoObject = errors.New("no object")

// ObjectOf names the object an `ip` argv (without the program name) runs,
// resolved exactly as goip resolves it: the global options are parsed with
// ip's rules (parseOptions), and the first word after them is matched against
// the object table in ip's order (lookupObject), so `-6 a show`, `addr show`
// and `address show` all name "address". An alias names the object it
// aliases: `tcpmetrics` is "tcp_metrics", `tunl` is "tunnel".
//
// It is for tools that count rows and captures by object
// (tools/goipcov); it runs nothing.
func ObjectOf(args []string) (string, error) {
	_, rest, err := parseOptions(args)
	if err != nil {
		return "", err
	}
	if len(rest) == 0 {
		return "", ErrNoObject
	}
	i := objectIndex(rest[0])
	if i < 0 {
		return "", fmt.Errorf("%q: %w", rest[0], ErrUnknownObject)
	}
	return objects[i].canonical(), nil
}

// ObjectNames is every object goip implements, by canonical name, in ip's
// table order, each once: aliases are folded into the object they alias.
func ObjectNames() []string {
	var out []string
	for i := range objects {
		o := &objects[i]
		if o.run == nil || o.aliasOf != "" {
			continue
		}
		out = append(out, o.name)
	}
	return out
}
