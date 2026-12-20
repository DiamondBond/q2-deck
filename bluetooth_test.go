// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package main

import (
	"bufio"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DiamondBond/q2-deck/internal/player"
	"github.com/DiamondBond/q2-deck/internal/q2"
	"github.com/DiamondBond/q2-deck/internal/q2spot"
	"github.com/godbus/dbus/v5"
)

func TestBluetoothPlayback(t *testing.T) {
	a, _ := testApp(t, true)
	for end := time.Now().Add(3 * time.Second); a.bridge.Snapshot().Count < 1; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("simulator has no song")
		}
	}
	for _, line := range []string{"key play", "play 1", "volume 25\nnext", "next\x00", "insert next",
		"remove 1", "volume -1", "volume 101", "volume +1", "volume 01", "seek", "seek 1073741825",
		"shuffle 5", "repeat 6", "heart 2", "load 0", "wake", "wheel 1", "touch d 0 0"} {
		if a.bluetoothCommand(line) == "" {
			t.Errorf("accepted %q", line)
		}
	}
	if !a.cmdAt.IsZero() {
		t.Fatal("a refused command reached the player")
	}
	for _, line := range []string{"play", "pause", "prev", "next", "toggle", "volume 21", "seek 0", "shuffle 1", "repeat 3", "heart 1"} {
		if msg := a.bluetoothCommand(line); msg != "" {
			t.Fatalf("%q: %s", line, msg)
		}
	}
	var s struct {
		Ready, Heart                 bool
		Title, Error                 string
		Volume, Max, Shuffle, Repeat int
	}
	data := a.bluetoothState("example")
	if json.Unmarshal(data, &s) != nil || !s.Ready || !s.Heart || s.Volume != 21 || s.Max != 100 ||
		s.Shuffle != 1 || s.Repeat != 3 || s.Title == "" || s.Error != "example" || a.cmdAt.IsZero() {
		t.Fatalf("state %s", data)
	}
}

func TestBluetoothStateSize(t *testing.T) {
	a, _ := testApp(t, false)
	if a.device(q2spot.Request{Op: "bluetooth"}).Status != q2spot.Unsupported ||
		string(a.bluetoothState("")) != `{"ready":false}` {
		t.Fatal("offered without the firmware interface")
	}
	f := player.FilesIn(a.opts.tmp, id)
	q2.WriteFile(f.Caps, []byte("player bt\n"))
	tag := strings.Repeat("東京🎼<&", 100)
	q2.WriteFile(f.State, []byte("title="+tag+"\nartist="+tag+"\nalbum="+tag+"\nmaxvolume=32\n"))
	for end := time.Now().Add(3 * time.Second); !a.bridge.Snapshot().Present; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no state")
		}
	}
	data := a.bluetoothState(tag)
	var got map[string]any
	if len(data) > 512 || json.Unmarshal(data, &got) != nil || got["max"] != float64(32) ||
		!strings.HasPrefix(got["title"].(string), "東") || strings.Contains(string(data), "\\ufffd") {
		t.Fatalf("long tags in %d bytes: %s", len(data), data)
	}
}

