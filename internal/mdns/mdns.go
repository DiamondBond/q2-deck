// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// Package mdns answers multicast DNS (RFC 6762) for one name, <host>.local, with the Q2's IPv4
// address, so a phone finds Deck at the same address on any Wi-Fi it shares with the Q2: the icon on
// its Home Screen keeps working when the router gives the Q2 another address, or the Q2 joins the
// phone's hotspot. iOS, macOS, Windows 10 and later, and Android since its resolver's 2021 update
// look .local names up this way.
//
// It does what a host name needs and no more: it probes the name before using it, taking host-2,
// host-3… while another device answers for it; announces it; answers A queries (AAAA with an NSEC
// saying there is none, so a phone doesn't wait for one), and one-shot queries from other ports by
// unicast, as Android's resolver sends them; and says goodbye when it stops or the address changes.
// No services (DNS-SD): the page's address is all a phone needs.
package mdns

import (
	"errors"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	Port      = 5353
	ttl       = 120 // a host record's, RFC 6762 §10
	legacyTTL = 10  // §6.7: at most 10 s in a reply to a one-shot query

	typeA    = 1
	typeAAAA = 28
	typeNSEC = 47
	typeANY  = 255
	classIN  = 1
	classANY = 255
	flush    = 0x8000 // the class's top bit in a record: the cache-flush bit
	unicast  = 0x8000 // and in a question: the QU bit, a unicast answer asked for

	probeWait  = 250 * time.Millisecond
	probes     = 3
	announceIn = time.Second
	maxRenames = 9
)

// Group is mDNS's IPv4 address and port.
var Group = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: Port}

var errMalformed = errors.New("mdns: malformed message")

// Responder answers for Host + ".local" with Addr's address, while it has one.
type Responder struct {
	Host    string                        // the name's first label, "q2deck"
	Addr    func() net.IP                 // the IPv4 address to give, nil without one
	Renamed func(host string)             // after a conflict made the name host (to keep it)
	Logf    func(format string, a ...any) // nil: quiet

	Every  time.Duration                       // how often Addr is asked; 0: 2 s
	Listen func(ip net.IP) (PacketConn, error) // tests'; nil: the multicast group on ip's interface

	mu    sync.Mutex
	name  string // "q2deck.local" once probed and answering, else ""
	host  string
	conn  PacketConn
	ip    net.IP
	state int // idle, probing, ready
	sent  int // probes or announcements sent
	last  time.Time
	tries int
}

// PacketConn is the multicast socket: reads and writes of whole messages.
type PacketConn interface {
	ReadFromUDP(b []byte) (int, *net.UDPAddr, error)
	WriteToUDP(b []byte, addr *net.UDPAddr) (int, error)
	Close() error
}

const (
	idle = iota
	probing
	announcing
	ready
)

// Current is the name's first label as it stands: Host, or the one a conflict made it.
func (r *Responder) Current() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.host == "" {
		return strings.ToLower(r.Host)
	}
	return r.host
}

// Name is the .local name while it is answered for ("q2deck.local"), else "".
func (r *Responder) Name() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.name
}

func (r *Responder) logf(format string, a ...any) {
	if r.Logf != nil {
		r.Logf(format, a...)
	}
}

type packet struct {
	b    []byte
	from *net.UDPAddr
	conn PacketConn
}

// Run answers until stop closes, following Addr: a new address probes and announces again, none
// says goodbye and closes the socket.
func (r *Responder) Run(stop <-chan struct{}) {
	if !ValidHost(r.Host) {
		r.logf("mdns: %q isn't a host name", r.Host)
		return
	}
	r.mu.Lock()
	r.host = strings.ToLower(r.Host)
	r.mu.Unlock()
	every := r.Every
	if every == 0 {
		every = 2 * time.Second
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	step := time.NewTimer(time.Hour)
	step.Stop()
	defer step.Stop()
	in := make(chan packet, 16)
	failed, failedFor, retry := "", net.IP(nil), time.Time{}

	follow := func() {
		ip := r.Addr()
		if ip = ip.To4(); ip.Equal(r.ip) && (ip == nil || r.conn != nil) {
			return
		}
		r.close()
		if ip == nil || ip.Equal(failedFor) && time.Now().Before(retry) {
			return
		}
		conn, err := r.listen(ip)
		if err != nil {
			// Port 5353 held by a program that won't share it: tried again in half a minute, or
			// at once on another address; said once.
			failedFor, retry = ip, time.Now().Add(30*time.Second)
			if msg := err.Error(); msg != failed {
				failed = msg
				r.logf("mdns: %v", err)
			}
			return
		}
		failed, failedFor = "", nil
		r.mu.Lock()
		r.conn, r.ip, r.state, r.sent, r.tries = conn, ip, probing, 0, 0
		r.mu.Unlock()
		go read(conn, in)
		reset(step, time.Duration(time.Now().UnixNano()%int64(probeWait))+time.Millisecond) // §8.1: 0–250 ms first
	}
	follow()
	for {
		select {
		case <-stop:
			r.close()
			return
		case <-tick.C:
			follow()
		case p := <-in:
			if p.conn == r.conn {
				if next := r.handle(p.b, p.from, time.Now()); next > 0 {
					reset(step, next)
				}
			}
		case <-step.C:
			if next := r.advance(); next > 0 {
				reset(step, next)
			}
		}
	}
}

// reset sets t to fire in d, a value it held from before dropped.
func reset(t *time.Timer, d time.Duration) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}

