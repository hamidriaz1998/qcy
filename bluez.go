package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	bluezService     = "org.bluez"
	objMgrInterface  = "org.freedesktop.DBus.ObjectManager"
	propsInterface   = "org.freedesktop.DBus.Properties"
	adapterInterface = "org.bluez.Adapter1"
	deviceInterface  = "org.bluez.Device1"
	gattCharIface    = "org.bluez.GattCharacteristic1"
)

type gattPaths struct {
	write   dbus.ObjectPath
	notify  dbus.ObjectPath
	keys    dbus.ObjectPath
	version dbus.ObjectPath
	battery dbus.ObjectPath
	devName dbus.ObjectPath
}

type bleClient struct {
	conn       *dbus.Conn
	devPath    dbus.ObjectPath
	addr       string
	classicMAC string
	vendorID   uint16
	advBat     *BatteryState
	paths      gattPaths

	mu       sync.Mutex
	notified bool
	onNotify func(uuid string, data []byte)
	sigCh    chan *dbus.Signal
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func dialBlueZ() (*dbus.Conn, error) {
	return dbus.SystemBus()
}

func getManagedObjects(conn *dbus.Conn) (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, error) {
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	obj := conn.Object(bluezService, "/")
	if err := obj.Call(objMgrInterface+".GetManagedObjects", 0).Store(&objs); err != nil {
		return nil, err
	}
	return objs, nil
}

func findAdapter(objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant) (dbus.ObjectPath, error) {
	for p, ifaces := range objs {
		if _, ok := ifaces[adapterInterface]; ok {
			return p, nil
		}
	}
	return "", fmt.Errorf("no Bluetooth adapter found in BlueZ")
}

func matchQCYDevice(objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant, targetAddr string) (dbus.ObjectPath, string, string, uint16, *BatteryState, bool) {
	targetUpper := strings.ToUpper(strings.TrimSpace(targetAddr))
	var bestPath dbus.ObjectPath
	var bestAddr, bestClassic string
	var bestVendor uint16
	var bestBat *BatteryState
	bestConnected := false

	for p, ifaces := range objs {
		dev, ok := ifaces[deviceInterface]
		if !ok {
			continue
		}
		addr, _ := dev["Address"].Value().(string)
		addrUpper := strings.ToUpper(addr)
		connected, _ := dev["Connected"].Value().(bool)

		if targetUpper != "" && addrUpper != targetUpper {
			continue
		}

		matched := false
		var vid uint16
		var cmac string
		var bat *BatteryState

		if targetUpper != "" && addrUpper == targetUpper {
			matched = true
		}

		if uuids, ok := dev["UUIDs"].Value().([]string); ok {
			for _, u := range uuids {
				if strings.EqualFold(u, qcyServiceUUID) {
					matched = true
					break
				}
			}
		}

		if mfg, ok := dev["ManufacturerData"].Value().(map[uint16]dbus.Variant); ok {
			for _, cid := range []uint16{qcyCompanyID, qcyCompanyIDAlt} {
				if v, exists := mfg[cid]; exists {
					if raw, ok := v.Value().([]byte); ok {
						if pv, pm, pb, okAdv := parseAdvData(raw); okAdv {
							vid, cmac, bat = pv, pm, pb
							matched = true
						}
					}
				}
			}
		}

		if !matched {
			continue
		}
		if bestPath == "" || (connected && !bestConnected) {
			bestPath = p
			bestAddr = addr
			bestClassic = cmac
			bestVendor = vid
			bestBat = bat
			bestConnected = connected
		}
	}
	return bestPath, bestAddr, bestClassic, bestVendor, bestBat, bestPath != ""
}

func discoverAndConnect(ctx context.Context, targetAddr string, scanTimeout time.Duration) (*bleClient, error) {
	conn, err := dialBlueZ()
	if err != nil {
		return nil, fmt.Errorf("connect system D-Bus: %w", err)
	}
	objs, err := getManagedObjects(conn)
	if err != nil {
		return nil, fmt.Errorf("query BlueZ objects: %w", err)
	}
	devPath, addr, cmac, vid, advBat, found := matchQCYDevice(objs, targetAddr)
	if !found {
		adapterPath, err := findAdapter(objs)
		if err != nil {
			return nil, err
		}
		adapter := conn.Object(bluezService, adapterPath)
		_ = adapter.Call(adapterInterface+".SetDiscoveryFilter", 0, map[string]dbus.Variant{
			"Transport": dbus.MakeVariant("le"),
		}).Err
		if err := adapter.Call(adapterInterface+".StartDiscovery", 0).Err; err != nil {
			// Discovery may already be active; continue polling.
			_ = err
		}
		defer func() {
			_ = adapter.Call(adapterInterface+".StopDiscovery", 0).Err
		}()

		deadline := time.Now().Add(scanTimeout)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for !found && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-ticker.C:
				objs, err = getManagedObjects(conn)
				if err != nil {
					continue
				}
				devPath, addr, cmac, vid, advBat, found = matchQCYDevice(objs, targetAddr)
			}
		}
		if !found {
			return nil, fmt.Errorf("QCY earbuds not found during LE scan")
		}
	}

	devObj := conn.Object(bluezService, devPath)
	var connected bool
	_ = devObj.Call(propsInterface+".Get", 0, deviceInterface, "Connected").Store(&connected)
	if !connected {
		if err := devObj.Call(deviceInterface+".Connect", 0).Err; err != nil {
			if strings.Contains(err.Error(), "InProgress") || strings.Contains(err.Error(), "In Progress") {
				waitDeadline := time.Now().Add(10 * time.Second)
				for !connected && time.Now().Before(waitDeadline) {
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(250 * time.Millisecond):
					}
					_ = devObj.Call(propsInterface+".Get", 0, deviceInterface, "Connected").Store(&connected)
				}
			}
			if !connected {
				return nil, fmt.Errorf("connect %s: %w", addr, err)
			}
		}
	}

	// Wait for GATT ServicesResolved.
	resolveDeadline := time.Now().Add(10 * time.Second)
	var resolved bool
	for time.Now().Before(resolveDeadline) {
		_ = devObj.Call(propsInterface+".Get", 0, deviceInterface, "ServicesResolved").Store(&resolved)
		if resolved {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !resolved {
		return nil, fmt.Errorf("timed out waiting for GATT services on %s", addr)
	}

	objs, err = getManagedObjects(conn)
	if err != nil {
		return nil, err
	}
	paths := resolveGATTPaths(objs, devPath)
	if paths.write == "" || paths.notify == "" {
		return nil, fmt.Errorf("QCY GATT service %s not found on %s", qcyServiceUUID, addr)
	}

	return &bleClient{
		conn:       conn,
		devPath:    devPath,
		addr:       addr,
		classicMAC: cmac,
		vendorID:   vid,
		advBat:     advBat,
		paths:      paths,
	}, nil
}

func resolveGATTPaths(objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant, devPath dbus.ObjectPath) gattPaths {
	prefix := string(devPath) + "/"
	var qcySvcPath dbus.ObjectPath
	for p, ifaces := range objs {
		if !strings.HasPrefix(string(p), prefix) {
			continue
		}
		if svc, ok := ifaces["org.bluez.GattService1"]; ok {
			if u, _ := svc["UUID"].Value().(string); strings.EqualFold(u, qcyServiceUUID) {
				qcySvcPath = p
				break
			}
		}
	}
	var out gattPaths
	qcyPrefix := string(qcySvcPath) + "/"
	for p, ifaces := range objs {
		if !strings.HasPrefix(string(p), prefix) {
			continue
		}
		ch, ok := ifaces[gattCharIface]
		if !ok {
			continue
		}
		u, _ := ch["UUID"].Value().(string)
		u = strings.ToLower(u)
		if qcySvcPath != "" && strings.HasPrefix(string(p), qcyPrefix) {
			switch u {
			case charWriteUUID:
				out.write = p
			case charNotifyUUID:
				out.notify = p
			case charKeysUUID:
				out.keys = p
			case charVersionUUID:
				out.version = p
			case charBatteryUUID:
				out.battery = p
			}
		}
		if u == charDevNameUUID && out.devName == "" {
			out.devName = p
		}
	}
	return out
}

func (c *bleClient) startNotify(cb func(uuid string, data []byte)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onNotify = cb
	if c.notified {
		return nil
	}
	c.sigCh = make(chan *dbus.Signal, 64)
	c.stopCh = make(chan struct{})
	c.conn.Signal(c.sigCh)

	pathToUUID := map[dbus.ObjectPath]string{}
	targets := []struct {
		p dbus.ObjectPath
		u string
	}{
		{c.paths.notify, charNotifyUUID},
		{c.paths.battery, charBatteryUUID},
	}
	for _, tgt := range targets {
		if tgt.p == "" {
			continue
		}
		pathToUUID[tgt.p] = tgt.u
		_ = c.conn.AddMatchSignal(
			dbus.WithMatchSender(bluezService),
			dbus.WithMatchInterface(propsInterface),
			dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchObjectPath(tgt.p),
		)
		obj := c.conn.Object(bluezService, tgt.p)
		_ = obj.Call(gattCharIface+".StartNotify", 0).Err
	}

	// Also watch device disconnect so watch mode can reconnect promptly.
	_ = c.conn.AddMatchSignal(
		dbus.WithMatchSender(bluezService),
		dbus.WithMatchInterface(propsInterface),
		dbus.WithMatchMember("PropertiesChanged"),
		dbus.WithMatchObjectPath(c.devPath),
	)

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		for {
			select {
			case <-c.stopCh:
				return
			case sig, ok := <-c.sigCh:
				if !ok {
					return
				}
				if sig.Name != propsInterface+".PropertiesChanged" || len(sig.Body) < 2 {
					continue
				}
				changed, ok := sig.Body[1].(map[string]dbus.Variant)
				if !ok {
					continue
				}
				if sig.Path == c.devPath {
					if v, exists := changed["Connected"]; exists {
						if b, ok := v.Value().(bool); ok && !b {
							if c.onNotify != nil {
								c.onNotify("disconnect", nil)
							}
						}
					}
					continue
				}
				u, ok := pathToUUID[sig.Path]
				if !ok {
					continue
				}
				if v, exists := changed["Value"]; exists {
					if raw, ok := v.Value().([]byte); ok {
						if c.onNotify != nil {
							c.onNotify(u, raw)
						}
					}
				}
			}
		}
	}()
	c.notified = true
	return nil
}