// Use a private bus. Stand in for bluetoothd, through D-Bus, with the real Deck menu, the
// encrypted characteristic's methods, and the simulator on the far side of the player files.
func TestBluetoothBlueZ(t *testing.T) {
	binary, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("needs dbus-daemon")
	}
	addr := "unix:path=" + filepath.Join(t.TempDir(), "bus")
	daemon := exec.Command(binary, "--session", "--nofork", "--address="+addr, "--print-address=1")
	stdout, err := daemon.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { daemon.Process.Kill(); daemon.Wait() }()
	if !bufio.NewScanner(stdout).Scan() {
		t.Fatal("no private bus")
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", addr)
	conn, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	const hci = "/org/bluez/hci0"
	const props = "org.freedesktop.DBus.Properties"
	const gatt = "org.bluez.GattCharacteristic1"
	type fields = map[string]dbus.Variant
	type endpoint struct {
		from dbus.Sender
		path dbus.ObjectPath
	}
	got := make(chan endpoint, 4)
	register := func(sender dbus.Sender, path dbus.ObjectPath, _ fields) *dbus.Error {
		got <- endpoint{sender, path}
		return nil
	}
	for iface, methods := range map[string]map[string]any{
		props: {"Get": func(iface, key string) (dbus.Variant, *dbus.Error) {
			return dbus.MakeVariant(iface == "org.bluez.Adapter1" && key == "Powered"), nil
		}},
		"org.bluez.GattManager1":          {"RegisterApplication": register},
		"org.bluez.LEAdvertisingManager1": {"RegisterAdvertisement": register},
	} {
		if err := conn.ExportMethodTable(methods, hci, iface); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.RequestName("org.bluez", dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	a, _ := testApp(t, true)
	for end := time.Now().Add(3 * time.Second); a.bridge.Snapshot().Count < 1; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("simulator has no song")
		}
	}
	a.goRun(a.bt.Run)
	menu := func() []q2spot.Row { return a.device(q2spot.Request{Op: "menu"}).Rows }
	if row := menu()[1]; row.URI != "bluetooth" || row.Subtitle != "off" {
		t.Fatalf("menu: %+v", row)
	}
	toggle := func() { a.device(q2spot.Request{Op: "bluetooth"}) }
	toggle()
	next := func() endpoint {
		select {
		case ep := <-got:
			return ep
		case <-time.After(3 * time.Second):
			t.Fatalf("no registration: %+v", menu())
			return endpoint{}
		}
	}
	app, ad := next(), next()
	our := func(path dbus.ObjectPath) dbus.BusObject { return conn.Object(string(app.from), path) }
	var objects map[dbus.ObjectPath]map[string]fields
	if err := our(app.path).Call("org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&objects); err != nil {
		t.Fatal(err)
	}
	var adv fields
	if err := our(ad.path).Call(props+".GetAll", 0, "org.bluez.LEAdvertisement1").Store(&adv); err != nil {
		t.Fatal(err)
	}
	var ctrl dbus.BusObject
	for path, interfaces := range objects {
		if ch := interfaces[gatt]; ch != nil {
			flags := ch["Flags"].Value().([]string)
			svc := ch["Service"].Value().(dbus.ObjectPath)
			if strings.Join(flags, ",") != "encrypt-read,encrypt-write" ||
				objects[svc]["org.bluez.GattService1"]["UUID"].Value() != adv["ServiceUUIDs"].Value().([]string)[0] ||
				adv["Type"].Value() != "peripheral" || adv["Discoverable"].Value() != true {
				t.Fatalf("registration: %v %v", objects, adv)
			}
			ctrl = our(path)
		}
	}
	if ctrl == nil {
		t.Fatal("no control characteristic")
	}
	phone := dbus.ObjectPath(hci + "/dev_11_22_33_44_55_66")
	opts := fields{"device": dbus.MakeVariant(phone)}
	write := func(line string) error { return ctrl.Call(gatt+".WriteValue", 0, []byte(line), opts).Err }
	read := func() ([]byte, error) {
		var b []byte
		err := ctrl.Call(gatt+".ReadValue", 0, opts).Store(&b)
		return b, err
	}
	code := func() string {
		re := regexp.MustCompile(`Code ([0-9]{3}) ([0-9]{3})`)
		for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if m := re.FindStringSubmatch(menu()[2].Title); m != nil {
				return m[1] + m[2]
			}
		}
		t.Fatalf("no code: %+v", menu())
		return ""
	}
	if _, err := read(); err == nil || write("play") == nil {
		t.Fatal("no code required")
	}
	if err := write("code " + code()); err != nil {
		t.Fatal(err)
	}
	if err := write("volume 37"); err != nil {
		t.Fatal(err)
	}
	if b, err := read(); err != nil || !strings.Contains(string(b), `"volume":37`) {
		t.Fatalf("%s %v", b, err)
	}
	if err := conn.Emit(phone, props+".PropertiesChanged", "org.bluez.Device1", fields{"Connected": dbus.MakeVariant(false)}, []string{}); err != nil {
		t.Fatal(err)
	}
	code()
	if _, err := read(); err == nil {
		t.Fatal("session survived disconnect")
	}
	toggle()
	if on, status := a.bt.Status(); on || status != "" {
		t.Fatalf("still on: %q", status)
	}
}
