package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	qcyCompanyID     uint16 = 0x521C
	qcyCompanyIDAlt  uint16 = 0x522C
	qcyServiceUUID          = "0000a001-0000-1000-8000-00805f9b34fb"
	charWriteUUID           = "00001001-0000-1000-8000-00805f9b34fb"
	charNotifyUUID          = "00001002-0000-1000-8000-00805f9b34fb"
	charKeysUUID            = "0000000d-0000-1000-8000-00805f9b34fb"
	charVersionUUID         = "00000007-0000-1000-8000-00805f9b34fb"
	charBatteryUUID         = "00000008-0000-1000-8000-00805f9b34fb"
	charDevNameUUID         = "00002a00-0000-1000-8000-00805f9b34fb"
	tlvSOF           byte   = 0xFF
)

// TLV command IDs confirmed against QCY APK v4.0.7 and live Wuqi (0x5D45, v3.0.13) firmware.
const (
	cmdMusicAction byte = 0x04
	cmdLightFlash  byte = 0x05
	cmdVolume      byte = 0x08
	cmdGameMode    byte = 0x09
	cmdSleepMode   byte = 0x10
	cmdPowerMgr    byte = 0x14
	cmdBalance     byte = 0x16
	cmdANCSetting  byte = 0x17
	cmdPairName    byte = 0x18
	cmdVoiceName   byte = 0x19
	cmdToneVolume  byte = 0x1D
	cmdStandby     byte = 0x1F
	cmdMultiEQ2    byte = 0x22
	cmdLDAC        byte = 0x23
	cmdMoreDevice  byte = 0x24
	cmdWearDetect  byte = 0x2C
	cmdInEarSens   byte = 0x48
	cmdRequestData byte = 0xFE
)

// ANC mode IDs (CMD 0x17 byte 0) and sub-scenes (byte 1) confirmed live on 0x5D45 v3.0.13:
//
//	Normal:       (2, 0, 0)
//	ANC Scene 1:  (1, 1, 0..2)
//	ANC Scene 2:  (1, 2, 0..2)
//	ANC Scene 3:  (1, 3, 0..2)
//	ANC Wind:     (1, 4, 0)
//	ANC Adaptive: (1, 5, 0)
//	Transparency: (3, 1, 1..6)
//	Vocal trans:  (3, 2, 0)
const (
	ancModeANC          byte = 1
	ancModeNormal       byte = 2
	ancModeTransparency byte = 3

	ancScene1        byte = 1
	ancScene2        byte = 2
	ancScene3        byte = 3
	ancSceneWind     byte = 4
	ancSceneAdaptive byte = 5

	transSceneAmbient byte = 1
	transSceneVocal   byte = 2
)

// Gesture key IDs (char 0000000d).
var keyIDToName = map[byte]string{
	1:  "tap-left",
	2:  "tap-right",
	3:  "double-left",
	4:  "double-right",
	5:  "triple-left",
	6:  "triple-right",
	7:  "quad-left",
	8:  "quad-right",
	9:  "hold-left",
	10: "hold-right",
}

var keyNameToID = invertByteMap(keyIDToName)

// Gesture action IDs (from FunCons.kt).
var actionIDToName = map[byte]string{
	0:  "none",
	1:  "play-pause",
	2:  "previous",
	3:  "next",
	4:  "assistant",
	5:  "volume-up",
	6:  "volume-down",
	7:  "game-mode",
	10: "transparency-toggle",
	11: "anc",
	12: "eq-cycle",
	13: "eq-toggle",
}

var actionNameToID = invertByteMap(actionIDToName)

func invertByteMap(m map[byte]string) map[string]byte {
	out := make(map[string]byte, len(m))
	for k, v := range m {
		out[v] = k
	}
	return out
}

type TLV struct {
	Cmd  byte
	Data []byte
}

func encodeTLVFrame(items ...TLV) []byte {
	total := 0
	for _, it := range items {
		total += 2 + len(it.Data)
	}
	buf := make([]byte, 2+total)
	buf[0] = tlvSOF
	buf[1] = byte(total)
	pos := 2
	for _, it := range items {
		buf[pos] = it.Cmd
		buf[pos+1] = byte(len(it.Data))
		copy(buf[pos+2:], it.Data)
		pos += 2 + len(it.Data)
	}
	return buf
}

