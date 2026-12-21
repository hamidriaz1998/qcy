pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io

Item {
  id: root

  property bool connected: false
  property bool control: false
  property string address: ""
  property string classicAddress: ""
  property string deviceName: ""
  property string firmware: ""
  property string firmwareLeft: ""
  property string firmwareRight: ""
  property string mode: ""
  property string pendingMode: ""
  property var anc: null
  property var battery: ({})
  property var switches: ({})
  property var wearDetect: null
  property var inEarSensitivity: null
  property var volume: null
  property var promptVolume: null
  property string voiceLang: ""
  property var balance: null
  property var autoPowerOff: null
  property string standbyRaw: ""
  property var eq: null
  property var keys: ({})
  property string lastError: ""
  property bool findActive: false
  property bool lowBatteryNotified: false
  property bool criticalBatteryNotified: false

  readonly property int lowBatteryPercent: 20
  readonly property int criticalBatteryPercent: 10
  readonly property int lowBatteryClearPercent: 30

  // ~/go/bin is often missing from the shell's PATH, so try it first.
  readonly property var helperCommand: ["sh", "-c",
    'p="$HOME/go/bin/qcy"; [ -x "$p" ] || p=qcy; exec "$p" watch']

  readonly property string shownMode: pendingMode !== "" ? pendingMode : mode

  readonly property int lowestBattery: {
    var levels = []
    var b = root.battery || {}
    if (typeof b.left === "number" && b.left > 0 && b.left <= 100) levels.push(b.left)
    if (typeof b.right === "number" && b.right > 0 && b.right <= 100) levels.push(b.right)
    return levels.length ? Math.min.apply(null, levels) : -1
  }

  readonly property var modes: [
    { value: "off", label: "Normal", glyph: "󱡑" },
    { value: "anc", label: "ANC", glyph: "󱡏" },
    { value: "adaptive", label: "Adaptive", glyph: "󱡐" },
    { value: "transparency", label: "Transparent", glyph: "󰟅" }
  ]

  readonly property var ancScenes: [
    { value: "indoor", label: "Indoor", subScene: 1, maxLevel: 2 },
    { value: "commute", label: "Commute", subScene: 2, maxLevel: 2 },
    { value: "noisy", label: "Noisy", subScene: 3, maxLevel: 2 },
    { value: "wind", label: "Wind", subScene: 4, maxLevel: 0 },
    { value: "adaptive", label: "Adaptive", subScene: 5, maxLevel: 0 }
  ]

  readonly property var transparencyVariants: [
    { value: "ambient", label: "Ambient (1–6)", subScene: 1, minLevel: 1, maxLevel: 6 },
    { value: "vocal", label: "Vocal enhance", subScene: 2, minLevel: 0, maxLevel: 0 }
  ]

  readonly property var switchList: [
    { value: "game", label: "Game mode (low latency)" },
    { value: "sleep", label: "Sleep mode" },
    { value: "ldac", label: "LDAC codec" },
    { value: "multipoint", label: "Dual device (multipoint)" },
    { value: "wear", label: "In-ear wear detection" }
  ]

  readonly property var autoOffOptions: [
    { value: "off", label: "Never" },
    { value: "5", label: "5 min" },
    { value: "10", label: "10 min" },
    { value: "15", label: "15 min" },
    { value: "30", label: "30 min" },
    { value: "60", label: "60 min" }
  ]

  readonly property var gestureList: [
    { value: "tap-left", label: "Tap left" },
    { value: "tap-right", label: "Tap right" },
    { value: "double-left", label: "Double tap left" },
    { value: "double-right", label: "Double tap right" },
    { value: "triple-left", label: "Triple tap left" },
    { value: "triple-right", label: "Triple tap right" },
    { value: "quad-left", label: "Quad tap left" },
    { value: "quad-right", label: "Quad tap right" },
    { value: "hold-left", label: "Hold left" },
    { value: "hold-right", label: "Hold right" }
  ]

  readonly property var actionList: [
    { value: "none", label: "None" },
    { value: "play-pause", label: "Play / pause" },
    { value: "previous", label: "Previous track" },
    { value: "next", label: "Next track" },
    { value: "assistant", label: "Voice assistant" },
    { value: "volume-up", label: "Volume up" },
    { value: "volume-down", label: "Volume down" },
    { value: "game-mode", label: "Game mode" },
    { value: "transparency-toggle", label: "Transparency toggle" },
    { value: "anc", label: "Noise control cycle" },
    { value: "eq-cycle", label: "EQ cycle" },
    { value: "eq-toggle", label: "EQ toggle" }
  ]

  function modeLabel(value) {
    for (var i = 0; i < modes.length; i++)
      if (modes[i].value === value) return modes[i].label
    return value ? value : "—"
  }

  function modeGlyph(value) {
    for (var i = 0; i < modes.length; i++)
      if (modes[i].value === value) return modes[i].glyph
    return "󱡑"
  }

  function send(line) {
    if (!watch.running) return
    watch.write(line + "\n")
  }

  function setMode(value, subScene, level) {
    if (!control) return
    pendingMode = (value === "indoor" || value === "commute" || value === "noisy" || value === "wind")
      ? "anc"
      : (value === "vocal" ? "transparency" : value)
    pendingTimeout.restart()
    var cmd = "mode " + value
    if (typeof subScene === "number") {
      cmd += " " + Math.round(subScene)
      if (typeof level === "number") cmd += " " + Math.round(level)
    } else if (typeof level === "number") {
      cmd += " " + Math.round(level)
    }
    send(cmd)
  }

  function setAncScene(scene, level) {
    if (!control) return
    if (scene === "adaptive") {
      setMode("adaptive")
      return
    }
    if (typeof level === "number") {
      setMode(scene, undefined, Math.round(level))
    } else {
      setMode(scene)
    }
  }

  function setTransparency(variant, level) {
    if (!control) return
    if (variant === "vocal") {
      setMode("vocal")
      return
    }
    var lvl = typeof level === "number" ? Math.max(1, Math.min(6, Math.round(level))) : 1
    setMode("transparency", 1, lvl)
  }

  function cycleMode() {
    if (!control) return
    var index = -1
    for (var i = 0; i < modes.length; i++)
      if (modes[i].value === shownMode) index = i
    setMode(modes[(index + 1) % modes.length].value)
  }

  function setSwitch(name, on) {
    if (!control) return
    var next = Object.assign({}, switches)
    next[name] = on
    switches = next
    send(name + (on ? " on" : " off"))
  }

  function setInEarSens(level) {
    if (!control) return
    inEarSensitivity = Math.round(level)
    send("inear-sens " + Math.round(level))
  }

  function setPromptVolume(level) {
    if (!control) return
    send("prompt-volume " + Math.round(level))
  }

  function setBalance(value) {
    if (!control) return
    balance = Math.round(value)
    send("balance " + Math.round(value))
  }

  function setVolume(value) {
    if (!control) return
    var v = Math.round(value)
    send("volume " + v + " " + v)
  }

  function setAutoOff(value) {
    if (!control) return
    send("auto-off " + value)
  }

  function setDeviceName(name) {
    if (!control) return
    var trimmed = (name || "").trim()
    if (!trimmed) return
    send("name " + trimmed)
  }

  function setVoiceLang(code) {
    if (!control) return
    var trimmed = (code || "").trim()
    if (!trimmed) return
    send("voice-lang " + trimmed)
  }

  function setKey(gesture, action) {
    if (!control) return
    var next = Object.assign({}, keys)
    next[gesture] = action
    keys = next
    send("key " + gesture + " " + action)
  }

  function resetEQ() {
    if (control) send("eq reset")
  }

  function setFind(on) {
    if (!control) return
    findActive = on
    send("find " + (on ? "on" : "off"))
  }

  function refresh() {
    if (control) send("refresh")
  }

  function applyStatus(text) {
    var data
    try {
      data = JSON.parse(text)
    } catch (error) {
      return
    }
    connected = data.connected === true
    control = connected && data.control === true
    address = connected ? (data.address || "") : ""
    classicAddress = connected ? (data.classicAddress || "") : ""
    deviceName = connected ? (data.name || "") : ""
    firmware = connected ? (data.firmware || "") : ""
    firmwareLeft = connected ? (data.firmwareLeft || "") : ""
    firmwareRight = connected ? (data.firmwareRight || "") : ""
    mode = control && data.mode ? data.mode : ""
    anc = control && data.anc ? data.anc : null
    battery = connected && data.battery ? data.battery : ({})
    switches = control && data.switches ? data.switches : ({})
    wearDetect = control && data.wearDetect ? data.wearDetect : null
    inEarSensitivity = control && typeof data.inEarSensitivity === "number" ? data.inEarSensitivity : null
    volume = control && data.volume ? data.volume : null
    promptVolume = control && data.promptVolume ? data.promptVolume : null
    voiceLang = control && data.voiceLang ? data.voiceLang : ""
    balance = control && typeof data.balance === "number" ? data.balance : null
    autoPowerOff = control && data.autoPowerOff ? data.autoPowerOff : null
    standbyRaw = control && data.standbyRaw ? data.standbyRaw : ""
    eq = control && data.eq ? data.eq : null
    keys = control && data.keys ? data.keys : ({})
    lastError = data.error || ""

    if (pendingMode !== "" && (mode === pendingMode || !control)) {
      pendingMode = ""
      pendingTimeout.stop()
    }
    checkLowBattery()
  }

  function checkLowBattery() {
    var lowest = connected ? lowestBattery : -1
    if (lowest < 0 || lowest > lowBatteryClearPercent) {
      lowBatteryNotified = false
      criticalBatteryNotified = false
      return
    }
    if (lowest <= criticalBatteryPercent && !criticalBatteryNotified) {
      criticalBatteryNotified = true
      lowBatteryNotified = true
      notifyBattery("critical", lowest)
    } else if (lowest <= lowBatteryPercent && !lowBatteryNotified) {
      lowBatteryNotified = true
      notifyBattery("normal", lowest)
    }
  }

  function notifyBattery(urgency, level) {
    var omarchy = Quickshell.env("OMARCHY_PATH") || "/usr/share/omarchy"
    Quickshell.execDetached([
      omarchy + "/bin/omarchy-notification-send",
      "--app-name", "QCY",
      "-u", urgency,
      "-g", "󱡏",
      "-t", "8000",
      (deviceName || "QCY") + " battery low",
      level + "% left"
    ])
  }

  Timer {
    id: pendingTimeout
    interval: 4000
    onTriggered: root.pendingMode = ""
  }

  Process {
    id: watch
    command: root.helperCommand
    running: true
    stdinEnabled: true
    stdout: SplitParser { onRead: function(line) { root.applyStatus(line) } }
    onExited: {
      root.connected = false
      root.control = false
      restart.start()
    }
  }

  Timer {
    id: restart
    interval: 2000
    onTriggered: watch.running = true
  }
}