func (r *Responder) listen(ip net.IP) (PacketConn, error) {
	if r.Listen != nil {
		return r.Listen(ip)
	}
	ifi := interfaceOf(ip)
	c, err := net.ListenMulticastUDP("udp4", ifi, Group)
	if err != nil {
		return nil, err
	}
	setSockopts(c) // §11: IP TTL 255; looped back to this device
	return c, nil
}

// interfaceOf is the interface that has ip, nil (the system's choice) when none does.
func interfaceOf(ip net.IP) *net.Interface {
	ifs, _ := net.Interfaces()
	for i := range ifs {
		addrs, _ := ifs[i].Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				if ifs[i].Flags&net.FlagMulticast == 0 {
					return nil
				}
				return &ifs[i]
			}
		}
	}
	return nil
}

func read(c PacketConn, out chan<- packet) {
	buf := make([]byte, 9000)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return
		}
		b := make([]byte, n)
		copy(b, buf[:n])
		select {
		case out <- packet{b, from, c}:
		default: // a flood: dropped, as a busy network drops them
		}
	}
}

// close says goodbye for an answered name and lets the socket go.
func (r *Responder) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil {
		return
	}
	if r.state == ready || r.state == announcing {
		r.conn.WriteToUDP(announce(r.name+".", r.ip, 0), Group)
	}
	r.conn.Close()
	r.conn, r.ip, r.name, r.state = nil, nil, "", idle
}

// advance sends the next probe or announcement; the wait before the one after it, 0 when done.
func (r *Responder) advance() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil {
		return 0
	}
	fqdn := r.host + ".local."
	switch r.state {
	case probing:
		if r.sent < probes {
			r.conn.WriteToUDP(probe(fqdn, r.ip), Group)
			r.sent++
			return probeWait
		}
		// Three probes and a quarter second with no answer: the name is ours (§8.1).
		r.state, r.sent = announcing, 0
		r.name = r.host + ".local"
		r.logf("mdns: answering for %s at %s", r.name, r.ip)
		fallthrough
	case announcing:
		r.conn.WriteToUDP(announce(fqdn, r.ip, ttl), Group)
		r.last = time.Now()
		if r.sent++; r.sent < 2 { // §8.3: twice, a second apart
			return announceIn
		}
		r.state = ready
	}
	return 0
}

// handle takes one message: a conflict while probing or after, or a query to answer. It returns
// when to probe again after a conflict, else 0.
func (r *Responder) handle(b []byte, from *net.UDPAddr, now time.Time) time.Duration {
	m, err := parse(b)
	if err != nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil || r.state == idle {
		return 0
	}
	fqdn := r.host + ".local."
	if m.response {
		if !conflicts(m, fqdn, r.ip, r.state == probing) {
			return 0
		}
		// Another device has the name: the next one, probed afresh (§9).
		if r.state != probing {
			r.conn.WriteToUDP(announce(fqdn, r.ip, 0), Group)
		}
		r.tries++
		if r.tries > maxRenames {
			r.logf("mdns: %s is taken, and %d names after it: not answering", fqdn, maxRenames)
			r.state, r.name = idle, ""
			return 0
		}
		r.host = nextHost(r.host)
		r.state, r.sent, r.name = probing, 0, ""
		r.logf("mdns: %s answered by another device; trying %s.local", fqdn, r.host)
		if r.Renamed != nil {
			go r.Renamed(r.host)
		}
		return probeWait
	}
	if r.state != ready && r.state != announcing {
		return 0
	}
	legacy := from != nil && from.Port != Port
	for _, q := range m.questions {
		if q.name != fqdn || (q.class&^unicast != classIN && q.class&^unicast != classANY) {
			continue
		}
		if q.qtype != typeA && q.qtype != typeAAAA && q.qtype != typeANY {
			continue
		}
		if legacy {
			r.conn.WriteToUDP(answer(m.id, q, fqdn, r.ip, true), from)
			continue
		}
		// §6: a record goes out on the group at most once a second, but a probe for the name
		// (another device wanting it) is answered at once, to defend it.
		if now.Sub(r.last) < time.Second && len(m.authority) == 0 {
			continue
		}
		if knownAnswer(m, fqdn, r.ip) && q.qtype == typeA {
			continue // §7.1: the asker has it already
		}
		r.conn.WriteToUDP(answer(0, q, fqdn, r.ip, false), Group)
		r.last = now
	}
	return 0
}

