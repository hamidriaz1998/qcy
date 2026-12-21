package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func usage() {
	fmt.Fprintf(os.Stderr, `qcy - Control QCY Bluetooth earbuds over BlueZ GATT

Usage:
  qcy [--addr MAC] <command> [args...]

Commands:
  status [--json]                     Read full device state
  watch                               Stream JSON state lines; accept commands on stdin
  mode | anc <off|anc|adaptive|indoor|commute|noisy|wind|transparency|vocal> [level|subScene level]
  transparency <1-6|vocal>            Set transparency level (1-6) or vocal enhance
  game <on|off>                       Low-latency game mode
  sleep <on|off>                      Sleep mode
  ldac <on|off>                       LDAC codec switch
  multipoint <on|off>                 Dual-device connection
  wear <on|off> [musicIdx] [ancIdx]   In-ear wear detection
  inear-sens <level>                  In-ear detection sensitivity
  prompt-volume <0-15>                Voice prompt tone volume
  voice-lang <code>                   Voice prompt language code (e.g. WQ00)
  balance <0-100>                     L/R sound balance (50 = center)
  volume <left> [right]               Earbud volume
  auto-off <minutes|off>              Auto power-off timer (off = 65535/never)
  name <new-name>                     Rename Bluetooth pairing name (max 32 UTF-8 bytes)
  eq                                  Show 20-band parametric EQ
  eq set <type> <masterGain> [freq:gain:q:type ...]
  eq reset                            Flat EQ (0 dB master gain, no bands)
  key <gesture> <action>              Remap a touch gesture
  find <on|off>                       Flash earbud LEDs (find buds)
  raw <cmd-hex> [data-hex...]         Send a raw TLV command (advanced)

Gestures:
  tap-left, tap-right, double-left, double-right,
  triple-left, triple-right, quad-left, quad-right, hold-left, hold-right

Actions:
  none, play-pause, previous, next, assistant, volume-up, volume-down,
  game-mode, transparency-toggle, anc, eq-cycle, eq-toggle
`)
}

func parseOnOff(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "on", "1", "true", "enable", "enabled":
		return true, nil
	case "off", "0", "2", "false", "disable", "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("expected on or off, got %q", s)
	}
}

func parseU8(s string) (byte, error) {
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 || v > 255 {
		return 0, fmt.Errorf("expected 0..255, got %q", s)
	}
	return byte(v), nil
}

