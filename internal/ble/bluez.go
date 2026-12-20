// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package ble

import (
	"context"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	serviceUUID = "036b6fd3-0010-489c-bbd8-59fd63bd101a"
	controlUUID = "036b6fd3-0011-489c-bbd8-59fd63bd101a"

	bluez      = "org.bluez"
	properties = "org.freedesktop.DBus.Properties"
	manager    = "org.freedesktop.DBus.ObjectManager"
	adapter    = "/org/bluez/hci0"
	appPath    = dbus.ObjectPath("/deck")
	service    = appPath + "/player"
	control    = service + "/control"
	advert     = dbus.ObjectPath("/advertisement")

	radioOff    = "Turn on Bluetooth on the Q2"
	unavailable = "Bluetooth remote unavailable"
	busy        = "Can’t advertise · Check SyncLink"
)

type fields = map[string]dbus.Variant
type objects = map[dbus.ObjectPath]map[string]fields

// BlueZ calls GetManagedObjects on the application and Properties.GetAll on the advertisement.
type application struct{}

func (application) GetManagedObjects() (objects, *dbus.Error) {
	return objects{
		service: {"org.bluez.GattService1": {
			"UUID": dbus.MakeVariant(serviceUUID), "Primary": dbus.MakeVariant(true),
		}},
		control: {"org.bluez.GattCharacteristic1": {
			"UUID": dbus.MakeVariant(controlUUID), "Service": dbus.MakeVariant(service),
			"Flags": dbus.MakeVariant([]string{"encrypt-read", "encrypt-write"}),
		}},
	}, nil
}

type advertisement struct {
	name    string
	release context.CancelFunc
}

func (a advertisement) GetAll(iface string) (fields, *dbus.Error) {
	if iface != "org.bluez.LEAdvertisement1" {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownInterface", nil)
	}
	return fields{
		"Type": dbus.MakeVariant("peripheral"), "Discoverable": dbus.MakeVariant(true),
		"LocalName":    dbus.MakeVariant(a.name),
		"ServiceUUIDs": dbus.MakeVariant([]string{serviceUUID}),
	}, nil
}

func (a advertisement) Release() *dbus.Error {
	a.release()
	return nil
}

type characteristic struct {
	owner dbus.Sender
	s     *session
}

// Only bluetoothd can identify the peer. There is no default device for a missing option.
func (c characteristic) device(sender dbus.Sender, opts fields) string {
	path, _ := opts["device"].Value().(dbus.ObjectPath)
	if sender != c.owner || !strings.HasPrefix(string(path), adapter+"/dev_") {
		return ""
	}
	return string(path)
}

func (c characteristic) WriteValue(sender dbus.Sender, data []byte, opts fields) *dbus.Error {
	if offset := opts["offset"].Value(); offset != nil && offset != uint16(0) {
		return dbus.NewError("org.bluez.Error.InvalidOffset", nil)
	}
	if len(data) == 0 || len(data) > 20 || opts["prepare-authorize"].Value() == true {
		return dbus.NewError("org.bluez.Error.InvalidValueLength", nil)
	}
	if !c.s.write(c.device(sender, opts), string(data)) {
		return dbus.NewError("org.bluez.Error.NotAuthorized", nil)
	}
	return nil
}

func (c characteristic) ReadValue(sender dbus.Sender, opts fields) ([]byte, *dbus.Error) {
	offset, ok := opts["offset"].Value().(uint16)
	if !ok && opts["offset"].Value() != nil {
		return nil, dbus.NewError("org.bluez.Error.InvalidOffset", nil)
	}
	value, ok := c.s.read(c.device(sender, opts), int(offset))
	if !ok {
		return nil, dbus.NewError("org.bluez.Error.NotAuthorized", nil)
	}
	return value, nil
}

// A private connection owns both registrations. BlueZ drops both on its close, including when
// only one registration succeeded. Leave power, pairing, discovery and the audio profiles alone.
func (r *Remote) serve(parent context.Context, stop <-chan struct{}) string {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return radioOff
	}
	defer conn.Close()
	setup, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	if conn.AddMatchSignalContext(setup, dbus.WithMatchSender(bluez), dbus.WithMatchInterface(properties),
		dbus.WithMatchMember("PropertiesChanged")) != nil ||
		conn.AddMatchSignalContext(setup, dbus.WithMatchSender(bluez), dbus.WithMatchInterface(manager),
			dbus.WithMatchMember("InterfacesRemoved")) != nil ||
		conn.AddMatchSignalContext(setup, dbus.WithMatchSender("org.freedesktop.DBus"),
			dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, bluez)) != nil {
		return unavailable
	}
	var owner string
	if conn.BusObject().CallWithContext(setup, "org.freedesktop.DBus.GetNameOwner", 0, bluez).Store(&owner) != nil {
		return radioOff
	}
	hci := conn.Object(bluez, adapter)
	var power dbus.Variant
	if hci.CallWithContext(setup, properties+".Get", 0, "org.bluez.Adapter1", "Powered").Store(&power) != nil || power.Value() != true {
		return radioOff
	}
	s := &session{remote: r, ctx: ctx}
	ad := advertisement{r.name, cancel}
	if conn.Export(application{}, appPath, manager) != nil ||
		conn.Export(characteristic{dbus.Sender(owner), s}, control, "org.bluez.GattCharacteristic1") != nil ||
		conn.Export(ad, advert, properties) != nil || conn.Export(ad, advert, "org.bluez.LEAdvertisement1") != nil ||
		hci.CallWithContext(setup, "org.bluez.GattManager1.RegisterApplication", 0, appPath, fields{}).Err != nil {
		return unavailable
	}
	if hci.CallWithContext(setup, "org.bluez.LEAdvertisingManager1.RegisterAdvertisement", 0, advert, fields{}).Err != nil {
		return busy
	}
	done()
	s.mu.Lock()
	s.ready()
	s.mu.Unlock()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return radioOff
		case <-stop:
			return ""
		case <-tick.C:
			s.mu.Lock()
			s.expire()
			s.mu.Unlock()
		case sig, ok := <-signals:
			if !ok || sig.Name == "org.freedesktop.DBus.NameOwnerChanged" {
				return radioOff
			}
			if sig.Sender != owner || len(sig.Body) < 2 {
				continue
			}
			switch sig.Name {
			case manager + ".InterfacesRemoved":
				path, _ := sig.Body[0].(dbus.ObjectPath)
				if path == adapter {
					return radioOff
				}
				s.disconnected(string(path))
			case properties + ".PropertiesChanged":
				changes, _ := sig.Body[1].(fields)
				if sig.Path == adapter && changes["Powered"].Value() == false {
					return radioOff
				}
				if sig.Body[0] == "org.bluez.Device1" && changes["Connected"].Value() == false {
					s.disconnected(string(sig.Path))
				}
			}
		}
	}
}
