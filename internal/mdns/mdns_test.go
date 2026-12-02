// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package mdns

import (
	"bytes"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeConn is the group as the responder sees it: what others send comes in on in, what it sends
// goes out on out.
type fakeConn struct {
	in     chan inbound
	out    chan outbound
	closed chan struct{}
	once   sync.Once
}

type inbound struct {
	b    []byte
	from *net.UDPAddr
}

type outbound struct {
	m  message
	to *net.UDPAddr
}

func newFake() *fakeConn {
	return &fakeConn{in: make(chan inbound, 8), out: make(chan outbound, 64), closed: make(chan struct{})}
}

func (c *fakeConn) ReadFromUDP(b []byte) (int, *net.UDPAddr, error) {
	select {
	case p := <-c.in:
		return copy(b, p.b), p.from, nil
	case <-c.closed:
		return 0, nil, net.ErrClosed
	}
}

func (c *fakeConn) WriteToUDP(b []byte, to *net.UDPAddr) (int, error) {
	m, err := parse(b)
	if err != nil {
		panic("sent a message it can't read: " + err.Error())
	}
	c.out <- outbound{m, to}
	return len(b), nil
}

func (c *fakeConn) Close() error { c.once.Do(func() { close(c.closed) }); return nil }

// next is the next message sent, within d.
func (c *fakeConn) next(t *testing.T, d time.Duration) outbound {
	t.Helper()
	select {
	case o := <-c.out:
		return o
	case <-time.After(d):
		t.Fatal("nothing sent")
	}
	return outbound{}
}

var (
	ours   = net.IPv4(192, 168, 1, 50).To4()
	theirs = net.IPv4(192, 168, 1, 77).To4()
	peer   = &net.UDPAddr{IP: net.IPv4(192, 168, 1, 9), Port: Port}
)

func query(id uint16, name string, qtype, class uint16) []byte {
	var w writer
	w.header(id, 0, 1, 0, 0, 0)
	w.name(name)
	w.u16(qtype)
	w.u16(class)
	return w.b
}

// running is a responder for host on c, probed and announced (the five messages read), and a stop.
func running(t *testing.T, host string, c *fakeConn) (*Responder, func()) {
	t.Helper()
	var mu sync.Mutex
	r := &Responder{Host: host, Addr: func() net.IP { mu.Lock(); defer mu.Unlock(); return ours },
		Listen: func(net.IP) (PacketConn, error) { return c, nil }, Every: time.Hour}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { r.Run(stop); close(done) }()
	for i := 0; i < probes; i++ {
		o := c.next(t, time.Second)
		if o.m.response || len(o.m.questions) != 1 || o.m.questions[0].qtype != typeANY ||
			o.m.questions[0].class != classIN|unicast || len(o.m.authority) != 1 ||
			!bytes.Equal(o.m.authority[0].data, ours) || o.to.String() != Group.String() {
			t.Fatalf("probe %d: %+v", i, o)
		}
	}
	for i := 0; i < 2; i++ {
		o := c.next(t, 2*time.Second)
		if !o.m.response || len(o.m.answers) != 1 || o.m.answers[0].rtype != typeA ||
			o.m.answers[0].class != classIN|flush || o.m.answers[0].ttl != ttl ||
			len(o.m.additional) != 1 || o.m.additional[0].rtype != typeNSEC {
			t.Fatalf("announcement %d: %+v", i, o.m)
		}
	}
	if r.Name() != strings.ToLower(host)+".local" {
		t.Fatalf("name %q", r.Name())
	}
	return r, func() { close(stop); <-done }
}

func TestProbeAnnounceAnswerGoodbye(t *testing.T) {
	t.Parallel()
	c := newFake()
	r, stop := running(t, "Q2Deck", c)

	// A on the group, a second after the announcement: A with the NSEC after it.
	time.Sleep(1100 * time.Millisecond)
	c.in <- inbound{query(0, "Q2DECK.local.", typeA, classIN), peer}
	o := c.next(t, time.Second)
	if o.to != Group || o.m.id != 0 || len(o.m.questions) != 0 || len(o.m.answers) != 1 ||
		!bytes.Equal(o.m.answers[0].data, ours) || o.m.answers[0].name != "q2deck.local." ||
		len(o.m.additional) != 1 || o.m.additional[0].rtype != typeNSEC {
		t.Fatalf("A: %+v to %v", o.m, o.to)
	}
	nsec := o.m.additional[0].data
	if !bytes.HasSuffix(nsec, []byte{0, 1, 0x40}) {
		t.Fatalf("NSEC bitmap % x", nsec)
	}

	// Asked again within the second: not again on the group.
	c.in <- inbound{query(0, "q2deck.local.", typeA, classIN), peer}
	select {
	case o := <-c.out:
		t.Fatalf("answered twice in a second: %+v", o.m)
	case <-time.After(200 * time.Millisecond):
	}

	// A one-shot query (Android's resolver): to its port, its id and question back, TTL 10, no flush.
	android := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 30), Port: 41234}
	c.in <- inbound{query(0xbeef, "q2deck.local.", typeA, classIN), android}
	o = c.next(t, time.Second)
	if o.to != android || o.m.id != 0xbeef || len(o.m.questions) != 1 || len(o.m.answers) != 1 ||
		o.m.answers[0].ttl != legacyTTL || o.m.answers[0].class != classIN || len(o.m.additional) != 0 {
		t.Fatalf("one-shot A: %+v to %v", o.m, o.to)
	}
	c.in <- inbound{query(7, "q2deck.local.", typeAAAA, classIN), android}
	o = c.next(t, time.Second)
	if o.to != android || o.m.id != 7 || len(o.m.questions) != 1 || len(o.m.answers) != 0 {
		t.Fatalf("one-shot AAAA: %+v", o.m)
	}

	// AAAA on the group, a second on: the NSEC, A in Additional.
	time.Sleep(1100 * time.Millisecond)
	c.in <- inbound{query(0, "q2deck.local.", typeAAAA, classIN|unicast), peer}
	o = c.next(t, time.Second)
	if len(o.m.answers) != 1 || o.m.answers[0].rtype != typeNSEC || len(o.m.additional) != 1 ||
		!bytes.Equal(o.m.additional[0].data, ours) {
		t.Fatalf("AAAA: %+v", o.m)
	}

	// Other names and types: nothing.
	c.in <- inbound{query(0, "other.local.", typeA, classIN), android}
	c.in <- inbound{query(0, "q2deck.local.", 16, classIN), android} // TXT
	select {
	case o := <-c.out:
		t.Fatalf("answered %+v", o.m)
	case <-time.After(200 * time.Millisecond):
	}

	stop()
	o = c.next(t, time.Second)
	if !o.m.response || len(o.m.answers) != 1 || o.m.answers[0].ttl != 0 {
		t.Fatalf("goodbye: %+v", o.m)
	}
	if r.Name() != "" {
		t.Fatal("still named after stopping")
	}
}