// conflicts is whether a response says another device has name: any record of it while probing
// (§8.1), an address other than ip after (§9). A goodbye (TTL 0) is no claim.
func conflicts(m message, name string, ip net.IP, probing bool) bool {
	for _, rr := range append(append([]record(nil), m.answers...), m.additional...) {
		if rr.name != name || rr.ttl == 0 {
			continue
		}
		if rr.rtype == typeA && net.IP(rr.data).Equal(ip) || rr.rtype == typeNSEC {
			continue // ours (a reflector's echo, another socket of this device), or no claim of an address
		}
		if probing || rr.rtype == typeA || rr.rtype == typeAAAA {
			return true
		}
	}
	return false
}

// knownAnswer is whether a query lists our address among the answers it has, with over half its
// TTL left.
func knownAnswer(m message, name string, ip net.IP) bool {
	for _, rr := range m.answers {
		if rr.name == name && rr.rtype == typeA && net.IP(rr.data).Equal(ip) && rr.ttl > ttl/2 {
			return true
		}
	}
	return false
}

// nextHost is the name to try after host: q2deck, q2deck-2, q2deck-3…
func nextHost(host string) string {
	base, n := host, 1
	if i := strings.LastIndexByte(host, '-'); i > 0 {
		if k := atoi(host[i+1:]); k >= 2 {
			base, n = host[:i], k
		}
	}
	return base + "-" + itoa(n+1)
}