func applyCommand(c *bleClient, st *DeviceState, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("empty command")
	}
	switch strings.ToLower(args[0]) {
	case "refresh":
		c.readInitialState(st)
		c.queryExtraCommands(80 * time.Millisecond)
		return nil

	case "mode", "anc":
		if len(args) < 2 {
			return fmt.Errorf("usage: mode <off|anc|adaptive|indoor|commute|noisy|wind|transparency|vocal> [level | subScene level]")
		}
		target := args[1]
		extra := args[2:]
		// Allow `qcy anc indoor 2` or `qcy mode anc adaptive` as well as `qcy mode anc 1 2`.
		if len(extra) >= 1 {
			if _, _, _, err := parseANCMode(extra[0]); err == nil && strings.EqualFold(target, "anc") {
				target = extra[0]
				extra = extra[1:]
			}
		}
		m, sub, lvl, err := parseANCMode(target)
		if err != nil {
			return err
		}
		if len(extra) == 1 {
			if lvl, err = parseU8(extra[0]); err != nil {
				return err
			}
		} else if len(extra) >= 2 {
			if sub, err = parseU8(extra[0]); err != nil {
				return err
			}
			if lvl, err = parseU8(extra[1]); err != nil {
				return err
			}
		}
		lvl = clampANCLevel(m, sub, lvl)
		if err := c.writeCmd(c.paths.write, cmdSetANC(m, sub, lvl)); err != nil {
			return err
		}
		time.Sleep(800 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdANCSetting))

	case "transparency", "transparent":
		if len(args) < 2 {
			return fmt.Errorf("usage: transparency <1-6|vocal>")
		}
		sub := transSceneAmbient
		var lvl byte
		if strings.EqualFold(args[1], "vocal") || strings.EqualFold(args[1], "voice") {
			sub = transSceneVocal
		} else {
			var err error
			if lvl, err = parseU8(args[1]); err != nil {
				return err
			}
		}
		lvl = clampANCLevel(ancModeTransparency, sub, lvl)
		if err := c.writeCmd(c.paths.write, cmdSetANC(ancModeTransparency, sub, lvl)); err != nil {
			return err
		}
		time.Sleep(800 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdANCSetting))

	case "game":
		if len(args) < 2 {
			return fmt.Errorf("usage: game <on|off>")
		}
		on, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		if err := c.writeCmd(c.paths.write, cmdSetBool12(cmdGameMode, on)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdGameMode))

	case "sleep":
		if len(args) < 2 {
			return fmt.Errorf("usage: sleep <on|off>")
		}
		on, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		if err := c.writeCmd(c.paths.write, cmdSetBool12(cmdSleepMode, on)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdSleepMode))

	case "ldac":
		if len(args) < 2 {
			return fmt.Errorf("usage: ldac <on|off>")
		}
		on, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		if err := c.writeCmd(c.paths.write, cmdSetBool10(cmdLDAC, on)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdLDAC))

	case "multipoint":
		if len(args) < 2 {
			return fmt.Errorf("usage: multipoint <on|off>")
		}
		on, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		if err := c.writeCmd(c.paths.write, cmdSetBool10(cmdMoreDevice, on)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdMoreDevice))

	case "wear":
		if len(args) < 2 {
			return fmt.Errorf("usage: wear <on|off> [musicIdx] [ancIdx]")
		}
		on, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		musicIdx := byte(1)
		ancIdx := byte(1)
		if st != nil && st.WearDetect != nil {
			musicIdx = byte(st.WearDetect.MusicIndex)
			ancIdx = byte(st.WearDetect.ANCIndex)
		}
		if len(args) >= 3 {
			if musicIdx, err = parseU8(args[2]); err != nil {
				return err
			}
		}
		if len(args) >= 4 {
			if ancIdx, err = parseU8(args[3]); err != nil {
				return err
			}
		}
		if err := c.writeCmd(c.paths.write, cmdSetWearDetect(on, musicIdx, ancIdx)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdWearDetect))

	case "inear-sens":
		if len(args) < 2 {
			return fmt.Errorf("usage: inear-sens <level>")
		}
		lvl, err := parseU8(args[1])
		if err != nil {
			return err
		}
		if err := c.writeCmd(c.paths.write, cmdSetInEarSensitivity(lvl)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdInEarSens))

	case "prompt-volume":
		if len(args) < 2 {
			return fmt.Errorf("usage: prompt-volume <0-15>")
		}
		lvl, err := parseU8(args[1])
		if err != nil {
			return err
		}
		max := byte(15)
		if st != nil && st.PromptVolume != nil && st.PromptVolume.Max > 0 {
			max = byte(st.PromptVolume.Max)
		}
		if lvl > max {
			lvl = max
		}
		if err := c.writeCmd(c.paths.write, cmdSetToneVolume(lvl)); err != nil {
			return err
		}
		time.Sleep(250 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdToneVolume))

	case "voice-lang":
		if len(args) < 2 {
			return fmt.Errorf("usage: voice-lang <code>")
		}
		if err := c.writeCmd(c.paths.write, cmdSetVoiceLang(args[1])); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdVoiceName))

	case "balance":
		if len(args) < 2 {
			return fmt.Errorf("usage: balance <0-100>")
		}
		v, err := parseU8(args[1])
		if err != nil {
			return err
		}
		if err := c.writeCmd(c.paths.write, cmdSetBalance(v)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdBalance))

	case "volume":
		if len(args) < 2 {
			return fmt.Errorf("usage: volume <left> [right]")
		}
		l, err := parseU8(args[1])
		if err != nil {
			return err
		}
		r := l
		if len(args) >= 3 {
			if r, err = parseU8(args[2]); err != nil {
				return err
			}
		}
		if err := c.writeCmd(c.paths.write, cmdSetVolume(l, r)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdVolume))

	case "auto-off":
		if len(args) < 2 {
			return fmt.Errorf("usage: auto-off <minutes|off>")
		}
		var mins uint16
		if strings.EqualFold(args[1], "off") || strings.EqualFold(args[1], "never") {
			mins = 0xFFFF
		} else {
			v, err := strconv.Atoi(args[1])
			if err != nil || v < 0 || v > 65535 {
				return fmt.Errorf("expected minutes 0..65535 or off, got %q", args[1])
			}
			mins = uint16(v)
		}
		if err := c.writeCmd(c.paths.write, cmdSetAutoPowerOff(mins)); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdPowerMgr))

	case "name":
		if len(args) < 2 {
			return fmt.Errorf("usage: name <new-name>")
		}
		name := strings.Join(args[1:], " ")
		pkt, err := cmdSetPairName(name)
		if err != nil {
			return err
		}
		if err := c.writeCmd(c.paths.write, pkt); err != nil {
			return err
		}
		time.Sleep(150 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdPairName))

	case "eq":
		if len(args) == 1 {
			return c.writeCmd(c.paths.write, cmdRequest(cmdMultiEQ2))
		}
		switch strings.ToLower(args[1]) {
		case "reset", "flat":
			if err := c.writeCmd(c.paths.write, encodeMultiEQ2(EQState{Type: 0, MasterGain: 0, TotalSlots: 20})); err != nil {
				return err
			}
		case "set":
			if len(args) < 4 {
				return fmt.Errorf("usage: eq set <type> <masterGain> [freq:gain:q:type ...]")
			}
			eqType, err := parseU8(args[2])
			if err != nil {
				return err
			}
			mg, err := strconv.ParseFloat(args[3], 64)
			if err != nil {
				return fmt.Errorf("bad masterGain %q: %w", args[3], err)
			}
			var bands []EQBand
			for _, spec := range args[4:] {
				parts := strings.Split(spec, ":")
				if len(parts) < 3 || len(parts) > 4 {
					return fmt.Errorf("bad band %q (expected freq:gain:q[:type])", spec)
				}
				freq, err := strconv.Atoi(parts[0])
				if err != nil || freq < 1 || freq > 65535 {
					return fmt.Errorf("bad band freq in %q", spec)
				}
				gain, err := strconv.ParseFloat(parts[1], 64)
				if err != nil {
					return fmt.Errorf("bad band gain in %q", spec)
				}
				q, err := strconv.ParseFloat(parts[2], 64)
				if err != nil {
					return fmt.Errorf("bad band q in %q", spec)
				}
				ft := byte(2)
				if len(parts) == 4 {
					if ft, err = parseU8(parts[3]); err != nil {
						return err
					}
				}
				bands = append(bands, EQBand{Freq: uint16(freq), Gain: gain, Q: q, Type: ft})
			}
			if err := c.writeCmd(c.paths.write, encodeMultiEQ2(EQState{Type: eqType, MasterGain: mg, Bands: bands, TotalSlots: 20})); err != nil {
				return err
			}
		case "json":
			if len(args) < 3 {
				return fmt.Errorf("usage: eq json '<json>'")
			}
			var eq EQState
			if err := json.Unmarshal([]byte(strings.Join(args[2:], " ")), &eq); err != nil {
				return err
			}
			if err := c.writeCmd(c.paths.write, encodeMultiEQ2(eq)); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown eq subcommand %q (use: set, json, reset)", args[1])
		}
		time.Sleep(150 * time.Millisecond)
		return c.writeCmd(c.paths.write, cmdRequest(cmdMultiEQ2))

	case "key":
		if len(args) < 3 {
			return fmt.Errorf("usage: key <gesture> <action>")
		}
		kid, ok := keyNameToID[strings.ToLower(args[1])]
		if !ok {
			return fmt.Errorf("unknown gesture %q", args[1])
		}
		aid, ok := actionNameToID[strings.ToLower(args[2])]
		if !ok {
			return fmt.Errorf("unknown action %q", args[2])
		}
		if err := c.writeCmd(c.paths.keys, cmdSetKey(kid, aid)); err != nil {
			return err
		}
		time.Sleep(150 * time.Millisecond)
		if raw, err := c.readChar(c.paths.keys); err == nil && st != nil {
			st.Keys = parseKeys(raw)
		}
		return nil

	case "find":
		if len(args) < 2 {
			return fmt.Errorf("usage: find <on|off>")
		}
		on, err := parseOnOff(args[1])
		if err != nil {
			return err
		}
		return c.writeCmd(c.paths.write, cmdSetBool10(cmdLightFlash, on))

	case "raw":
		if len(args) < 2 {
			return fmt.Errorf("usage: raw <cmd-hex> [data-hex...]")
		}
		cidVal, err := strconv.ParseUint(strings.TrimPrefix(args[1], "0x"), 16, 8)
		if err != nil {
			return err
		}
		var data []byte
		for _, hx := range args[2:] {
			b, err := strconv.ParseUint(strings.TrimPrefix(hx, "0x"), 16, 8)
			if err != nil {
				return err
			}
			data = append(data, byte(b))
		}
		return c.writeCmd(c.paths.write, encodeTLVFrame(TLV{Cmd: byte(cidVal), Data: data}))

	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func emitJSON(st DeviceState) {
	b, _ := json.Marshal(st)
	fmt.Println(string(b))
}