// Another device answers the probe: the next name, kept through Renamed.
func TestConflictWhileProbing(t *testing.T) {
	t.Parallel()
	c := newFake()
	renamed := make(chan string, 4)
	r := &Responder{Host: "q2deck", Addr: func() net.IP { return ours }, Every: time.Hour,
		Listen: func(net.IP) (PacketConn, error) { return c, nil }, Renamed: func(h string) { renamed <- h }}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { r.Run(stop); close(done) }()
	defer func() { close(stop); <-done }()

	o := c.next(t, time.Second)
	if o.m.questions[0].name != "q2deck.local." {
		t.Fatal(o.m.questions)
	}
	c.in <- inbound{announce("q2deck.local.", theirs, ttl), peer}
	if h := <-renamed; h != "q2deck-2" {
		t.Fatal(h)
	}
	// Probes for the new name, then announces it.
	for {
		o = c.next(t, 2*time.Second)
		if o.m.response {
			break
		}
		if q := o.m.questions[0].name; q != "q2deck-2.local." && q != "q2deck.local." {
			t.Fatal(q)
		}
	}
	if o.m.answers[0].name != "q2deck-2.local." || r.Name() != "q2deck-2.local" {
		t.Fatalf("%+v %q", o.m, r.Name())
	}
}

// After the name is ours, another address for it is a conflict; the same address is not.
func TestConflictAfter(t *testing.T) {
	t.Parallel()
	c := newFake()
	r, stop := running(t, "deck", c)
	defer stop()
	c.in <- inbound{announce("deck.local.", ours, ttl), peer} // ours, echoed
	c.in <- inbound{announce("deck.local.", theirs, 0), peer} // a goodbye claims nothing
	time.Sleep(100 * time.Millisecond)
	if r.Name() != "deck.local" {
		t.Fatal(r.Name())
	}
	c.in <- inbound{announce("deck.local.", theirs, ttl), peer}
	o := c.next(t, time.Second)
	if o.m.answers[0].ttl != 0 || o.m.answers[0].name != "deck.local." {
		t.Fatalf("no goodbye for the old name: %+v", o.m)
	}
	time.Sleep(50 * time.Millisecond)
	if r.Name() != "" {
		t.Fatalf("still answering for %q", r.Name())
	}
}