func atoi(s string) int {
	if s == "" || len(s) > 4 {
		return -1
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}

// ValidHost is whether s can be a .local host label: 1 to 63 of a-z, 0-9 and -, not starting or
// ending with -.
func ValidHost(s string) bool {
	if len(s) == 0 || len(s) > 63 || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for _, c := range strings.ToLower(s) {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

/* ---------- Messages ---------- */

type question struct {
	name         string // lower case, with its trailing dot
	qtype, class uint16
}

type record struct {
	name         string
	rtype, class uint16
	ttl          uint32
	data         []byte // as sent; an A record's is its 4 bytes
}

type message struct {
	id                             uint16
	response                       bool
	questions                      []question
	answers, authority, additional []record
}

func u16(b []byte, i int) uint16 { return uint16(b[i])<<8 | uint16(b[i+1]) }

// parse reads a message's questions and records; a name's compression pointers are followed.
func parse(b []byte) (message, error) {
	var m message
	if len(b) < 12 {
		return m, errMalformed
	}
	m.id = u16(b, 0)
	m.response = b[2]&0x80 != 0
	if b[2]&0x78 != 0 { // §18.3: an opcode other than 0 is ignored
		return m, errMalformed
	}
	qd, an, ns, ar := int(u16(b, 4)), int(u16(b, 6)), int(u16(b, 8)), int(u16(b, 10))
	off := 12
	for i := 0; i < qd; i++ {
		name, next, err := readName(b, off)
		if err != nil || next+4 > len(b) {
			return m, errMalformed
		}
		m.questions = append(m.questions, question{name, u16(b, next), u16(b, next+2)})
		off = next + 4
	}
	sections := []*[]record{&m.answers, &m.authority, &m.additional}
	for s, n := range []int{an, ns, ar} {
		for i := 0; i < n; i++ {
			name, next, err := readName(b, off)
			if err != nil || next+10 > len(b) {
				return m, errMalformed
			}
			l := int(u16(b, next+8))
			if next+10+l > len(b) {
				return m, errMalformed
			}
			rr := record{name: name, rtype: u16(b, next), class: u16(b, next+2),
				ttl: uint32(u16(b, next+4))<<16 | uint32(u16(b, next+6)), data: b[next+10 : next+10+l]}
			*sections[s] = append(*sections[s], rr)
			off = next + 10 + l
		}
	}
	return m, nil
}

// readName is the name at off, lower case with a trailing dot, and the offset after it where it is
// written (a pointer counts as its two bytes). Pointers must point back, so a loop can't be made.
func readName(b []byte, off int) (string, int, error) {
	var sb strings.Builder
	end := -1
	for jumps := 0; ; {
		if off >= len(b) {
			return "", 0, errMalformed
		}
		l := int(b[off])
		switch {
		case l == 0:
			if end < 0 {
				end = off + 1
			}
			if sb.Len() == 0 {
				sb.WriteByte('.')
			}
			return strings.ToLower(sb.String()), end, nil
		case l&0xc0 == 0xc0:
			if off+1 >= len(b) {
				return "", 0, errMalformed
			}
			to := int(u16(b, off) & 0x3fff)
			if jumps++; to >= off || jumps > 32 {
				return "", 0, errMalformed
			}
			if end < 0 {
				end = off + 2
			}
			off = to
		case l&0xc0 != 0:
			return "", 0, errMalformed
		default:
			if off+1+l > len(b) || sb.Len()+l+1 > 255 {
				return "", 0, errMalformed
			}
			sb.Write(b[off+1 : off+1+l])
			sb.WriteByte('.')
			off += 1 + l
		}
	}
}

type writer struct{ b []byte }

func (w *writer) u16(v uint16) { w.b = append(w.b, byte(v>>8), byte(v)) }
func (w *writer) u32(v uint32) { w.u16(uint16(v >> 16)); w.u16(uint16(v)) }

// name writes fqdn ("q2deck.local.") as labels, uncompressed.
func (w *writer) name(fqdn string) {
	for _, l := range strings.Split(strings.TrimSuffix(fqdn, "."), ".") {
		w.b = append(w.b, byte(len(l)))
		w.b = append(w.b, l...)
	}
	w.b = append(w.b, 0)
}

func (w *writer) header(id, flags uint16, qd, an, ns, ar int) {
	w.u16(id)
	w.u16(flags)
	w.u16(uint16(qd))
	w.u16(uint16(an))
	w.u16(uint16(ns))
	w.u16(uint16(ar))
}

func (w *writer) a(fqdn string, ip net.IP, class uint16, t uint32) {
	w.name(fqdn)
	w.u16(typeA)
	w.u16(class)
	w.u32(t)
	w.u16(4)
	w.b = append(w.b, ip.To4()...)
}

// nsec says fqdn has an A record and nothing else (§6.1): no AAAA to wait for.
func (w *writer) nsec(fqdn string, t uint32) {
	w.name(fqdn)
	w.u16(typeNSEC)
	w.u16(classIN | flush)
	w.u32(t)
	at := len(w.b)
	w.u16(0)
	w.name(fqdn)                         // the next name: its own (§6.1)
	w.b = append(w.b, 0, 1, 0x80>>typeA) // window 0, 1 byte, A's bit
	l := len(w.b) - at - 2
	w.b[at], w.b[at+1] = byte(l>>8), byte(l)
}

const answerFlags = 0x8400 // a response, authoritative

// probe asks for any record of fqdn, as a unicast answer, with the address it would take in
// Authority (§8.1, §8.2).
func probe(fqdn string, ip net.IP) []byte {
	var w writer
	w.header(0, 0, 1, 0, 1, 0)
	w.name(fqdn)
	w.u16(typeANY)
	w.u16(classIN | unicast)
	w.a(fqdn, ip, classIN, ttl)
	return w.b
}

// announce is fqdn's address unasked (§8.3), or its goodbye with t 0 (§10.1).
func announce(fqdn string, ip net.IP, t uint32) []byte {
	var w writer
	w.header(0, answerFlags, 0, 1, 0, 1)
	w.a(fqdn, ip, classIN|flush, t)
	w.nsec(fqdn, t)
	return w.b
}

// answer is the reply to q. On the group (id 0, no question): A, with the NSEC in Additional; for
// AAAA the NSEC, with A in Additional. To a one-shot query (legacy, §6.7): its id and question back,
// short TTLs, no cache-flush bit, no NSEC: A for A or ANY, and no records for AAAA, which tells a
// plain DNS resolver at once that there is no IPv6 address.
func answer(id uint16, q question, fqdn string, ip net.IP, legacy bool) []byte {
	var w writer
	if legacy {
		an := 0
		if q.qtype != typeAAAA {
			an = 1
		}
		w.header(id, answerFlags, 1, an, 0, 0)
		w.name(fqdn)
		w.u16(q.qtype)
		w.u16(q.class &^ unicast)
		if an == 1 {
			w.a(fqdn, ip, classIN, legacyTTL)
		}
		return w.b
	}
	w.header(0, answerFlags, 0, 1, 0, 1)
	if q.qtype == typeAAAA {
		w.nsec(fqdn, ttl)
		w.a(fqdn, ip, classIN|flush, ttl)
	} else {
		w.a(fqdn, ip, classIN|flush, ttl)
		w.nsec(fqdn, ttl)
	}
	return w.b
}
