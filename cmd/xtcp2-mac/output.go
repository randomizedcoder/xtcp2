package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"text/tabwriter"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp"
)

// pollMeta describes one poll: when, on which machine, and what the kernel
// bracketed the reply with. It leads every JSON line and the summary table.
type pollMeta struct {
	Time      time.Time      `json:"ts"`
	Poll      int            `json:"poll"`
	Host      hostMeta       `json:"host"`
	Header    bsdtcp.Xinpgen `json:"gen"`
	Trailer   bsdtcp.Xinpgen `json:"-"`
	Replay    bool           `json:"replay"`
	Bytes     int            `json:"bytes"`
	Frequency time.Duration  `json:"-"` // for the summary header only
}

// writeJSONL writes one JSON object per socket: the poll metadata, then the
// socket under "socket". One line per socket keeps `jq -c` and ClickHouse's
// JSONEachRow happy, and means a 10k-socket poll streams rather than builds.
func writeJSONL(w io.Writer, pm pollMeta, sockets []bsdtcp.Socket) error {
	enc := json.NewEncoder(w)
	for i := range sockets {
		if err := enc.Encode(struct {
			pollMeta
			Socket bsdtcp.Socket `json:"socket"`
		}{pm, sockets[i]}); err != nil {
			return err
		}
	}
	return nil
}

// writeSummary prints a netstat-like table per poll, plus a state histogram.
// Units are raw kernel units (bytes, ticks) so the numbers can be compared
// against `netstat -anv -p tcp` line for line; the conversions into Linux
// tcp_info units are the mapper's job, not the probe's.
func writeSummary(w io.Writer, pm pollMeta, sockets []bsdtcp.Socket) error {
	var hz string
	if pm.Host.Hz > 0 {
		hz = fmt.Sprintf("%d", pm.Host.Hz)
	} else {
		hz = "?"
	}
	_, err := fmt.Fprintf(w, "poll %d @ %s  host %s  kernel %s (macOS %s)  hz %s  bytes %d  %s\n",
		pm.Poll, pm.Time.Format(time.RFC3339), pm.Host.Hostname, pm.Host.KernelVersion, pm.Host.OSVersion, hz,
		pm.Bytes, pcbSummary(len(sockets), pm.Header.Count))
	if err != nil {
		return err
	}

	tw := tabwriter.NewWriter(w, 0, 8, 2, ' ', tabwriter.AlignRight|tabwriter.TabIndent)
	fmt.Fprintln(tw, "STATE\tLOCAL\tREMOTE\tRXQ\tTXQ\tSRTT(us)\tRTTVAR(us)\tRTO(us)\tCWND\tSSTHRESH\tMSS\tSND_WND\tRCV_SCALE\tUID\tPID\tTOS\t")
	var hist [11]int
	for i := range sockets {
		s := &sockets[i]
		state := "-"
		var srtt, rttvar, rto, cwnd, ssthresh, mss, sndwnd, rcvscale string
		if s.TCP != nil {
			state = s.StateName()
			if s.TCP.State >= 0 && int(s.TCP.State) < len(hist) {
				hist[s.TCP.State]++
			}
			srtt = fmt.Sprintf("%d", bsdtcp.SrttMicros(s.TCP.Srtt))
			rttvar = fmt.Sprintf("%d", bsdtcp.RttvarMicros(s.TCP.Rttvar))
			rto = fmt.Sprintf("%d", bsdtcp.TcpTimestampMicros(s.TCP.Rxtcur))
			cwnd = fmt.Sprintf("%d", s.TCP.SndCwnd)
			ssthresh = fmt.Sprintf("%d", s.TCP.SndSsthresh)
			mss = fmt.Sprintf("%d", s.TCP.MaxSeg)
			sndwnd = fmt.Sprintf("%d", s.TCP.SndWnd)
			rcvscale = fmt.Sprintf("%d", s.TCP.RcvScale)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t\n",
			state, addrPort(s.LocalAddr, s.LocalPort), addrPort(s.RemoteAddr, s.RemotePort),
			s.RecvQ(), s.SendQ(), srtt, rttvar, rto, cwnd, ssthresh, mss, sndwnd, rcvscale,
			s.UID, s.LastPID, s.TOS)
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	if _, err := fmt.Fprintf(w, "states: %d sockets", len(sockets)); err != nil {
		return err
	}
	for st, n := range hist {
		if n > 0 {
			if _, err := fmt.Fprintf(w, "  %s=%d", bsdtcp.StateName(int32(st)), n); err != nil {
				return err
			}
		}
	}
	_, err = fmt.Fprintln(w)
	return err
}

// addrPort formats local:port with v6 addresses in brackets.
func addrPort(ip net.IP, port uint16) string {
	if ip == nil {
		return fmt.Sprintf("*:%d", port)
	}
	if ip.To4() != nil {
		return fmt.Sprintf("%s:%d", ip, port)
	}
	return fmt.Sprintf("[%s]:%d", ip, port)
}