// A new address: goodbye for the old, probed and announced again; none: goodbye and quiet.
func TestFollowsAddress(t *testing.T) {
	t.Parallel()
	c1, c2 := newFake(), newFake()
	var mu sync.Mutex
	ip := ours
	conns := []*fakeConn{c1, c2}
	r := &Responder{Host: "deck", Every: 50 * time.Millisecond,
		Addr: func() net.IP { mu.Lock(); defer mu.Unlock(); return ip },
		Listen: func(net.IP) (PacketConn, error) {
			mu.Lock()
			defer mu.Unlock()
			c := conns[0]
			conns = conns[1:]
			return c, nil
		}}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { r.Run(stop); close(done) }()
	defer func() { close(stop); <-done }()
	for i := 0; i < 5; i++ {
		c1.next(t, 2*time.Second)
	}
	mu.Lock()
	ip = theirs
	mu.Unlock()
	if o := c1.next(t, time.Second); o.m.answers[0].ttl != 0 || !bytes.Equal(o.m.answers[0].data, ours) {
		t.Fatalf("goodbye: %+v", o.m)
	}
	if o := c2.next(t, time.Second); !bytes.Equal(o.m.authority[0].data, theirs) {
		t.Fatalf("probe for the new address: %+v", o.m)
	}
}

func TestParse(t *testing.T) {
	// A question whose name points back at an earlier one.
	var w writer
	w.header(1, 0, 2, 0, 0, 0)
	w.name("q2deck.local.")
	w.u16(typeA)
	w.u16(classIN)
	w.b = append(w.b, 4, 'd', 'e', 'c', 'k', 0xc0, 12+7) // "deck." then a pointer to "local."
	w.u16(typeA)
	w.u16(classIN)
	m, err := parse(w.b)
	if err != nil || len(m.questions) != 2 || m.questions[1].name != "deck.local." {
		t.Fatalf("%v %+v", err, m)
	}
	bad := [][]byte{
		nil,
		make([]byte, 11),
		append(append([]byte{}, w.b[:12]...), 0xc0, 12),      // a pointer to itself
		append(append([]byte{}, w.b[:12]...), 0xc0, 40),      // forward
		append(append([]byte{}, w.b[:12]...), 5, 'a', 'b'),   // a label past the end
		append(append([]byte{}, w.b[:12]...), 0x40, 0, 0, 0), // a reserved label type
		append(append([]byte{}, w.b[:12]...), 0, 0, 1),       // a question cut short
	}
	for i, b := range bad {
		if _, err := parse(b); err == nil {
			t.Errorf("bad %d read", i)
		}
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"q2deck": "q2deck-2", "q2deck-2": "q2deck-3", "q2deck-9": "q2deck-10",
		"my-deck": "my-deck-2", "deck-1": "deck-1-2"} {
		if got := nextHost(in); got != want {
			t.Errorf("nextHost(%q) = %q, want %q", in, got, want)
		}
	}
	for s, want := range map[string]bool{"q2deck": true, "Q2-Deck": true, "": false, "-a": false, "a-": false,
		"a.b": false, "a_b": false, "deck2": true} {
		if ValidHost(s) != want {
			t.Errorf("ValidHost(%q) != %v", s, want)
		}
	}
}

// On a real network, where the system allows it: a one-shot query to the group from another port
// gets the address back by unicast, as Android's resolver asks.
func TestLive(t *testing.T) {
	ip, ok := multicastIP()
	if !ok {
		t.Skip("no interface with multicast and an IPv4 address")
	}
	r := &Responder{Host: "q2deck-test", Addr: func() net.IP { return ip }, Every: time.Hour, Logf: t.Logf}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { r.Run(stop); close(done) }()
	defer func() { close(stop); <-done }()
	for end := time.Now().Add(3 * time.Second); r.Name() == ""; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Skip("the responder didn't start (port 5353 not shared here?)")
		}
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if err != nil {
		t.Skip(err)
	}
	defer c.Close()
	c.WriteToUDP(query(0x1234, "q2deck-test.local.", typeA, classIN), Group)
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1500)
	n, _, err := c.ReadFromUDP(buf)
	if err != nil {
		t.Skipf("no answer over the network here: %v", err)
	}
	m, err := parse(buf[:n])
	if err != nil || m.id != 0x1234 || len(m.answers) != 1 || !net.IP(m.answers[0].data).Equal(ip) {
		t.Fatalf("%v %+v", err, m)
	}
}

func multicastIP() (net.IP, bool) {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagMulticast == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				return n.IP.To4(), true
			}
		}
	}
	return nil, false
}

// A socket that can't be had (5353 held by a program that won't share it): tried again after a wait,
// not on every tick, and at once for a new address.
func TestListenFails(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	tries, ip := 0, ours
	c := newFake()
	r := &Responder{Host: "deck", Every: 20 * time.Millisecond,
		Addr: func() net.IP { mu.Lock(); defer mu.Unlock(); return ip },
		Listen: func(net.IP) (PacketConn, error) {
			mu.Lock()
			defer mu.Unlock()
			if tries++; ip.Equal(ours) {
				return nil, errors.New("address in use")
			}
			return c, nil
		}}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { r.Run(stop); close(done) }()
	defer func() { close(stop); <-done }()
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	if tries != 1 {
		t.Errorf("%d tries in 300 ms", tries)
	}
	ip = theirs
	mu.Unlock()
	if o := c.next(t, time.Second); !bytes.Equal(o.m.authority[0].data, theirs) {
		t.Fatalf("%+v", o.m)
	}
}
