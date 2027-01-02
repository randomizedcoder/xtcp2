//go:build dest_nats

package xtcp

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	nats "github.com/nats-io/nats.go"
)

const (
	// Negative means retry forever; a positive limit closes the connection for good.
	natsReconnectsCst = -1
	natsTimeoutCst    = 1 * time.Second
)

// natsPublisher captures the surface of *nats.Conn that natsDest
// actually calls. Lifting it to an interface lets the destination's
// Send/Close paths run against an in-process fake without a real
// NATS server — see destinations_nats_test.go. *nats.Conn satisfies
// this interface via its concrete methods.
type natsPublisher interface {
	Publish(subj string, data []byte) error
	FlushTimeout(timeout time.Duration) error
	Close()
}

// natsDest publishes each marshaled record to a NATS subject.
type natsDest struct {
	x      *XTCP
	client natsPublisher
}

// newNATSConnFn is the factory tests swap to inject a fake
// natsPublisher without dialing a real NATS server. Production
// callers leave this at the default (newNATSConnReal).
var newNATSConnFn = newNATSConnReal

// newNATSConnReal is the production factory: opens a real *nats.Conn
// via nats.Options.Connect with the canonical retry config.
func newNATSConnReal(opts nats.Options) (natsPublisher, error) {
	return opts.Connect()
}

func newNATSDest(_ context.Context, x *XTCP) (Destination, error) {
	addr := strings.Replace(x.config.Dest, "nats:", "", 1)
	if x.debugLevel > 10 {
		log.Println("config.Topic:", x.config.Topic)
		log.Println("config.Dest:", x.config.Dest)
		log.Println("nats addr:", addr)
	}
	opts := nats.Options{
		Url:                  addr,
		AllowReconnect:       true,
		MaxReconnect:         natsReconnectsCst,
		ReconnectWait:        2 * time.Second,
		ReconnectJitter:      100 * time.Millisecond,
		RetryOnFailedConnect: true,
		Timeout:              natsTimeoutCst,
	}
	client, err := newNATSConnFn(opts)
	if err != nil {
		return nil, fmt.Errorf("newNATSDest opts.Connect: %w", err)
	}
	return &natsDest{x: x, client: client}, nil
}

// Send hands the record to sendViaPublisher, which owns the timing, metrics
// and debug-log boilerplate shared with the nsq and valkey sinks. The timeout
// is 0 because nats.Conn.Publish only buffers — it takes no context and
// returns without a round-trip, so a deadline here would bound nothing. Close
// is where the wire round-trip happens (FlushTimeout).
func (d *natsDest) Send(ctx context.Context, b *[]byte) (int, error) {
	return sendViaPublisher(ctx, d.x, "destNATS", 0,
		func(_ context.Context, topic string, body []byte) error {
			return d.client.Publish(topic, body)
		}, b)
}

func (d *natsDest) Close() error {
	if d.client != nil {
		// NATS Publish is fire-and-forget — bytes are buffered in the
		// client and sent asynchronously. Close drains the buffer but
		// does NOT wait for the broker to confirm receipt. FlushTimeout
		// performs a round-trip to the server and returns when the
		// internal reply arrives, ensuring buffered publishes have
		// actually crossed the wire before we tear the connection down.
		// Mirrors the destKafka Close fix in bug 28.
		if err := d.client.FlushTimeout(5 * time.Second); err != nil {
			d.x.pC.WithLabelValues("destNATS", "FlushOnClose", "error").Inc()
			if d.x.debugLevel > 10 {
				log.Printf("destNATS Flush on Close: %v", err)
			}
		}
		d.client.Close()
	}
	return nil
}

func init() {
	RegisterDestination("nats", newNATSDest)
	RegisterLibraryDefaultDest("nats", "nats:nats:4222")
}