func printHumanStatus(st DeviceState) {
	fmt.Printf("%s (%s)  fw=%s  vendor=0x%04X\n", st.Name, st.Address, st.Firmware, st.VendorID)
	if st.Battery != nil {
		fmt.Printf("Battery:  L=%d%%%s  R=%d%%%s  Case=%d%%%s\n",
			st.Battery.Left, chargeFlag(st.Battery.LeftCharging),
			st.Battery.Right, chargeFlag(st.Battery.RightCharging),
			st.Battery.Case, chargeFlag(st.Battery.CaseCharging))
	}
	if st.ANC != nil {
		scene := st.ANC.Scene
		if scene != "" && scene != st.ANC.Mode {
			fmt.Printf("ANC:      %s / %s (mode=%d subScene=%d level=%d", st.ANC.Mode, scene, st.ANC.ModeID, st.ANC.SubScene, st.ANC.Level)
		} else {
			fmt.Printf("ANC:      %s (mode=%d subScene=%d level=%d", st.ANC.Mode, st.ANC.ModeID, st.ANC.SubScene, st.ANC.Level)
		}
		if st.ANC.MaxLevel > 0 {
			fmt.Printf(", range %d..%d", st.ANC.MinLevel, st.ANC.MaxLevel)
		}
		fmt.Println(")")
	}
	fmt.Printf("Switches: game=%s sleep=%s ldac=%s multipoint=%s wear=%s\n",
		fmtBoolPtr(st.Switches.Game), fmtBoolPtr(st.Switches.Sleep),
		fmtBoolPtr(st.Switches.LDAC), fmtBoolPtr(st.Switches.Multipoint), fmtBoolPtr(st.Switches.Wear))
	if st.WearDetect != nil {
		fmt.Printf("Wear:     enabled=%v musicIdx=%d ancIdx=%d", st.WearDetect.Enabled, st.WearDetect.MusicIndex, st.WearDetect.ANCIndex)
		if st.InEarSens != nil {
			fmt.Printf(" sensitivity=%d", *st.InEarSens)
		}
		fmt.Println()
	}
	if st.Volume != nil {
		fmt.Printf("Volume:   L=%d R=%d (max %d)\n", st.Volume.Left, st.Volume.Right, st.Volume.Max)
	}
	if st.PromptVolume != nil {
		fmt.Printf("Prompt:   %d / %d  lang=%s\n", st.PromptVolume.Level, st.PromptVolume.Max, st.VoiceLang)
	}
	if st.Balance != nil {
		fmt.Printf("Balance:  %d (50 = center)\n", *st.Balance)
	}
	if st.AutoPowerOff != nil {
		if st.AutoPowerOff.Disabled {
			fmt.Println("AutoOff:  disabled")
		} else {
			fmt.Printf("AutoOff:  %d min (remaining %d min)\n", st.AutoPowerOff.Minutes, st.AutoPowerOff.Remaining)
		}
	}
	if st.StandbyRaw != "" {
		fmt.Printf("Standby:  0x%s\n", st.StandbyRaw)
	}
	if st.EQ != nil {
		fmt.Printf("EQ:       type=%d masterGain=%.2f dB bands=%d/%d\n", st.EQ.Type, st.EQ.MasterGain, len(st.EQ.Bands), st.EQ.TotalSlots)
		for _, b := range st.EQ.Bands {
			fmt.Printf("          %5d Hz  %+6.2f dB  Q=%.2f  type=%d\n", b.Freq, b.Gain, b.Q, b.Type)
		}
	}
	if len(st.Keys) > 0 {
		fmt.Println("Gestures:")
		for _, k := range []string{"tap-left", "tap-right", "double-left", "double-right", "triple-left", "triple-right", "quad-left", "quad-right", "hold-left", "hold-right"} {
			if v, ok := st.Keys[k]; ok {
				fmt.Printf("          %-13s %s\n", k, v)
			}
		}
	}
}