func decodeTLVFrame(frame []byte) ([]TLV, error) {
	if len(frame) < 4 {
		return nil, fmt.Errorf("tlv frame too short: %d bytes", len(frame))
	}
	if frame[0] != tlvSOF {
		return nil, fmt.Errorf("unexpected SOF: 0x%02x", frame[0])
	}
	payloadLen := int(frame[1])
	if len(frame) != payloadLen+2 {
		return nil, fmt.Errorf("tlv length mismatch: header=%d actual=%d", payloadLen+2, len(frame))
	}
	var out []TLV
	pos := 2
	for pos+2 <= len(frame) {
		cmd := frame[pos]
		dlen := int(frame[pos+1])
		pos += 2
		if pos+dlen > len(frame) {
			return nil, fmt.Errorf("tlv cmd 0x%02x overflows frame (need %d, have %d)", cmd, dlen, len(frame)-pos)
		}
		data := make([]byte, dlen)
		copy(data, frame[pos:pos+dlen])
		out = append(out, TLV{Cmd: cmd, Data: data})
		pos += dlen
	}
	return out, nil
}

func cmdRequest(cid byte) []byte {
	return encodeTLVFrame(TLV{Cmd: cmdRequestData, Data: []byte{cid}})
}

func cmdSetANC(mode byte, subScene, level byte) []byte {
	return encodeTLVFrame(TLV{Cmd: cmdANCSetting, Data: []byte{mode, subScene, level}})
}

func cmdSetBool12(cid byte, on bool) []byte {
	v := byte(2)
	if on {
		v = 1
	}
	return encodeTLVFrame(TLV{Cmd: cid, Data: []byte{v}})
}

func cmdSetBool10(cid byte, on bool) []byte {
	v := byte(0)
	if on {
		v = 1
	}
	return encodeTLVFrame(TLV{Cmd: cid, Data: []byte{v}})
}

func cmdSetWearDetect(enable bool, musicIndex, ancIndex byte) []byte {
	e := byte(0)
	if enable {
		e = 1
	}
	return encodeTLVFrame(TLV{Cmd: cmdWearDetect, Data: []byte{e, musicIndex, ancIndex}})
}

func cmdSetInEarSensitivity(level byte) []byte {
	return encodeTLVFrame(TLV{Cmd: cmdInEarSens, Data: []byte{level}})
}

func cmdSetToneVolume(level byte) []byte {
	return encodeTLVFrame(TLV{Cmd: cmdToneVolume, Data: []byte{level, 0}})
}

func cmdSetVoiceLang(code string) []byte {
	return encodeTLVFrame(TLV{Cmd: cmdVoiceName, Data: []byte(code)})
}

func cmdSetBalance(value byte) []byte {
	if value > 100 {
		value = 100
	}
	return encodeTLVFrame(TLV{Cmd: cmdBalance, Data: []byte{value}})
}

func cmdSetVolume(left, right byte) []byte {
	return encodeTLVFrame(TLV{Cmd: cmdVolume, Data: []byte{left, right, 0}})
}

func cmdSetAutoPowerOff(minutes uint16) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint16(b[0:2], minutes)
	return encodeTLVFrame(TLV{Cmd: cmdPowerMgr, Data: b})
}

func cmdSetPairName(name string) ([]byte, error) {
	raw := []byte(name)
	if len(raw) == 0 || len(raw) > 32 {
		return nil, fmt.Errorf("device name must be 1..32 UTF-8 bytes (got %d)", len(raw))
	}
	return encodeTLVFrame(TLV{Cmd: cmdPairName, Data: raw}), nil
}

func cmdSetKey(keyID, funcID byte) []byte {
	return []byte{keyID, funcID}
}