func (c *bleClient) stopNotify() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.notified {
		return
	}
	close(c.stopCh)
	c.conn.RemoveSignal(c.sigCh)
	c.wg.Wait()
	for _, p := range []dbus.ObjectPath{c.paths.notify, c.paths.battery} {
		if p != "" {
			_ = c.conn.Object(bluezService, p).Call(gattCharIface+".StopNotify", 0).Err
		}
	}
	c.notified = false
}

func (c *bleClient) readChar(p dbus.ObjectPath) ([]byte, error) {
	if p == "" {
		return nil, fmt.Errorf("characteristic unavailable")
	}
	var out []byte
	err := c.conn.Object(bluezService, p).Call(gattCharIface+".ReadValue", 0, map[string]dbus.Variant{}).Store(&out)
	return out, err
}

func (c *bleClient) writeCmd(p dbus.ObjectPath, data []byte) error {
	if p == "" {
		return fmt.Errorf("characteristic unavailable")
	}
	return c.conn.Object(bluezService, p).Call(gattCharIface+".WriteValue", 0, data, map[string]dbus.Variant{
		"type": dbus.MakeVariant("command"),
	}).Err
}

func (c *bleClient) readInitialState(st *DeviceState) {
	st.Connected = true
	st.Control = true
	st.Address = c.addr
	st.ClassicAddress = c.classicMAC
	st.VendorID = c.vendorID
	if c.advBat != nil {
		st.Battery = c.advBat
	}

	if raw, err := c.readChar(c.paths.devName); err == nil && len(raw) > 0 {
		st.Name = strings.TrimRight(string(raw), "\x00")
	}
	if raw, err := c.readChar(c.paths.version); err == nil {
		if l, r, comb, err := parseVersion(raw); err == nil {
			st.FirmwareLeft, st.FirmwareRight, st.Firmware = l, r, comb
		}
	}
	if raw, err := c.readChar(c.paths.battery); err == nil {
		if b, err := parseBattery(raw); err == nil {
			st.Battery = b
		}
	}
	if raw, err := c.readChar(c.paths.keys); err == nil && len(raw) >= 2 {
		st.Keys = parseKeys(raw)
	}
	if raw, err := c.readChar(c.paths.notify); err == nil {
		if tlvs, err := decodeTLVFrame(raw); err == nil {
			for _, tv := range tlvs {
				st.applyTLV(tv)
			}
		}
	}
}

func (c *bleClient) queryExtraCommands(wait time.Duration) {
	// Fields not included in the default 00001002 snapshot.
	for _, cid := range []byte{cmdPairName, cmdPowerMgr, cmdMultiEQ2, cmdVolume} {
		_ = c.writeCmd(c.paths.write, cmdRequest(cid))
		time.Sleep(wait)
	}
}

func (c *bleClient) close() {
	c.stopNotify()
}