func chargeFlag(c bool) string {
	if c {
		return "+"
	}
	return ""
}

func fmtBoolPtr(p *bool) string {
	if p == nil {
		return "?"
	}
	if *p {
		return "on"
	}
	return "off"
}

func runWatch(ctx context.Context, addr string) {
	cmdCh := make(chan string, 32)
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line != "" {
				cmdCh <- line
			}
		}
	}()

	for {
		if ctx.Err() != nil {
			return
		}
		emitJSON(DeviceState{Connected: false, Control: false})
		client, err := discoverAndConnect(ctx, addr, 10*time.Second)
		if err != nil {
			emitJSON(DeviceState{Connected: false, Control: false, Error: err.Error()})
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}

		var mu sync.Mutex
		var st DeviceState
		disconnected := make(chan struct{}, 1)

		_ = client.startNotify(func(uuid string, data []byte) {
			mu.Lock()
			defer mu.Unlock()
			switch uuid {
			case "disconnect":
				select {
				case disconnected <- struct{}{}:
				default:
				}
				return
			case charBatteryUUID:
				if b, err := parseBattery(data); err == nil {
					st.Battery = b
				}
			case charNotifyUUID:
				if tlvs, err := decodeTLVFrame(data); err == nil {
					for _, tv := range tlvs {
						st.applyTLV(tv)
					}
				}
			}
			emitJSON(st)
		})

		mu.Lock()
		client.readInitialState(&st)
		emitJSON(st)
		mu.Unlock()

		client.queryExtraCommands(90 * time.Millisecond)

		poll := time.NewTicker(30 * time.Second)
		alive := true
		for alive {
			select {
			case <-ctx.Done():
				poll.Stop()
				client.close()
				return
			case <-disconnected:
				alive = false
			case <-poll.C:
				if raw, err := client.readChar(client.paths.battery); err == nil {
					mu.Lock()
					if b, err := parseBattery(raw); err == nil {
						st.Battery = b
						emitJSON(st)
					}
					mu.Unlock()
				}
			case line := <-cmdCh:
				parts := strings.Fields(line)
				mu.Lock()
				if err := applyCommand(client, &st, parts); err != nil {
					st.Error = err.Error()
					emitJSON(st)
					st.Error = ""
				} else {
					emitJSON(st)
				}
				mu.Unlock()
			}
		}
		poll.Stop()
		client.close()
	}
}