func cmdSetKeys(pairs map[byte]byte) []byte {
	ids := make([]byte, 0, len(pairs))
	for k := range pairs {
		ids = append(ids, k)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	buf := make([]byte, 0, len(ids)*2)
	for _, id := range ids {
		buf = append(buf, id, pairs[id])
	}
	return buf
}

// State structs serialized as JSON by `qcy status` and `qcy watch`.

type BatteryState struct {
	Left          int  `json:"left"`
	Right         int  `json:"right"`
	Case          int  `json:"case"`
	LeftCharging  bool `json:"leftCharging"`
	RightCharging bool `json:"rightCharging"`
	CaseCharging  bool `json:"caseCharging"`
}

type ANCState struct {
	Mode     string `json:"mode"`
	Scene    string `json:"scene,omitempty"`
	ModeID   byte   `json:"modeId"`
	SubScene byte   `json:"subScene"`
	Level    byte   `json:"level"`
	MinLevel byte   `json:"minLevel"`
	MaxLevel byte   `json:"maxLevel"`
}

type VolumeState struct {
	Left  int `json:"left"`
	Right int `json:"right"`
	Max   int `json:"max"`
}

type PromptVolumeState struct {
	Level int `json:"level"`
	Max   int `json:"max"`
}

type WearDetectState struct {
	Enabled    bool `json:"enabled"`
	MusicIndex int  `json:"musicIndex"`
	ANCIndex   int  `json:"ancIndex"`
	ToneEnable *bool `json:"toneEnable,omitempty"`
}

type AutoPowerOffState struct {
	Minutes   int  `json:"minutes"`
	Remaining int  `json:"remaining"`
	Disabled  bool `json:"disabled"`
}

type EQBand struct {
	Freq uint16  `json:"freq"`
	Gain float64 `json:"gain"`
	Q    float64 `json:"q"`
	Type uint8   `json:"type"`
}

type EQState struct {
	Type       uint8    `json:"type"`
	MasterGain float64  `json:"masterGain"`
	Bands      []EQBand `json:"bands"`
	TotalSlots int      `json:"totalSlots"`
}

type SwitchesState struct {
	Game       *bool `json:"game,omitempty"`
	Sleep      *bool `json:"sleep,omitempty"`
	LDAC       *bool `json:"ldac,omitempty"`
	Multipoint *bool `json:"multipoint,omitempty"`
	Wear       *bool `json:"wear,omitempty"`
}

type DeviceState struct {
	Connected       bool               `json:"connected"`
	Control         bool               `json:"control"`
	Address         string             `json:"address,omitempty"`
	ClassicAddress  string             `json:"classicAddress,omitempty"`
	Name            string             `json:"name,omitempty"`
	VendorID        uint16             `json:"vendorId,omitempty"`
	Firmware        string             `json:"firmware,omitempty"`
	FirmwareLeft    string             `json:"firmwareLeft,omitempty"`
	FirmwareRight   string             `json:"firmwareRight,omitempty"`
	Mode            string             `json:"mode,omitempty"`
	ANC             *ANCState          `json:"anc,omitempty"`
	Battery         *BatteryState      `json:"battery,omitempty"`
	Switches        SwitchesState      `json:"switches"`
	WearDetect      *WearDetectState   `json:"wearDetect,omitempty"`
	InEarSens       *int               `json:"inEarSensitivity,omitempty"`
	Volume          *VolumeState       `json:"volume,omitempty"`
	PromptVolume    *PromptVolumeState `json:"promptVolume,omitempty"`
	VoiceLang       string             `json:"voiceLang,omitempty"`
	Balance         *int               `json:"balance,omitempty"`
	AutoPowerOff    *AutoPowerOffState `json:"autoPowerOff,omitempty"`
	StandbyRaw      string             `json:"standbyRaw,omitempty"`
	EQ              *EQState           `json:"eq,omitempty"`
	Keys            map[string]string  `json:"keys,omitempty"`
	Error           string             `json:"error,omitempty"`
}

func boolPtr(b bool) *bool { return &b }
func intPtr(i int) *int    { return &i }

func ancSceneInfo(modeID, subScene byte) (modeName, sceneName string, minLvl, maxLvl byte) {
	switch modeID {
	case ancModeNormal:
		return "off", "off", 0, 0
	case ancModeANC:
		switch subScene {
		case ancScene1:
			return "anc", "indoor", 0, 2
		case ancScene2:
			return "anc", "commute", 0, 2
		case ancScene3:
			return "anc", "noisy", 0, 2
		case ancSceneWind:
			return "anc", "wind", 0, 0
		case ancSceneAdaptive:
			return "adaptive", "adaptive", 0, 0
		default:
			return "anc", fmt.Sprintf("scene-%d", subScene), 0, 2
		}
	case ancModeTransparency:
		if subScene == transSceneVocal {
			return "transparency", "vocal", 0, 0
		}
		return "transparency", "ambient", 1, 6
	default:
		return fmt.Sprintf("mode-%d", modeID), "", 0, 0
	}
}

func parseANCMode(s string) (mode, subScene, defaultLevel byte, err error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "off", "normal", "none":
		return ancModeNormal, 0, 0, nil
	case "anc", "on", "nc":
		return ancModeANC, ancScene1, 0, nil
	case "indoor", "scene1", "s1":
		return ancModeANC, ancScene1, 0, nil
	case "commute", "commuting", "traffic", "scene2", "s2":
		return ancModeANC, ancScene2, 0, nil
	case "noisy", "crowd", "scene3", "s3":
		return ancModeANC, ancScene3, 0, nil
	case "wind", "anti-wind", "scene4", "s4":
		return ancModeANC, ancSceneWind, 0, nil
	case "adaptive", "auto", "scene5", "s5":
		return ancModeANC, ancSceneAdaptive, 0, nil
	case "transparency", "transparent", "pass", "passthrough", "ambient":
		return ancModeTransparency, transSceneAmbient, 1, nil
	case "vocal", "voice":
		return ancModeTransparency, transSceneVocal, 0, nil
	default:
		return 0, 0, 0, fmt.Errorf("unknown ANC mode %q (use: off, anc, indoor, commute, noisy, wind, adaptive, transparency, vocal)", s)
	}
}

