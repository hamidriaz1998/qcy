package main

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("bad hex %q: %v", s, err)
	}
	return b
}

func TestLiveSnapshotDecode(t *testing.T) {
	// Sample snapshot from char0016 (00001002) on Wuqi (0x5D45, v3.0.13) firmware
	raw := mustHex(t, "ff322c03010101480103080340400f09010217030200001001001601320401022301012401001f0205001d02060f190457513030")
	tlvs, err := decodeTLVFrame(raw)
	if err != nil {
		t.Fatalf("decodeTLVFrame: %v", err)
	}
	if len(tlvs) != 13 {
		t.Fatalf("expected 13 TLVs, got %d", len(tlvs))
	}
	var st DeviceState
	for _, tv := range tlvs {
		st.applyTLV(tv)
	}
	if st.Mode != "off" || st.ANC == nil || st.ANC.ModeID != 2 {
		t.Fatalf("unexpected ANC: %+v mode=%q", st.ANC, st.Mode)
	}
	if st.Switches.Game == nil || *st.Switches.Game {
		t.Fatalf("expected game=false")
	}
	if st.Switches.LDAC == nil || !*st.Switches.LDAC {
		t.Fatalf("expected ldac=true")
	}
	if st.Switches.Multipoint == nil || *st.Switches.Multipoint {
		t.Fatalf("expected multipoint=false")
	}
	if st.WearDetect == nil || !st.WearDetect.Enabled || st.WearDetect.MusicIndex != 1 || st.WearDetect.ANCIndex != 1 {
		t.Fatalf("unexpected wearDetect: %+v", st.WearDetect)
	}
	if st.InEarSens == nil || *st.InEarSens != 3 {
		t.Fatalf("unexpected inEarSens: %v", st.InEarSens)
	}
	if st.Balance == nil || *st.Balance != 50 {
		t.Fatalf("unexpected balance: %v", st.Balance)
	}
	if st.PromptVolume == nil || st.PromptVolume.Level != 6 || st.PromptVolume.Max != 15 {
		t.Fatalf("unexpected promptVolume: %+v", st.PromptVolume)
	}
	if st.VoiceLang != "WQ00" {
		t.Fatalf("unexpected voiceLang: %q", st.VoiceLang)
	}
	if st.StandbyRaw != "0500" {
		t.Fatalf("unexpected standbyRaw: %q", st.StandbyRaw)
	}
}

func TestLiveBatteryVersionKeysAdvEQ(t *testing.T) {
	bat, err := parseBattery(mustHex(t, "5a5a3a"))
	if err != nil {
		t.Fatal(err)
	}
	if bat.Left != 90 || bat.Right != 90 || bat.Case != 58 || bat.LeftCharging || bat.RightCharging || bat.CaseCharging {
		t.Fatalf("unexpected battery: %+v", bat)
	}

	l, r, c, err := parseVersion(mustHex(t, "03000d03000d"))
	if err != nil {
		t.Fatal(err)
	}
	if l != "v3.0.13" || r != "v3.0.13" || c != "v3.0.13" {
		t.Fatalf("unexpected version: %s %s %s", l, r, c)
	}

	keys := parseKeys(mustHex(t, "0106020503010401050206030700080009070a0b"))
	if keys["tap-left"] != "volume-down" || keys["hold-left"] != "game-mode" || keys["hold-right"] != "anc" {
		t.Fatalf("unexpected keys: %+v", keys)
	}

	vid, cmac, advBat, ok := parseAdvData(mustHex(t, "5d4506006e5a5c3acf17c222113366554490bbAAccffeedd"))
	if !ok || vid != 0x5D45 || cmac != "11:22:33:44:55:66" || advBat.Left != 90 || advBat.Right != 92 || advBat.Case != 58 {
		t.Fatalf("unexpected adv: ok=%v vid=0x%x mac=%s bat=%+v", ok, vid, cmac, advBat)
	}

	eqFrame := mustHex(t, "ff91228f0350fb3c00f401320002c80044fd46000284039cff460002f00a6400780002401f44fd500002000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff000000000000ff")
	tlvs, err := decodeTLVFrame(eqFrame)
	if err != nil {
		t.Fatal(err)
	}
	eq, err := parseMultiEQ2(tlvs[0].Data)
	if err != nil {
		t.Fatal(err)
	}
	if eq.Type != 3 || eq.MasterGain != -12.0 || eq.TotalSlots != 20 || len(eq.Bands) != 5 {
		t.Fatalf("unexpected EQ: %+v", eq)
	}
	reencoded := encodeMultiEQ2(*eq)
	if !bytes.Equal(reencoded, eqFrame) {
		t.Fatalf("EQ round-trip mismatch:\ngot:  %x\nwant: %x", reencoded, eqFrame)
	}
}

func TestANCScenesAndLevels(t *testing.T) {
	cases := []struct {
		data       []byte
		wantMode   string
		wantScene  string
		wantMin    byte
		wantMax    byte
		wantLevel  byte
	}{
		{[]byte{2, 0, 0}, "off", "off", 0, 0, 0},
		{[]byte{1, 1, 2}, "anc", "indoor", 0, 2, 2},
		{[]byte{1, 2, 1}, "anc", "commute", 0, 2, 1},
		{[]byte{1, 3, 2}, "anc", "noisy", 0, 2, 2},
		{[]byte{1, 4, 0}, "anc", "wind", 0, 0, 0},
		{[]byte{1, 5, 0}, "adaptive", "adaptive", 0, 0, 0},
		{[]byte{3, 1, 6}, "transparency", "ambient", 1, 6, 6},
		{[]byte{3, 2, 0}, "transparency", "vocal", 0, 0, 0},
	}
	for _, tc := range cases {
		var st DeviceState
		st.applyTLV(TLV{Cmd: cmdANCSetting, Data: tc.data})
		if st.Mode != tc.wantMode || st.ANC == nil || st.ANC.Scene != tc.wantScene ||
			st.ANC.MinLevel != tc.wantMin || st.ANC.MaxLevel != tc.wantMax || st.ANC.Level != tc.wantLevel {
			t.Fatalf("input %v: got mode=%q anc=%+v", tc.data, st.Mode, st.ANC)
		}
	}
	if clampANCLevel(ancModeTransparency, transSceneAmbient, 9) != 6 {
		t.Fatal("expected transparency clamp to 6")
	}
	if clampANCLevel(ancModeTransparency, transSceneAmbient, 0) != 1 {
		t.Fatal("expected transparency clamp to 1")
	}
	if clampANCLevel(ancModeANC, ancSceneAdaptive, 2) != 0 {
		t.Fatal("expected adaptive ANC clamp to 0")
	}
}