func main() {
	addr := os.Getenv("QCY_ADDR")
	args := os.Args[1:]
flagLoop:
	for len(args) > 0 && strings.HasPrefix(args[0], "--") {
		switch args[0] {
		case "--addr":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, "--addr requires a MAC address")
				os.Exit(2)
			}
			addr = args[1]
			args = args[2:]
		case "--help", "-h":
			usage()
			return
		default:
			break flagLoop
		}
	}
	if len(args) == 0 {
		args = []string{"status"}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if args[0] == "watch" {
		runWatch(ctx, addr)
		return
	}

	jsonOut := false
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--json" {
			jsonOut = true
		} else {
			filtered = append(filtered, a)
		}
	}
	args = filtered

	client, err := discoverAndConnect(ctx, addr, 10*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer client.close()

	var mu sync.Mutex
	var st DeviceState
	_ = client.startNotify(func(uuid string, data []byte) {
		mu.Lock()
		defer mu.Unlock()
		switch uuid {
		case charBatteryUUID:
			if b, err := parseBattery(data); err == nil {
				st.Battery = b
			}
		case charNotifyUUID:
			if tlvs, err := decodeTLVFrame(data); err == nil {
				for _, tv := range tlvs {
					st.applyTLV(tv)
				}
			}
		}
	})

	mu.Lock()
	client.readInitialState(&st)
	mu.Unlock()
	client.queryExtraCommands(100 * time.Millisecond)
	time.Sleep(350 * time.Millisecond)

	if args[0] != "status" && !(args[0] == "eq" && len(args) == 1) {
		mu.Lock()
		err := applyCommand(client, &st, args)
		mu.Unlock()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		time.Sleep(300 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if jsonOut {
		emitJSON(st)
		return
	}
	printHumanStatus(st)
}