func clampANCLevel(modeID, subScene, level byte) byte {
	_, _, minLvl, maxLvl := ancSceneInfo(modeID, subScene)
	if level < minLvl {
		return minLvl
	}
	if level > maxLvl {
		return maxLvl
	}
	return level
}

func parseBattery(data []byte) (*BatteryState, error) {
	if len(data) < 3 {
		return nil, fmt.Errorf("battery payload too short: %d", len(data))
	}
	return &BatteryState{
		Left:          int(data[0] & 0x7F),
		LeftCharging:  data[0]&0x80 != 0,
		Right:         int(data[1] & 0x7F),
		RightCharging: data[1]&0x80 != 0,
		Case:          int(data[2] & 0x7F),
		CaseCharging:  data[2]&0x80 != 0,
	}, nil
}

func parseVersion(data []byte) (left, right, combined string, err error) {
	if len(data) < 6 {
		return "", "", "", fmt.Errorf("version payload too short: %d", len(data))
	}
	left = fmt.Sprintf("v%d.%d.%d", data[0], data[1], data[2])
	right = fmt.Sprintf("v%d.%d.%d", data[3], data[4], data[5])
	if left == right {
		combined = left
	} else {
		combined = left + "/" + right
	}
	return left, right, combined, nil
}

func parseKeys(data []byte) map[string]string {
	out := make(map[string]string)
	for i := 0; i+1 < len(data); i += 2 {
		kName, ok := keyIDToName[data[i]]
		if !ok {
			kName = fmt.Sprintf("key-%d", data[i])
		}
		aName, ok := actionIDToName[data[i+1]]
		if !ok {
			aName = fmt.Sprintf("action-%d", data[i+1])
		}
		out[kName] = aName
	}
	return out
}

func parseAdvData(data []byte) (vendorID uint16, classicMAC string, bat *BatteryState, ok bool) {
	if len(data) < 20 {
		return 0, "", nil, false
	}
	vendorID = uint16(data[0])<<8 | uint16(data[1])
	classicMAC = fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
		data[12], data[11], data[13], data[16], data[15], data[14])
	bat, _ = parseBattery(data[5:8])
	return vendorID, classicMAC, bat, true
}

func parseMultiEQ2(data []byte) (*EQState, error) {
	if len(data) < 10 {
		return nil, fmt.Errorf("multieq2 payload too short: %d", len(data))
	}
	eqType := data[0]
	masterRaw := int16(binary.LittleEndian.Uint16(data[1:3]))
	st := &EQState{
		Type:       eqType,
		MasterGain: math.Round(float64(masterRaw)) / 100.0,
		Bands:      []EQBand{},
	}
	for i := 3; i+6 < len(data); i += 7 {
		st.TotalSlots++
		freq := binary.LittleEndian.Uint16(data[i : i+2])
		gainRaw := int16(binary.LittleEndian.Uint16(data[i+2 : i+4]))
		qRaw := binary.LittleEndian.Uint16(data[i+4 : i+6])
		fType := data[i+6]
		if freq == 0 && fType == 0xFF {
			continue
		}
		st.Bands = append(st.Bands, EQBand{
			Freq: freq,
			Gain: math.Round(float64(gainRaw)) / 100.0,
			Q:    math.Round(float64(qRaw)) / 100.0,
			Type: fType,
		})
	}
	return st, nil
}

func encodeMultiEQ2(eq EQState) []byte {
	slots := eq.TotalSlots
	if slots < 20 {
		slots = 20
	}
	if len(eq.Bands) > slots {
		slots = len(eq.Bands)
	}
	data := make([]byte, 3+slots*7)
	data[0] = eq.Type
	masterRaw := int16(math.Round(eq.MasterGain * 100.0))
	binary.LittleEndian.PutUint16(data[1:3], uint16(masterRaw))
	for i := 0; i < slots; i++ {
		off := 3 + i*7
		if i < len(eq.Bands) {
			b := eq.Bands[i]
			gainRaw := int16(math.Round(b.Gain * 100.0))
			if gainRaw > 1270 {
				gainRaw = 1270
			} else if gainRaw < -1270 {
				gainRaw = -1270
			}
			qRaw := uint16(math.Round(b.Q * 100.0))
			binary.LittleEndian.PutUint16(data[off:off+2], b.Freq)
			binary.LittleEndian.PutUint16(data[off+2:off+4], uint16(gainRaw))
			binary.LittleEndian.PutUint16(data[off+4:off+6], qRaw)
			data[off+6] = b.Type
		} else {
			data[off+6] = 0xFF
		}
	}
	return encodeTLVFrame(TLV{Cmd: cmdMultiEQ2, Data: data})
}

func (s *DeviceState) applyTLV(t TLV) {
	switch t.Cmd {
	case cmdVolume:
		if len(t.Data) >= 3 {
			s.Volume = &VolumeState{
				Left:  int(t.Data[0]),
				Right: int(t.Data[1]),
				Max:   int(t.Data[2]),
			}
		}
	case cmdGameMode:
		if len(t.Data) >= 1 {
			s.Switches.Game = boolPtr(t.Data[0] == 1)
		}
	case cmdSleepMode:
		if len(t.Data) >= 1 {
			s.Switches.Sleep = boolPtr(t.Data[0] == 1)
		}
	case cmdPowerMgr:
		if len(t.Data) >= 4 {
			pTime := int(binary.LittleEndian.Uint16(t.Data[0:2]))
			cTime := int(binary.LittleEndian.Uint16(t.Data[2:4]))
			disabled := pTime == 0 || pTime == 0xFFFF
			if !disabled && cTime == 0 {
				cTime = 1
			}
			s.AutoPowerOff = &AutoPowerOffState{
				Minutes:   pTime,
				Remaining: cTime,
				Disabled:  disabled,
			}
		}
	case cmdBalance:
		if len(t.Data) >= 1 {
			s.Balance = intPtr(int(t.Data[0]))
		}
	case cmdANCSetting:
		if len(t.Data) >= 3 {
			mode, scene, minLvl, maxLvl := ancSceneInfo(t.Data[0], t.Data[1])
			s.Mode = mode
			s.ANC = &ANCState{
				Mode:     mode,
				Scene:    scene,
				ModeID:   t.Data[0],
				SubScene: t.Data[1],
				Level:    t.Data[2],
				MinLevel: minLvl,
				MaxLevel: maxLvl,
			}
		}
	case cmdPairName:
		if len(t.Data) >= 1 {
			end := len(t.Data)
			for i, b := range t.Data {
				if b == 0 {
					end = i
					break
				}
			}
			if name := string(t.Data[:end]); name != "" {
				s.Name = name
			}
		}
	case cmdVoiceName:
		if len(t.Data) >= 1 {
			s.VoiceLang = strings.TrimRight(string(t.Data), "\x00")
		}
	case cmdToneVolume:
		if len(t.Data) >= 1 {
			max := 15
			if len(t.Data) >= 2 && t.Data[1] > 0 {
				max = int(t.Data[1])
			}
			s.PromptVolume = &PromptVolumeState{
				Level: int(t.Data[0]),
				Max:   max,
			}
		}
	case cmdStandby:
		if len(t.Data) >= 1 {
			s.StandbyRaw = hex.EncodeToString(t.Data)
		}
	case cmdMultiEQ2:
		if eq, err := parseMultiEQ2(t.Data); err == nil {
			s.EQ = eq
		}
	case cmdLDAC:
		if len(t.Data) >= 1 {
			s.Switches.LDAC = boolPtr(t.Data[0] == 1)
		}
	case cmdMoreDevice:
		if len(t.Data) >= 1 {
			s.Switches.Multipoint = boolPtr(t.Data[0] == 1)
		}
	case cmdWearDetect:
		if len(t.Data) >= 3 {
			wd := &WearDetectState{
				Enabled:    t.Data[0] == 1,
				MusicIndex: int(t.Data[1]),
				ANCIndex:   int(t.Data[2]),
			}
			if len(t.Data) >= 4 {
				wd.ToneEnable = boolPtr(t.Data[3] == 1)
			}
			s.WearDetect = wd
			s.Switches.Wear = boolPtr(wd.Enabled)
		}
	case cmdInEarSens:
		if len(t.Data) >= 1 {
			s.InEarSens = intPtr(int(t.Data[0]))
		}
	}
}
